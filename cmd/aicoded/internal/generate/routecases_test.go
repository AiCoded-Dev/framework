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
// each key is the pattern of one of the case's folders, every other folder and every folder of
// Layouts is a layout, every public key and visitors' key is a key, and every optional key
// is a public one.
func TestPatternMatchesRouteCases(t *testing.T) {
	require.NotEmpty(t, routecases.Cases)
	for _, c := range slices.Concat(routecases.Cases, routecases.VisitorCases) {
		var keys []string
		for _, f := range c.Folders {
			k := pattern(f)
			if slices.Contains(c.Keys, k) {
				keys = append(keys, k)
			}
			if !slices.Contains(c.Keys, k) || slices.Contains(c.Layouts, f) {
				assert.True(t, slices.ContainsFunc(c.Folders, func(g string) bool { return g != f && strings.HasPrefix(g, strings.TrimSuffix(f, "/")+"/") }),
					"%v: %s is a layout, so folders lie below it", c.Folders, f)
			}
		}
		for _, f := range c.NoRule {
			assert.NotContains(t, c.Keys, pattern(f), "%v: %s has no rule, so no key", c.Folders, f)
		}
		assert.ElementsMatch(t, c.Keys, keys, "%v", c.Folders)
		assert.Subset(t, c.Keys, c.PublicKeys, "%v", c.Folders)
		assert.Subset(t, c.Keys, c.VisitorKeys, "%v", c.Folders)
		assert.Subset(t, c.PublicKeys, c.OptionalKeys, "%v", c.Folders)
	}
}
