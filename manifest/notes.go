package manifest

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/yamldoc"
)

// ClassNotes returns one E-MAN-026 note per data source of the permission list data, read from
// path, that states classes, at that source's line and in the order of the list. It returns nil
// for data that is not one YAML document; Parse reports that.
func ClassNotes(path string, data []byte) []*errs.Error {
	return eachSource(path, data, func(d *yaml.Node) bool { return value(d, "classes") != nil },
		func(at, source string) *errs.Error {
			return errs.At(at, "E-MAN-026", fmt.Sprintf("data source %s lists classes, which no longer decide anything", source),
				fmt.Sprintf("remove classes from %s: your security admin sets the class of each outside source in the console", source))
		})
}

// MissingClasses returns one E-MAN-008 error per data source of the permission list data, read
// from path, that lists no classes, at that source's line and in the order of the list: an app
// whose go.mod requires aicoded.dev/framework older than v0.14.0 is checked by the delivery
// pipeline with that framework, which requires them. It returns nil for data that is not one YAML
// document; Parse reports that.
func MissingClasses(path string, data []byte) []*errs.Error {
	return eachSource(path, data, func(d *yaml.Node) bool {
		c := value(d, "classes")
		return c == nil || len(c.Content) == 0
	},
		func(at, source string) *errs.Error {
			return errs.At(at, "E-MAN-008",
				fmt.Sprintf("data source %s has no data classes, which aicoded.dev/framework older than v0.14.0 requires", source),
				fmt.Sprintf("add classes: [internal] to %s, or update aicoded.dev/framework to v0.14.0 or newer", source))
		})
}

// eachSource returns the error of report for each data source of the permission list data, read
// from path, that match selects, in the order of the list.
func eachSource(path string, data []byte, match func(*yaml.Node) bool, report func(at, source string) *errs.Error) []*errs.Error {
	doc, err := yamldoc.Document(path, data)
	if err != nil || len(doc.Content) == 0 {
		return nil
	}
	var out []*errs.Error
	for _, d := range seq(value(doc.Content[0], "data")) {
		if !match(d) {
			continue
		}
		source := ""
		if s := value(d, "source"); s != nil {
			source = s.Value
		}
		out = append(out, report(fmt.Sprintf("%s:%d", path, d.Line), source))
	}
	return out
}
