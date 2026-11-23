package manifest

import (
	"fmt"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/yamldoc"
)

// ClassNotes returns one E-MAN-026 note per data source of the permission list data, read from
// path, that states classes, at that source's line and in the order of the list. It returns nil
// for data that is not one YAML document; Parse reports that.
func ClassNotes(path string, data []byte) []*errs.Error {
	doc, err := yamldoc.Document(path, data)
	if err != nil || len(doc.Content) == 0 {
		return nil
	}
	var notes []*errs.Error
	for _, d := range seq(value(doc.Content[0], "data")) {
		if value(d, "classes") == nil {
			continue
		}
		source := ""
		if s := value(d, "source"); s != nil {
			source = s.Value
		}
		notes = append(notes, errs.At(fmt.Sprintf("%s:%d", path, d.Line), "E-MAN-026",
			fmt.Sprintf("data source %s lists classes, which no longer decide anything", source),
			fmt.Sprintf("remove classes from %s once go.mod requires aicoded.dev/framework v0.14.0 or newer: your security admin "+
				"sets the class of each outside source in the console", source)))
	}
	return notes
}
