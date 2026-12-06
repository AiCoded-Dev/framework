package generate

import (
	"bytes"
	"errors"
	"fmt"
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
	list := []error{err}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		list = j.Unwrap()
	}
	out := make([]error, len(list))
	for i, e := range list {
		out[i] = e
		var ce *errs.Error
		if !errors.As(e, &ce) {
			continue
		}
		file, n, ok := strings.Cut(ce.Pos, ":")
		line, convErr := strconv.Atoi(n)
		if !ok || file != path || convErr != nil {
			continue
		}
		pos := g.sourceOf(line, data)
		if !strings.Contains(pos, ":") {
			pos = path + ":" + pos
		}
		out[i] = errs.At(pos, ce.Code, ce.Msg, ce.Fix)
	}
	return manifest.Manifest{}, errors.Join(out...)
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
