// Package devconfig reads the developer's own settings for aicoded dev: ports, the apps'
// environment, personas, the local MySQL server and local values of settings and secrets. The
// file holds secrets, so only its owner may read it.
package devconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/yamldoc"
	"aicoded.dev/framework/runnerproto/viewer"
)

// DefaultPort is the dev gateway's port when the workspace sets none.
const DefaultPort = 8080

type config struct {
	Workspaces map[string]Workspace `yaml:"workspaces"`
}

// Workspace holds the settings for one directory tree of apps.
type Workspace struct {
	Port int `yaml:"port"`
	// Env is the environment the runner tells the apps they run in.
	Env Env `yaml:"env"`
	// MySQL is the DSN of an admin user of a MySQL 8 server on this machine; it creates the
	// apps' databases.
	MySQL    string               `yaml:"mysql"`
	Personas []Persona            `yaml:"personas"`
	Apps     map[string]AppValues `yaml:"apps"`
}

// Env is an environment a workspace's apps can run in.
type Env string

const (
	// EnvDev is aicoded dev's own environment, the default.
	EnvDev Env = "dev"
	// EnvPreview runs the apps as a preview, so that the framework behaves as it does outside
	// aicoded dev.
	EnvPreview Env = "preview"
)

// Valid reports whether e is EnvDev or EnvPreview.
func (e Env) Valid() bool { return e == EnvDev || e == EnvPreview }

// UnmarshalYAML accepts only a valid Env.
func (e *Env) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || !Env(n.Value).Valid() {
		return envError{line: n.Line}
	}
	*e = Env(n.Value)
	return nil
}

// envError is an env value at line of dev.yaml that is not a valid Env.
type envError struct{ line int }

func (e envError) Error() string { return fmt.Sprintf("line %d: env is not dev or preview", e.line) }

// Persona is a test viewer the dev gateway can sign in as. Its name is the viewer's Subject, so it
// is 1 to viewer.MaxSubject bytes, and is not anonymous, which names the gateway's own persona
// with no viewer.
type Persona struct {
	Name   string   `yaml:"name"`
	Groups []string `yaml:"groups"`
	Roles  []string `yaml:"roles"`
}

// AppValues are local values for the settings and secrets an app declares.
type AppValues struct {
	Settings map[string]string `yaml:"settings"`
	Secrets  map[string]string `yaml:"secrets"`
}

// DefaultPath returns the location of dev.yaml in the user's configuration directory.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "aicoded", "dev.yaml"), nil
}

// Load returns the settings for the workspace rooted at root. A missing file gives defaults.
// Personas stay empty when the workspace names none; the caller picks the defaults.
func Load(path, root string) (Workspace, error) {
	c, err := read(path)
	if err != nil {
		return Workspace{}, err
	}
	return withDefaults(c.Workspaces[root]), nil
}

// Find returns what Load does, whether the dev.yaml at path names the workspace root, and, when
// it does not, the nearest folder above root, an absolute path, that it names, or "".
func Find(path, root string) (ws Workspace, found bool, above string, err error) {
	c, err := read(path)
	if err != nil {
		return Workspace{}, false, "", err
	}
	ws, found = c.Workspaces[root]
	for dir := root; !found && filepath.Dir(dir) != dir; {
		dir = filepath.Dir(dir)
		if _, ok := c.Workspaces[dir]; ok {
			return withDefaults(ws), false, dir, nil
		}
	}
	return withDefaults(ws), found, "", nil
}

// MySQL returns the MySQL admin DSN for the folder dir, an absolute path: that of the workspace of
// the nearest folder at or above dir that names one in the dev.yaml at path, or "".
func MySQL(path, dir string) (string, error) {
	c, err := read(path)
	if err != nil {
		return "", err
	}
	for {
		if dsn := c.Workspaces[dir].MySQL; dsn != "" {
			return dsn, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// read returns the dev.yaml at path, or an empty one when there is none.
func read(path string) (config, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return config{}, err
	}
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		return config{}, errs.New("E-DEV-001", fmt.Sprintf("%s can be read by other users (mode %04o)", path, perm),
			"run: chmod 600 "+path)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return config{}, err
	}
	var c config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		var env envError
		if errors.As(err, &env) {
			return config{}, errs.At(fmt.Sprintf("%s:%d", path, env.line), "E-DEV-020", "env in dev.yaml must be dev or preview",
				"set env: to dev or preview, or remove the line to run the apps as dev")
		}
		return config{}, invalid(path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return config{}, invalid(path, err)
	}
	if line := badPersona(&doc); line > 0 {
		return config{}, errs.At(fmt.Sprintf("%s:%d", path, line), "E-DEV-021", "a persona's name in dev.yaml must be 1 to 512 bytes and not anonymous",
			"give the persona a name of 1 to 512 bytes other than anonymous")
	}
	return c, nil
}

// badPersona returns the line of the first persona in doc, in any workspace, whose name is empty,
// longer than viewer.MaxSubject bytes or anonymous, the name of aicoded dev's persona with no
// viewer, or 0 when there is none. It reads aliases and merge keys
// as the decoder does.
func badPersona(doc *yaml.Node) int {
	for _, ws := range values(value(root(doc), "workspaces")) {
		personas := value(ws, "personas")
		if personas == nil || personas.Kind != yaml.SequenceNode {
			continue
		}
		for _, p := range personas.Content {
			p = resolve(p)
			name := value(p, "name")
			switch {
			case name == nil:
				return p.Line
			case name.Value == "" || len(name.Value) > viewer.MaxSubject || name.Value == "anonymous":
				return name.Line
			}
		}
	}
	return 0
}

// root returns the top node of the document doc.
func root(doc *yaml.Node) *yaml.Node {
	if doc.Kind == yaml.DocumentNode && len(doc.Content) == 1 {
		return doc.Content[0]
	}
	return nil
}

// resolve returns the node that n names when it is an alias, or n.
func resolve(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// value returns the value of key in the mapping n, or in the mappings it merges, or nil.
func value(n *yaml.Node, key string) *yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var merged []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], resolve(n.Content[i+1])
		switch {
		case k.ShortTag() == "!!merge" && v.Kind == yaml.SequenceNode:
			merged = append(merged, v.Content...)
		case k.ShortTag() == "!!merge":
			merged = append(merged, v)
		case k.Value == key:
			return v
		}
	}
	for _, m := range merged {
		if v := value(m, key); v != nil {
			return v
		}
	}
	return nil
}

// values returns the values of the mapping n.
func values(n *yaml.Node) []*yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var out []*yaml.Node
	for i := 1; i < len(n.Content); i += 2 {
		out = append(out, resolve(n.Content[i]))
	}
	return out
}

// invalid reports a decoding error by file and line only, never with yaml's message, which can
// quote part of a secret value.
func invalid(path string, err error) error {
	if line, ok := yamldoc.Line(err); ok {
		return errs.At(fmt.Sprintf("%s:%d", path, line), "E-DEV-002", "dev.yaml is not valid",
			"fix the file at this line; its format is in the docs")
	}
	return errs.New("E-DEV-002", path+" is not valid", "fix the file; its format is in the docs")
}

// withDefaults sets the port to DefaultPort and the environment to EnvDev when w has none.
func withDefaults(w Workspace) Workspace {
	if w.Port == 0 {
		w.Port = DefaultPort
	}
	if w.Env == "" {
		w.Env = EnvDev
	}
	return w
}
