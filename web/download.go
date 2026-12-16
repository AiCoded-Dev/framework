package web

import (
	"errors"
	"mime"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/redact"
)

const maxFileName = 255

var errDownloadPlace = errs.New("E-WEB-010", "web.Download was returned where a page cannot answer with a file",
	"return web.Download from Data, Init<Form> or Process<Form>")

// fileType is the Content-Type of a download and whether gzip makes it smaller.
type fileType struct {
	contentType string
	compress    bool
}

// fileTypes holds the types of downloads by extension. None is a type that a page can load as a
// script or a style; any other extension is otherFile.
var fileTypes = map[string]fileType{
	".csv":  {"text/csv; charset=utf-8", true},
	".txt":  {"text/plain; charset=utf-8", true},
	".ics":  {"text/calendar; charset=utf-8", true},
	".json": {"application/json", true},
	".pdf":  {"application/pdf", false},
	".zip":  {"application/zip", false},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", false},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
	".png":  {"image/png", false},
	".jpg":  {"image/jpeg", false},
	".jpeg": {"image/jpeg", false},
	".gif":  {"image/gif", false},
	".webp": {"image/webp", false},
}

var otherFile = fileType{"application/octet-stream", false}

type download struct {
	name string
	data []byte
}

func (d *download) Error() string { return "web.Download" }

func init() {
	redact.Kind(func(*download) string { return "web.Download" })
}

// Download ends the request with data as a file that the browser saves as name. A page's Data,
// Init<Form> and Process<Form> may return it; the page's access rules and Guards have run by
// then. Returned from a Guard, a DefaultRoute or a page call, or while a template renders, it is
// E-WEB-010, with 500.
//
// Opening its address saves the file and never shows it. Its type comes from the extension of name:
// .csv, .txt, .ics, .json, .pdf, .zip, .xlsx, .docx, .png, .jpg, .jpeg, .gif and .webp have their
// own, and any other, such as .html or .svg, is sent as plain bytes.
//
// name is 1 to 255 bytes of UTF-8 with no "/", "\" or control character (E-WEB-008), and data at
// most 32 MiB (E-WEB-009). The headers the hooks set cache a download as they cache a page.
//
// A spreadsheet runs a cell that starts with "=", "+", "-" or "@" as a formula. In a .csv, write a
// "'" before such a sign in text that people typed, at its start and after a ";", a tab or a line
// end, where a spreadsheet may split the file.
func Download(name string, data []byte) error {
	if !fileName(name) {
		return errs.New("E-WEB-008", "web.Download got a name that is not a file name",
			`pass 1 to 255 bytes of UTF-8 with no "/", "\" or control character, such as "report.csv"`)
	}
	if len(data) > maxBodyBytes {
		return errs.New("E-WEB-009", "web.Download got more than 32 MiB",
			"offer a smaller file: fewer rows or columns, or several files")
	}
	return &download{name: name, data: data}
}

func fileName(name string) bool {
	return name != "" && len(name) <= maxFileName && utf8.ValidString(name) &&
		!strings.ContainsFunc(name, func(c rune) bool { return c == '/' || c == '\\' || unicode.IsControl(c) })
}

// endHook answers a request that a form hook or Data ended with err, which may be a download.
func (m *mux) endHook(w http.ResponseWriter, r *Request, err error) {
	var d *download
	if !errors.As(err, &d) {
		m.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.name}))
	if m.notModified(w, r) {
		return
	}
	t, ok := fileTypes[strings.ToLower(path.Ext(d.name))]
	if !ok {
		t = otherFile
	}
	setHeaders(h)
	varyEncoding(h)
	h.Set("Content-Type", t.contentType)
	writeBody(w, r, http.StatusOK, d.data, t.compress)
}
