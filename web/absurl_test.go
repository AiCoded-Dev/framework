package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
)

// hostRequest is a request to host whose X-Forwarded-Proto is proto, when proto is not empty.
func hostRequest(t *testing.T, host, proto string) *Request {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.Host = host
	if proto != "" {
		r.Header.Set("X-Forwarded-Proto", proto)
	}
	return &Request{Request: r}
}

func TestAbsURL(t *testing.T) {
	for _, c := range []struct{ host, proto, want string }{
		{"ptdados.casa", "", "https://ptdados.casa/en/a?b=1"},
		{"ptdados.casa", "https", "https://ptdados.casa/en/a?b=1"},
		{"localhost:8080", "http", "http://localhost:8080/en/a?b=1"},
		{"ptdados.casa", "HTTP", "https://ptdados.casa/en/a?b=1"},
		{"ptdados.casa", "ftp", "https://ptdados.casa/en/a?b=1"},
		{"PTDADOS.casa:8443", "", "https://PTDADOS.casa:8443/en/a?b=1"},
	} {
		got, err := AbsURL(hostRequest(t, c.host, c.proto), "/en/a?b=1")
		require.NoError(t, err, c)
		assert.Equal(t, c.want, got, c)
	}
}

func TestAbsURLRefused(t *testing.T) {
	refused := func(host, path string) {
		t.Helper()
		got, err := AbsURL(hostRequest(t, host, ""), path)
		var e *errs.Error
		require.ErrorAs(t, err, &e, "%q %q", host, path)
		assert.Equal(t, "E-WEB-012", e.Code)
		assert.Empty(t, got)
		assert.NotContains(t, err.Error(), "evil")
	}
	for _, path := range []string{"a", "//evil.example/x", `/\evil`, "/a\nb", "/a\x7f", `/a\evil`, "/50%-off", ""} {
		refused("ptdados.casa", path)
	}
	for _, host := range []string{"evil.example/x", "a b", "a:99999x", "", "evil.example:80\n"} {
		refused(host, "/evil")
	}
}
