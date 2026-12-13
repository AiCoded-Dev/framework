package manifest

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"aicoded.dev/framework/internal/errs"
)

// PinsFile is the app's pin file, relative to the app's folder.
const PinsFile = ".aicoded/files.json"

// Limits of the pin file and of a file name in a store.
const (
	MaxPinsBytes       = 256 << 10 // bytes of the pin file
	MaxPins            = 1000      // entries
	MaxPinsTotal int64 = 10 << 30  // bytes of all pinned files together
	MaxPinSize   int64 = 1 << 30   // bytes of one pinned file
	MaxFileName        = 1024      // bytes of a file name in a store
	MaxFileElem        = 255       // bytes of each element of a file name
)

const (
	pinsVersion = 1
	tmpPrefix   = ".aicoded-tmp-"
	maxQuoted   = 100
	badNameFix  = "use a relative path inside the store, such as invoices/2026/42.pdf"
	badPinsFix  = "pin files with `aicoded files put` and remove them with `aicoded files rm`"
)

// Pin is one pinned file: a file the release places in one of the app's stores.
type Pin struct {
	Store  string `json:"store"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Pins is the content of PinsFile.
type Pins struct {
	Version int   `json:"version"`
	Files   []Pin `json:"files"`
}

// CheckFileName returns nil when name is a valid file name in a store, and an E-FILE-001 error
// otherwise. A valid name is a path that fs.ValidPath accepts, other than ".", of at most
// MaxFileName bytes, whose elements are at most MaxFileElem bytes, hold no control character and
// do not start with ".aicoded-tmp-".
func CheckFileName(name string) error {
	if why := nameProblem(name); why != "" {
		return errs.New("E-FILE-001", quote(name)+" is not a valid file name in a store: "+why, badNameFix)
	}
	return nil
}

func nameProblem(name string) string {
	switch {
	case name == ".":
		return "it is the store itself"
	case len(name) > MaxFileName:
		return fmt.Sprintf("it is longer than %d bytes", MaxFileName)
	case !fs.ValidPath(name):
		return `it is not a relative path without empty, "." or ".." elements`
	}
	for e := range strings.SplitSeq(name, "/") {
		switch {
		case len(e) > MaxFileElem:
			return fmt.Sprintf("an element is longer than %d bytes", MaxFileElem)
		case strings.HasPrefix(e, tmpPrefix):
			return "an element starts with " + tmpPrefix
		case strings.ContainsFunc(e, unicode.IsControl):
			return "it holds a control character"
		}
	}
	return ""
}

// ReadPins decodes data, the content of PinsFile, and checks it against the app's declared
// file stores. It refuses, with an E-FILE-004 error that names the rule or limit, a file over
// MaxPinsBytes, a key it does not know (in exact case) or a key given twice, a version other
// than 1, more than MaxPins entries or MaxPinsTotal bytes, entries not sorted by store and then
// name or given twice, and an entry whose store is not declared, whose name CheckFileName
// refuses, whose size is not 1 to MaxPinSize, or whose sha256 is not 64 lower-case hex digits.
func ReadPins(data []byte, stores []string) (Pins, error) {
	if len(data) > MaxPinsBytes {
		return Pins{}, badPins(fmt.Sprintf("the file is more than %d KiB", MaxPinsBytes>>10))
	}
	if !utf8.Valid(data) {
		return Pins{}, badPins("the file is not valid UTF-8")
	}
	var p Pins
	if err := json.Unmarshal(data, &p); err != nil {
		return Pins{}, badPins("not valid JSON: " + err.Error())
	}
	if loneSurrogate(data) {
		return Pins{}, badPins(`the file holds a \u escape of a lone UTF-16 surrogate`)
	}
	if err := checkShape(data); err != nil {
		return Pins{}, err
	}
	if p.Version != pinsVersion {
		return Pins{}, badPins(fmt.Sprintf("the version is %d, not %d", p.Version, pinsVersion))
	}
	if err := checkPins(p.Files, stores); err != nil {
		return Pins{}, err
	}
	return p, nil
}

// checkPins refuses, with an E-FILE-004 error, more than MaxPins files or MaxPinsTotal bytes,
// files not sorted by store and then name or given twice, and a file whose store is not one of
// stores, whose name CheckFileName refuses, whose size is not 1 to MaxPinSize, or whose sha256 is
// not 64 lower-case hex digits.
func checkPins(files []Pin, stores []string) error {
	if len(files) > MaxPins {
		return badPins(fmt.Sprintf("more than %d files", MaxPins))
	}
	var total int64
	for i, f := range files {
		at := fmt.Sprintf("files[%d]: ", i)
		switch why := nameProblem(f.Name); {
		case !slices.Contains(stores, f.Store):
			return badPins(at + "the store " + quote(f.Store) + " is not declared in aicoded.yaml")
		case why != "":
			return badPins(at + "the name " + quote(f.Name) + " is not valid: " + why)
		case f.Size < 1:
			return badPins(at + fmt.Sprintf("the size is %d; a pinned file holds at least 1 byte", f.Size))
		case f.Size > MaxPinSize:
			return badPins(at + fmt.Sprintf("the size %d is over %d GiB (E-FILE-002)", f.Size, MaxPinSize>>30))
		case !lowerHex(f.SHA256):
			return badPins(at + "sha256 is not 64 lower-case hex digits")
		}
		if i > 0 {
			switch c := comparePins(files[i-1], f); {
			case c == 0:
				return badPins(at + "the store " + quote(f.Store) + " and name " + quote(f.Name) + " are pinned twice")
			case c > 0:
				return badPins(at + "not sorted by store, then name")
			}
		}
		total += f.Size
	}
	if total > MaxPinsTotal {
		return badPins(fmt.Sprintf("more than %d GiB in all", MaxPinsTotal>>30))
	}
	return nil
}

// MarshalPins encodes p as PinsFile holds it: entries sorted by store and then name, indented
// by two spaces, with a trailing newline.
func MarshalPins(p Pins) ([]byte, error) {
	p.Files = sortedPins(p.Files)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// PinsSHA256 returns the canonical hash of files: the hex SHA-256 of one line
// "<store>\t<name>\t<size>\t<sha256>\n" per entry, sorted by store and then name. It returns ""
// for no files. It expects files that ReadPins accepted, whose names hold no tab or newline: a list
// that was not checked is hashed with CheckPinsSHA256.
func PinsSHA256(files []Pin) string {
	if len(files) == 0 {
		return ""
	}
	h := sha256.New()
	for _, f := range sortedPins(files) {
		fmt.Fprintf(h, "%s\t%s\t%d\t%s\n", f.Store, f.Name, f.Size, f.SHA256)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CheckPinsSHA256 returns the canonical hash of files, as PinsSHA256 does, once it checked them
// as ReadPins checks the entries of PinsFile against the app's declared file stores: files sorted
// by store and then name, none twice, each valid. A list it refuses gets an E-FILE-004 error and no
// hash, so that a list whose names smuggle a tab or newline never hashes as another.
func CheckPinsSHA256(files []Pin, stores []string) (string, error) {
	if err := checkPins(files, stores); err != nil {
		return "", err
	}
	return PinsSHA256(files), nil
}

func sortedPins(files []Pin) []Pin {
	s := slices.Clone(files)
	if s == nil {
		s = []Pin{}
	}
	slices.SortFunc(s, comparePins)
	return s
}

func comparePins(a, b Pin) int {
	return cmp.Or(strings.Compare(a.Store, b.Store), strings.Compare(a.Name, b.Name))
}

func lowerHex(s string) bool {
	return len(s) == 64 && !strings.ContainsFunc(s, func(r rune) bool { return (r < '0' || r > '9') && (r < 'a' || r > 'f') })
}

func badPins(msg string) error {
	return errs.New("E-FILE-004", msg, badPinsFix)
}

func quote(s string) string {
	if len(s) > maxQuoted {
		return strconv.Quote(s[:maxQuoted]) + "..."
	}
	return strconv.Quote(s)
}

var (
	pinsKeys = []string{"version", "files"}
	pinKeys  = []string{"store", "name", "size", "sha256"}
)

// checkShape refuses, in data that is valid JSON, a top value that is not an object, files that
// is missing or not a list, an entry of files that is not an object, and a key of the top object
// or of an entry that is not one of the field names in exact case, or that is given twice.
// encoding/json accepts null for a list or an object, matches keys without regard to case and
// keeps the last of two.
func checkShape(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	files := false
	err := object(dec, pinsKeys, "the file is not a JSON object", func(key string) error {
		if key != "files" {
			return skip(dec)
		}
		files = true
		if t, err := dec.Token(); err != nil || t != json.Delim('[') {
			return badPins("files must be a list")
		}
		for i := 0; dec.More(); i++ {
			if err := object(dec, pinKeys, fmt.Sprintf("files[%d] is not an object", i), func(string) error { return skip(dec) }); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	})
	if err == nil && !files {
		return badPins("files must be a list")
	}
	return err
}

// loneSurrogate reports whether data, valid JSON, holds a \u escape of a UTF-16 surrogate that
// is not half of a pair, which encoding/json decodes to U+FFFD.
func loneSurrogate(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if data[i] != 'u' {
			continue
		}
		r := hexRune(data[i+1 : i+5])
		i += 4
		if !utf16.IsSurrogate(r) {
			continue
		}
		if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' || utf16.DecodeRune(r, hexRune(data[i+3:i+7])) == unicode.ReplacementChar {
			return true
		}
		i += 6
	}
	return false
}

func hexRune(b []byte) rune {
	var r [2]byte
	_, _ = hex.Decode(r[:], b)
	return rune(r[0])<<8 | rune(r[1])
}

// object reads the next value of dec, refuses it with notObject when it is not an object, checks
// its keys against keys and calls value with each key to read its value.
func object(dec *json.Decoder, keys []string, notObject string, value func(key string) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return badPins(notObject)
	}
	var seen []string
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := t.(string)
		switch {
		case !slices.Contains(keys, key):
			return badPins("unknown key " + quote(key))
		case slices.Contains(seen, key):
			return badPins("the key " + quote(key) + " twice")
		}
		seen = append(seen, key)
		if err := value(key); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

// skip reads the next value of dec, however deeply nested.
func skip(dec *json.Decoder) error {
	depth := 0
	for {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}
