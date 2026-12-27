// Package viewer signs and verifies the short-lived viewer tokens a runner attaches to
// every request it forwards to an app. A token is "v1." + base64url(JSON claims) + "." +
// base64url(Ed25519 signature over "aicoded-viewer.v1." + the encoded claims).
package viewer

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Header is the request header that carries the token.
const Header = "Aicoded-Viewer"

// MaxLifetime is the longest a token may be valid.
const MaxLifetime = 60 * time.Second

// MaxSubject bounds the Subject of a viewer, in bytes.
const MaxSubject = 512

// MaxVisitorName and MaxVisitorEmail bound the Name and Email of a signed-in visitor, in bytes.
const (
	MaxVisitorName  = 256
	MaxVisitorEmail = 320
)

const (
	clockSkew   = 5 * time.Second
	maxTokenLen = 8 << 10
	prefix      = "v1."
	sigContext  = "aicoded-viewer.v1."
)

var enc = base64.RawURLEncoding.Strict()

var (
	ErrMalformed = errors.New("viewer token: malformed")
	ErrSignature = errors.New("viewer token: bad signature")
	ErrExpired   = errors.New("viewer token: expired, not yet valid or too long-lived")
	ErrAudience  = errors.New("viewer token: issued for another app")
)

var visitorID = regexp.MustCompile(`^vis_[a-z0-9-]{1,76}$`)

// ValidVisitorID reports whether id has the form of a visitor account's id: vis_ and 1 to 76
// lower-case letters, digits and dashes.
func ValidVisitorID(id string) bool { return visitorID.MatchString(id) }

// Claims describe the viewer of one request. A token for a call another app makes as itself
// has App set and names only the calling app: no subject, name, groups or roles. A token for a
// visitor to a public page has Anonymous set and names nobody. A token for a visitor signed in
// through visitor login has VisitorID set and an empty Subject, and may have Name, Email,
// EmailVerified and visitor roles in Roles.
type Claims struct {
	Subject  string   `json:"sub"`
	Name     string   `json:"name,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	Audience string   `json:"aud"`
	Caller   string   `json:"caller,omitempty"` // calling app, for service calls
	App      bool     `json:"app,omitempty"`    // the calling app calls as itself, with no viewer
	// Anonymous marks a visitor to a public page: no subject, name, groups, roles or caller.
	Anonymous bool `json:"anon,omitempty"`
	// VisitorID is the id of a signed-in visitor's account; Email and EmailVerified are only a
	// visitor's.
	VisitorID     string `json:"vid,omitempty"`
	Email         string `json:"email,omitempty"`
	EmailVerified bool   `json:"emv,omitempty"`
	IssuedAt      int64  `json:"iat"`
	Expires       int64  `json:"exp"`
}

func (c Claims) lifetimeOK() bool {
	return c.IssuedAt > 0 && c.Expires > c.IssuedAt &&
		c.Expires-c.IssuedAt <= int64(MaxLifetime/time.Second)
}

// shapeOK reports whether c has an audience and names either a viewer, with a subject of 1 to
// MaxSubject bytes, only the calling app, a signed-in visitor, or nobody, for a visitor to a
// public page.
func (c Claims) shapeOK() bool {
	noViewer := c.Subject == "" && c.Name == "" && len(c.Groups) == 0 && len(c.Roles) == 0
	switch {
	case c.Audience == "":
		return false
	case c.VisitorID != "":
		return c.visitorOK()
	case c.Email != "" || c.EmailVerified:
		return false
	case c.Anonymous:
		return noViewer && c.Caller == "" && !c.App
	case c.App:
		return noViewer && c.Caller != ""
	}
	return c.Subject != "" && len(c.Subject) <= MaxSubject
}

// visitorOK reports whether c names a signed-in visitor and nothing else.
func (c Claims) visitorOK() bool {
	return ValidVisitorID(c.VisitorID) && plainText(c.Name, MaxVisitorName) && plainText(c.Email, MaxVisitorEmail) &&
		(c.Email != "" || !c.EmailVerified) &&
		c.Subject == "" && len(c.Groups) == 0 && c.Caller == "" && !c.App && !c.Anonymous
}

// plainText reports whether s is at most limit bytes of valid UTF-8 with no control characters,
// line separators or text-direction controls. Zero-width joiners pass: names use them.
func plainText(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.ContainsFunc(s, breaksText)
}

// breaksText reports whether r is a control character, a line or paragraph separator, or a control
// that embeds, overrides or isolates the direction of the text after it.
func breaksText(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' ||
		r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}

// Sign returns a token for c signed with key.
func Sign(key ed25519.PrivateKey, c Claims) (string, error) {
	if !c.shapeOK() {
		return "", errors.New("viewer token: needs an audience and a subject of 1 to 512 bytes, for an app token a caller and no viewer, for a signed-in visitor a valid visitor id, name and email and no viewer or caller, or for a public page's visitor none of these")
	}
	if !c.lifetimeOK() {
		return "", errors.New("viewer token: lifetime must be positive and at most 60s")
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	p := enc.EncodeToString(payload)
	return prefix + p + "." + enc.EncodeToString(ed25519.Sign(key, []byte(sigContext+p))), nil
}

// Verify checks token against keys and returns its claims if it is valid at now for audience.
func Verify(keys []ed25519.PublicKey, token, audience string, now time.Time) (Claims, error) {
	c, err := decode(keys, token, audience)
	if err != nil {
		return Claims{}, err
	}
	n, skew := now.Unix(), int64(clockSkew/time.Second)
	if n < c.IssuedAt-skew || n >= c.Expires+skew {
		return Claims{}, ErrExpired
	}
	return c, nil
}

// VerifyIssued checks a token that was issued for audience and that the app hands back to the
// runner. It accepts the token for maxAge after it was issued, whether or not it has expired
// since, but refuses one issued in the future or with a lifetime over MaxLifetime.
func VerifyIssued(keys []ed25519.PublicKey, token, audience string, now time.Time, maxAge time.Duration) (Claims, error) {
	c, err := decode(keys, token, audience)
	if err != nil {
		return Claims{}, err
	}
	n, skew := now.Unix(), int64(clockSkew/time.Second)
	if c.IssuedAt > n+skew || c.IssuedAt < n-int64(maxAge/time.Second) {
		return Claims{}, ErrExpired
	}
	return c, nil
}

// decode checks everything about token except the time it is used at.
func decode(keys []ed25519.PublicKey, token, audience string) (Claims, error) {
	if len(token) > maxTokenLen || !strings.HasPrefix(token, prefix) {
		return Claims{}, ErrMalformed
	}
	p, s, ok := strings.Cut(token[len(prefix):], ".")
	if !ok || strings.Contains(s, ".") {
		return Claims{}, ErrMalformed
	}
	sig, err := enc.DecodeString(s)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Claims{}, ErrMalformed
	}
	if !verifyAny(keys, []byte(sigContext+p), sig) {
		return Claims{}, ErrSignature
	}
	payload, err := enc.DecodeString(p)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil || !c.shapeOK() {
		return Claims{}, ErrMalformed
	}
	if c.Audience != audience {
		return Claims{}, ErrAudience
	}
	if !c.lifetimeOK() {
		return Claims{}, ErrExpired
	}
	return c, nil
}

func verifyAny(keys []ed25519.PublicKey, msg, sig []byte) bool {
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, msg, sig) {
			return true
		}
	}
	return false
}
