package admin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/web/form"

	"repair-requests/deps"
)

func TestVisitorOptions(t *testing.T) {
	requests := []deps.Request{
		{ID: 12, Visitor: "vis_ana", Name: "Ana"},
		{ID: 11, Visitor: "vis_other", Name: "Ana"},
		{ID: 10, Visitor: "vis_ana", Name: "Anna", Email: "anna@example.com"},
	}
	assert.Equal(t, []form.SelectOptionElement[string]{
		form.SelectOption[string]{Value: "vis_ana", Label: "Ana, no email address, request 12"},
		form.SelectOption[string]{Value: "vis_other", Label: "Ana, no email address, request 11"},
	}, visitorOptions(requests), "each visitor once, and two who look alike apart")
}
