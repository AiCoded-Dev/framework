package generate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

// parsePlanned parses g.manifest, the permission list this run writes in place of data, the list
// at path. A problem at a line of the new list is reported where it comes from: in an entry of
// the access section, at the <ssr:access> of the template the entry is written from; elsewhere
// in a section this run writes, at that section in data, or at the last line of data when data
// has no such section; and anywhere else at the same line of data.
func (g *gen) parsePlanned(path string, data []byte) (manifest.Manifest, error) {
	m, err := manifest.Parse(path, g.manifest)
	if err == nil {
		return m, nil
	}
	return manifest.Manifest{}, eachCoded(err, func(ce *errs.Error) error {
		file, n, ok := strings.Cut(ce.Pos, ":")
		line, convErr := strconv.Atoi(n)
		if !ok || file != path || convErr != nil {
			return ce
		}
		pos := g.sourceOf(line, data)
		if !strings.Contains(pos, ":") {
			pos = path + ":" + pos
		}
		return errs.At(pos, ce.Code, ce.Msg, ce.Fix)
	})
}

// eachCoded returns err, or the errors it joins, with each coded one replaced by what f returns
// for it, or left out when that is nil. It returns nil when nothing is left.
func eachCoded(err error, f func(*errs.Error) error) error {
	list := []error{err}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		list = j.Unwrap()
	}
	out := make([]error, len(list))
	for i, e := range list {
		out[i] = e
		var ce *errs.Error
		if errors.As(e, &ce) {
			out[i] = f(ce)
		}
	}
	return errors.Join(out...)
}

// LoadManifest loads the permission list of the app in dir. One that does not load as it is on
// disk is checked as Run will write it, so a page made public since Run last wrote it is no
// problem of the list. When the app cannot be read for that, such as for a template that does not
// parse, which Run reports, a list with no other problem is returned without the sections Run
// writes, access and services, and what those hold on disk is not checked. The positions of its
// error are full paths when dir is one.
func LoadManifest(dir string) (manifest.Manifest, error) {
	m, err := manifest.Load(filepath.Join(dir, manifest.FileName))
	if err == nil {
		return m, nil
	}
	for _, load := range []func(string) (manifest.Manifest, error){Manifest, handWritten} {
		m, lerr := load(dir)
		if lerr == nil {
			return m, nil
		}
		if strings.HasPrefix(errs.Code(lerr), "E-MAN-") {
			return manifest.Manifest{}, inFolder(dir, lerr)
		}
	}
	return manifest.Manifest{}, err
}

// handWritten returns the permission list of the app in dir without the sections Run writes: access
// and services on disk are neither checked nor returned. It leaves out E-MAN-029 and E-MAN-038, no
// open page and no page that uses visitor login, which only the access section can answer.
func handWritten(dir string) (manifest.Manifest, error) {
	path := filepath.Join(dir, manifest.FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest.Load(path)
	}
	g := newGen(App{Dir: dir})
	if err := g.sections(nil, manifest.Services{}); err != nil {
		return manifest.Manifest{}, err
	}
	if g.manifest == nil {
		g.manifest = data
	}
	if _, err := g.parsePlanned(path, data); err != nil {
		err = eachCoded(err, func(e *errs.Error) error {
			if e.Code == "E-MAN-029" || e.Code == "E-MAN-038" {
				return nil
			}
			return e
		})
		if err != nil {
			return manifest.Manifest{}, err
		}
	}
	var m manifest.Manifest
	err = yaml.Unmarshal(g.manifest, &m)
	return m, err
}

// inFolder returns err with the positions relative to dir written as full paths.
func inFolder(dir string, err error) error {
	return eachCoded(err, func(e *errs.Error) error {
		if e.Pos == "" || filepath.IsAbs(e.Pos) {
			return e
		}
		return errs.At(filepath.Join(dir, e.Pos), e.Code, e.Msg, e.Fix)
	})
}

// sourceOf returns where line of g.manifest comes from: a template's file:line, or a line of
// data written as a number.
func (g *gen) sourceOf(line int, data []byte) string {
	_, planned, err := parseManifest(g.manifest)
	if err != nil || planned == nil {
		return strconv.Itoa(line)
	}
	key, at := enclosing(planned, line)
	if key == nil {
		return strconv.Itoa(line)
	}
	if key.Value == "access" {
		if entry, _ := enclosing(at, line); entry != nil && g.accessFrom[entry.Value] != "" {
			return g.accessFrom[entry.Value]
		}
	}
	_, top, err := parseManifest(data)
	var onDisk *yaml.Node
	if err == nil && top != nil {
		for i := 0; i+1 < len(top.Content); i += 2 {
			if top.Content[i].Value == key.Value {
				onDisk = top.Content[i]
			}
		}
	}
	switch {
	case onDisk == nil:
		return strconv.Itoa(max(1, bytes.Count(bytes.TrimRight(data, "\n"), []byte("\n"))+1))
	case key.Value == "access" || key.Value == "services":
		return strconv.Itoa(onDisk.Line)
	}
	return strconv.Itoa(onDisk.Line + line - key.Line)
}

// enclosing returns the key of the mapping m whose entry holds line, from its key up to the next
// key, and its value; nil when line comes before the first key or m is not a mapping.
func enclosing(m *yaml.Node, line int) (*yaml.Node, *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	var key, value *yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Line > line {
			break
		}
		key, value = m.Content[i], m.Content[i+1]
	}
	return key, value
}

// accessSources returns, for each key of the access section, the file:line of the template it is
// written from: its <ssr:access>, or the template's first line when it has none.
func accessSources(routes []*Route) map[string]string {
	out := map[string]string{}
	for _, r := range routes {
		line := 1
		if a := r.Template.Access(); a != nil {
			line = a.Line
		}
		out[pattern(r.Path)] = fmt.Sprintf("%s:%d", templateFile(r.Path), line)
	}
	return out
}
