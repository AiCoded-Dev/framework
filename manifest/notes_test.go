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
		"remove classes from sqldb once go.mod requires aicoded.dev/framework v0.14.0 or newer: your security admin sets the class of each " +
			"outside source in the console"},
		[]string{notes[0].Pos, notes[0].Code, notes[0].Msg, notes[0].Fix})
	assert.Equal(t, "aicoded.yaml:7 E-MAN-026", notes[1].Pos+" "+notes[1].Code, "an empty classes key is noted too")

	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte(minimal+"data:\n  - source: sqldb\n")))
	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte(minimal)))
	assert.Nil(t, manifest.ClassNotes("aicoded.yaml", []byte("app: [\n")))
}
