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
	badPinsFix  = "pin files with aicoded files put and remove them with aicoded files rm"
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
		return Pins{}, badPins("the file is more than 256 KiB")
	}
	var p Pins
	if err := json.Unmarshal(data, &p); err != nil {
		return Pins{}, badPins("not valid JSON: " + err.Error())
	}
	if err := checkKeys(data); err != nil {
		return Pins{}, err
	}
	if p.Version != pinsVersion {
		return Pins{}, badPins(fmt.Sprintf("the version is %d, not %d", p.Version, pinsVersion))
	}
	if len(p.Files) > MaxPins {
		return Pins{}, badPins(fmt.Sprintf("more than %d files", MaxPins))
	}
	var total int64
	for i, f := range p.Files {
		at := fmt.Sprintf("files[%d]: ", i)
		switch {
		case !slices.Contains(stores, f.Store):
			return Pins{}, badPins(at + "the store " + quote(f.Store) + " is not declared in aicoded.yaml")
		case nameProblem(f.Name) != "":
			return Pins{}, badPins(at + "the name " + quote(f.Name) + " is not valid: " + nameProblem(f.Name))
		case f.Size < 1:
			return Pins{}, badPins(at + fmt.Sprintf("the size is %d; a pinned file holds at least 1 byte", f.Size))
		case f.Size > MaxPinSize:
			return Pins{}, badPins(at + fmt.Sprintf("the size %d is over 1 GiB (E-FILE-002)", f.Size))
		case !lowerHex(f.SHA256):
			return Pins{}, badPins(at + "sha256 is not 64 lower-case hex digits")
		}
		if i > 0 {
			switch c := comparePins(p.Files[i-1], f); {
			case c == 0:
				return Pins{}, badPins(at + "the store " + quote(f.Store) + " and name " + quote(f.Name) + " are pinned twice")
			case c > 0:
				return Pins{}, badPins(at + "not sorted by store, then name")
			}
		}
		total += f.Size
	}
	if total > MaxPinsTotal {
		return Pins{}, badPins("more than 10 GiB in all")
	}
	return p, nil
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
// for no files.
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

// checkKeys refuses, in data that is valid JSON, a key of the top object or of an entry of its
// files that is not one of the field names in exact case, or that is given twice. encoding/json
// matches keys without regard to case and keeps the last of two.
func checkKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	return object(dec, pinsKeys, func(key string) error {
		if key != "files" {
			return skip(dec)
		}
		if t, _ := dec.Token(); t != json.Delim('[') {
			return nil
		}
		for dec.More() {
			if err := object(dec, pinKeys, func(string) error { return skip(dec) }); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	})
}

// object reads the next value of dec and, when it is an object, checks its keys against keys
// and calls value with each key to read its value.
func object(dec *json.Decoder, keys []string, value func(key string) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return err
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
