package generate

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/routecases"
)

// TestPatternMatchesRouteCases pins the access keys of the shared route cases to the generator:
// each key is the pattern of one of the case's folders, and every other folder is a layout.
func TestPatternMatchesRouteCases(t *testing.T) {
	require.NotEmpty(t, routecases.Cases)
	for _, c := range routecases.Cases {
		var keys []string
		for _, f := range c.Folders {
			if k := pattern(f); slices.Contains(c.Keys, k) {
				keys = append(keys, k)
			} else {
				assert.True(t, slices.ContainsFunc(c.Folders, func(g string) bool { return strings.HasPrefix(g, strings.TrimSuffix(f, "/")+"/") }),
					"%v: %s has no key, so it is a layout", c.Folders, f)
			}
		}
		assert.ElementsMatch(t, c.Keys, keys, "%v", c.Folders)
	}
}
