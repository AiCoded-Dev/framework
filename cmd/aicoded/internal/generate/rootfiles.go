package generate

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"unicode/utf8"

	"aicoded.dev/framework/internal/errs"
)

// rootFile is a file of pages/ that the app serves at the site's root.
type rootFile struct {
	name string
	// max is the size limit in bytes, limit the same as people read it.
	max   int64
	limit string
	// valid reports whether the content is of the file's kind, which kind names.
	valid func([]byte) bool
	kind  string
}

var rootFileKinds = []rootFile{
	{"robots.txt", 500 << 10, "500 KiB", utf8.Valid, "UTF-8 text"},
	{"favicon.ico", 1 << 20, "1 MiB", func(data []byte) bool { return bytes.HasPrefix(data, []byte{0, 0, 1, 0}) }, "an ICO file"},
}

// rootFiles returns the content of the app's pages/robots.txt and pages/favicon.ico, those it has,
// by asset name, and a problem for each that it cannot serve.
func rootFiles(app App) (map[string][]byte, Diagnostics) {
	files := map[string][]byte{}
	var problems Diagnostics
	for _, f := range rootFileKinds {
		data, problem := f.read(app)
		switch {
		case problem != nil:
			problems = append(problems, problem)
		case data != nil:
			files[path.Join("root", f.name)] = data
		}
	}
	return files, problems
}

// read returns the content of the app's file, or nil when it has none. A symbolic link is followed
// to a file inside pages/.
func (f rootFile) read(app App) ([]byte, *errs.Error) {
	rel := path.Join("pages", f.name)
	refuse := func(format string, args ...any) ([]byte, *errs.Error) {
		return nil, diag(rel+":1", "E-GEN-058", rel+" "+format, args...)
	}
	name := filepath.Join(app.Dir, "pages", f.name)
	if _, err := os.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	root, err := filepath.EvalSymlinks(app.Dir)
	if err != nil {
		return refuse("cannot be read")
	}
	resolved, err := filepath.EvalSymlinks(name)
	if err != nil {
		return refuse("cannot be read, or is a link to a file that is not there")
	}
	if to, err := filepath.Rel(filepath.Join(root, "pages"), resolved); err != nil || !filepath.IsLocal(to) {
		return refuse("is a link to a file outside pages/")
	}
	if st, err := os.Stat(resolved); err != nil || !st.Mode().IsRegular() {
		return refuse("is not a file")
	}
	in, err := os.Open(resolved)
	if err != nil {
		return refuse("cannot be read")
	}
	defer func() { _ = in.Close() }()
	data, err := io.ReadAll(io.LimitReader(in, f.max+1))
	switch {
	case err != nil:
		return refuse("cannot be read")
	case int64(len(data)) > f.max:
		return refuse("is larger than %s", f.limit)
	case !f.valid(data):
		return refuse("is not %s", f.kind)
	}
	return data, nil
}
