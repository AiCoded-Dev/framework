package platform

import (
	"errors"
	"net/http"
	"runtime/debug"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/oauth2"

	"aicoded.dev/framework/internal/errs"
)

// VersionHeader is the header that carries Version on every request to the platform.
const VersionHeader = "Aicoded-CLI-Version"

// devel is the version of an aicoded that was not installed from a version of its module.
const devel = "(devel)"

// Version returns the version of this aicoded: the version of its module when it was installed
// with go install, a release or a pseudo-version, or "(devel)" for any other build.
func Version() string {
	return versionOf(debug.ReadBuildInfo())
}

// versionOf returns the version of the main module in info, when ok, if it is a release or a
// pseudo-version without build metadata, such as the +dirty of a build in a checkout with
// changes, or else "(devel)".
func versionOf(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return devel
	}
	v := info.Main.Version
	if !semver.IsValid(v) || semver.Build(v) != "" {
		return devel
	}
	return v
}

// versionTransport sends every request with VersionHeader set to version.
type versionTransport struct {
	base    http.RoundTripper
	version string
}

func (t versionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set(VersionHeader, t.version)
	return t.base.RoundTrip(r)
}

// outdatedMsg is the message of E-CLI-011 when the platform gives no description.
const outdatedMsg = "this aicoded is older than the platform accepts"

// outdated returns E-CLI-011 when err is the refusal unsupported_cli_version of the platform's
// OAuth endpoints, or nil.
func outdated(err error) error {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return nil
	}
	return unsupported(re.ErrorCode, re.ErrorDescription)
}

// unsupported returns E-CLI-011 when code, an RFC 6749 error of the platform's OAuth endpoints, is
// unsupported_cli_version, or nil.
func unsupported(code, description string) error {
	if code != "unsupported_cli_version" {
		return nil
	}
	msg := outdatedMsg
	if d := strings.TrimSpace(strings.TrimPrefix(description, "E-CLI-011:")); d != "" {
		msg = clean(d, 300)
	}
	return errs.New("E-CLI-011", msg, Fix("E-CLI-011"))
}
