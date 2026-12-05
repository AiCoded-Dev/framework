package devconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/internal/errs"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	ws, err := devconfig.Load(path, "/src/apps")
	require.NoError(t, err)
	assert.Equal(t, devconfig.DefaultPort, ws.Port)
	assert.Empty(t, ws.Personas, "the caller picks the default personas")

	require.NoError(t, os.WriteFile(path, []byte(`workspaces:
  /src/apps:
    port: 9000
    mysql: root:pw@unix(/var/run/mysqld/mysqld.sock)/
    personas:
      - {name: alice, roles: [hotel-ops]}
    apps:
      rooms:
        settings: {greeting: hi}
        secrets: {api_key: s3cret}
  /src/other:
    port: 9100
`), 0o600))
	ws, err = devconfig.Load(path, "/src/apps")
	require.NoError(t, err)
	assert.Equal(t, 9000, ws.Port)
	assert.Equal(t, "root:pw@unix(/var/run/mysqld/mysqld.sock)/", ws.MySQL)
	assert.Equal(t, []devconfig.Persona{{Name: "alice", Roles: []string{"hotel-ops"}}}, ws.Personas)
	assert.Equal(t, "s3cret", ws.Apps["rooms"].Secrets["api_key"])
}

func TestFind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	ws, found, above, err := devconfig.Find(path, "/src/apps")
	require.NoError(t, err)
	assert.False(t, found, "no dev.yaml")
	assert.Empty(t, above)
	assert.Equal(t, devconfig.DefaultPort, ws.Port)

	require.NoError(t, os.WriteFile(path, []byte("workspaces:\n  /src/apps:\n    port: 9000\n  /src/apps/rooms/pages:\n    port: 9100\n"), 0o600))
	ws, found, above, err = devconfig.Find(path, "/src/apps")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Empty(t, above)
	assert.Equal(t, 9000, ws.Port)
	ws, found, above, err = devconfig.Find(path, "/src/apps/rooms")
	require.NoError(t, err)
	assert.False(t, found, "only the folder itself")
	assert.Equal(t, "/src/apps", above)
	assert.Equal(t, devconfig.DefaultPort, ws.Port, "with the defaults, as aicoded dev runs there")
	for _, dir := range []string{"/src", "/other"} {
		_, found, above, err = devconfig.Find(path, dir)
		require.NoError(t, err)
		assert.False(t, found, dir)
		assert.Empty(t, above, dir)
	}
	require.NoError(t, os.Chmod(path, 0o644))
	_, _, _, err = devconfig.Find(path, "/src/apps")
	assert.Equal(t, "E-DEV-001", errs.Code(err))
}

func TestLoadEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	require.NoError(t, os.WriteFile(path, []byte("workspaces:\n  /src/apps:\n    env: preview\n  /src/other:\n    port: 9100\n"+
		"  /src/empty:\n    env:\n  /src/dev:\n    env: dev\n"), 0o600))
	for ws, want := range map[string]devconfig.Env{"/src/apps": devconfig.EnvPreview, "/src/other": devconfig.EnvDev,
		"/src/empty": devconfig.EnvDev, "/src/dev": devconfig.EnvDev} {
		got, err := devconfig.Load(path, ws)
		require.NoError(t, err)
		assert.Equal(t, want, got.Env, ws)
	}
}

func TestLoadRefusesOtherEnvs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	for _, env := range []string{"prod", "Preview", `""`, "[dev]", "supersecretvalue"} {
		require.NoError(t, os.WriteFile(path, []byte("workspaces:\n  /src/apps:\n    port: 9000\n    env: "+env+"\n"), 0o600))
		_, err := devconfig.Load(path, "/src/apps")
		assert.Equal(t, "E-DEV-020", errs.Code(err), env)
		require.ErrorContains(t, err, "dev.yaml:4", env)
		assert.NotContains(t, err.Error(), "superse", "the value is never quoted")
	}
}

func TestLoadRefusesSharedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	require.NoError(t, os.WriteFile(path, []byte("workspaces: {}\n"), 0o600))
	require.NoError(t, os.Chmod(path, 0o644))
	_, err := devconfig.Load(path, "/src/apps")
	assert.Equal(t, "E-DEV-001", errs.Code(err))
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	require.NoError(t, os.WriteFile(path, []byte("workspaces:\n  /src/apps:\n    prot: 9000\n"), 0o600))
	_, err := devconfig.Load(path, "/src/apps")
	assert.Equal(t, "E-DEV-002", errs.Code(err))
}

func TestLoadKeepsValuesOutOfErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`workspaces:
  /src/apps:
    apps:
      rooms:
        secrets: supersecretvalue
`), 0o600))
	_, err := devconfig.Load(path, "/src/apps")
	require.ErrorContains(t, err, "dev.yaml:5")
	assert.Equal(t, "E-DEV-002", errs.Code(err))
	assert.NotContains(t, err.Error(), "superse")
}

// A persona may be an alias of another or merge others, and its name is checked as the decoder
// reads it.
func TestLoadReadsPersonaAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	yml := `workspaces:
  /src/other:
    personas:
      - &alice {name: alice, roles: [staff]}
      - &carol {name: carol}
  /src/apps:
    personas:
      - *alice
      - {<<: *alice, name: bob}
      - {<<: [*carol, *alice]}
`
	require.NoError(t, os.WriteFile(path, []byte(yml), 0o600))
	ws, err := devconfig.Load(path, "/src/apps")
	require.NoError(t, err)
	assert.Equal(t, []devconfig.Persona{{Name: "alice", Roles: []string{"staff"}}, {Name: "bob", Roles: []string{"staff"}},
		{Name: "carol", Roles: []string{"staff"}}}, ws.Personas)

	require.NoError(t, os.WriteFile(path, []byte(yml+"      - {<<: *alice, name: \"\"}\n"), 0o600))
	_, err = devconfig.Load(path, "/src/apps")
	assert.Equal(t, "E-DEV-021", errs.Code(err))
	require.ErrorContains(t, err, "dev.yaml:11")
}

func TestLoadRefusesPersonaNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	long := strings.Repeat("a", 513)
	for name, persona := range map[string]string{
		"empty":     `{name: "", roles: [staff]}`,
		"null":      `{name: , roles: [staff]}`,
		"missing":   `{roles: [staff]}`,
		"long":      `{name: ` + long + `}`,
		"anonymous": `{name: anonymous, roles: [staff]}`,
	} {
		yml := "workspaces:\n  /src/apps:\n    port: 9000\n  /src/other:\n    personas:\n      - {name: alice}\n      - " + persona + "\n"
		require.NoError(t, os.WriteFile(path, []byte(yml), 0o600))
		_, err := devconfig.Load(path, "/src/apps")
		assert.Equal(t, "E-DEV-021", errs.Code(err), name)
		require.ErrorContains(t, err, "dev.yaml:7", name)
		assert.NotContains(t, err.Error(), long[:20], "the name is never quoted")
	}
	require.NoError(t, os.WriteFile(path, []byte("workspaces:\n  /src/apps:\n    personas:\n      - {name: "+long[:512]+"}\n"), 0o600))
	ws, err := devconfig.Load(path, "/src/apps")
	require.NoError(t, err, "a name of 512 bytes")
	assert.Len(t, ws.Personas[0].Name, 512)
}

func TestMySQL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`workspaces:
  /src/apps:
    mysql: root:pw@unix(/var/run/mysqld/mysqld.sock)/
  /src/apps/rooms:
    port: 9100
`), 0o600))
	for dir, want := range map[string]string{
		"/src/apps":           "root:pw@unix(/var/run/mysqld/mysqld.sock)/",
		"/src/apps/rooms/api": "root:pw@unix(/var/run/mysqld/mysqld.sock)/",
		"/src":                "",
		"/elsewhere":          "",
	} {
		got, err := devconfig.MySQL(path, dir)
		require.NoError(t, err)
		assert.Equal(t, want, got, dir)
	}
}
