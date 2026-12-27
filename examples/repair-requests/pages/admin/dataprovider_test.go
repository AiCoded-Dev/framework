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
		{ID: 9, Visitor: "vis_mimic", Name: "Request 12: Ana, no email address"},
	}
	assert.Equal(t, []form.SelectOptionElement[string]{
		form.SelectOption[string]{Value: "vis_ana", Label: "Request 12: Ana, no email address"},
		form.SelectOption[string]{Value: "vis_other", Label: "Request 11: Ana, no email address"},
		form.SelectOption[string]{Value: "vis_mimic", Label: "Request 9: Request 12: Ana, no email address, no email address"},
	}, visitorOptions(requests), "each visitor once, and two who look alike apart")
}
