package manifest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/manifest"
)

func TestClassNotes(t *testing.T) {
	notes := manifest.ClassNotes("aicoded.yaml", []byte(minimal+"data:\n  - source: sqldb\n    classes: [internal]\n  - source: filestore:a\n  - {classes: [], source: filestore:b}\n"))
	require.Len(t, notes, 2)
	assert.Equal(t, []string{"aicoded.yaml:4", "E-MAN-026", "data source sqldb lists classes, which no longer decide anything",
		"remove classes from sqldb: your security admin sets the class of each outside source in the console"},
		[]string{notes[0].Pos, notes[0].Code, notes[0].Msg, notes[0].Fix})
	assert.Equal(t, "aicoded.yaml:7 E-MAN-026", notes[1].Pos+" "+notes[1].Code, "an empty classes key is noted too")

	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte(minimal+"data:\n  - source: sqldb\n")))
	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte(minimal)))
	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte("app: [\n")))
}

func TestVisitorKeyNotes(t *testing.T) {
	notes := manifest.VisitorKeyNotes("aicoded.yaml", []byte(minimal+"visitors:\n  roles: [premium]\n  login: [google]\n"))
	require.Len(t, notes, 1)
	assert.Equal(t, []string{"aicoded.yaml:5", "E-REL-052",
		"visitors sign in with the app's own keys of google, which the app's owner or a security admin enters on the app's Sign-in page in the console",
		"ask the app's owner or a security admin to enter the keys on the app's Sign-in page in the console, for preview and for production; never ask for the secret in the chat"},
		[]string{notes[0].Pos, notes[0].Code, notes[0].Msg, notes[0].Fix})

	assert.Nil(t, manifest.VisitorKeyNotes("aicoded.yaml", []byte(minimal+"visitors:\n  login: aicoded\n")))
	assert.Nil(t, manifest.VisitorKeyNotes("aicoded.yaml", []byte(minimal)))
	assert.Nil(t, manifest.VisitorKeyNotes("aicoded.yaml", []byte("app: [\n")))
}

func TestMissingClasses(t *testing.T) {
	missing := manifest.MissingClasses("aicoded.yaml", []byte(minimal+"data:\n  - source: sqldb\n    classes: [internal]\n  - source: filestore:a\n  - {classes: [], source: filestore:b}\n"))
	require.Len(t, missing, 2)
	assert.Equal(t, []string{"aicoded.yaml:6", "E-MAN-008",
		"data source filestore:a has no data classes, which aicoded.dev/framework older than v0.14.0 requires",
		"add classes: [internal] to filestore:a, or update aicoded.dev/framework to v0.14.0 or newer"},
		[]string{missing[0].Pos, missing[0].Code, missing[0].Msg, missing[0].Fix})
	assert.Equal(t, "aicoded.yaml:7 E-MAN-008", missing[1].Pos+" "+missing[1].Code, "an empty classes key lists none")

	assert.Nil(t, manifest.MissingClasses("aicoded.yaml", []byte(minimal+"data:\n  - source: sqldb\n    classes: [internal]\n")))
	assert.Nil(t, manifest.MissingClasses("aicoded.yaml", []byte(minimal)))
	assert.Nil(t, manifest.MissingClasses("aicoded.yaml", []byte("app: [\n")))
}
