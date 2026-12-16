package csv

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTyped(t *testing.T) {
	for text, want := range map[string]string{
		"=1":              "'=1",
		` "@a`:            ` "'@a`,
		"Ann;=1+1":        "Ann;'=1+1",
		`Ann;"=1`:         `Ann;"'=1`,
		"a\n=1":           "a\n'=1",
		"a\n\n=1":         "a\n\n'=1",
		"a;\t-1;+2":       "a;\t'-1;'+2",
		"Ann; Bob":        "Ann; Bob",
		"ann@example.com": "ann@example.com",
		"x-y":             "x-y",
		"":                "",
	} {
		assert.Equal(t, want, typed(text), "%q", text)
	}
}
