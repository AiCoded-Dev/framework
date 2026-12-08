package platform

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"aicoded.dev/framework/internal/errs"
)

// LoginCodeGrant is the grant type that redeems a one-time sign-in code of the aicoded.cloud
// MCP's cli_login at the platform's token endpoint.
const LoginCodeGrant = "https://aicoded.cloud/oauth/grant-type/login-code"

// codeFix is the fix of E-CLI-013.
const codeFix = "run aicoded login --begin again and ask your assistant for a new code"

const (
	// verifierLife is how long a verifier that Begin makes is kept.
	verifierLife = 10 * time.Minute
	// maxExpiresIn is the longest lifetime, in seconds, of an access token that aicoded accepts.
	maxExpiresIn = 1 << 31
)

var (
	// loginCode is a one-time sign-in code, lower-cased.
	loginCode = regexp.MustCompile(`^[a-z2-7]{26}$`)
	// verifierText is a verifier: 32 bytes in base64url.
	verifierText = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// verifier is the secret of a sign-in with a one-time code, which never leaves this computer,
// and the platform it was made for, until it expires.
type verifier struct {
	Verifier string    `json:"verifier"`
	Platform string    `json:"platform"`
	Expires  time.Time `json:"expires"`
}

// verifierPath returns the file that keeps the verifier, next to the credentials file.
func verifierPath() (string, error) {
	p, err := credentialsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "login-verifier.json"), nil
}

// Begin starts a sign-in with a one-time code at the platform at address. It makes a verifier of
// 32 random bytes, keeps it with the address until 10 minutes after now, in place of any it kept
// before, and returns its challenge: the base64url SHA-256 of the verifier, 43 characters, which
// cli_login takes. A folder that others can open is E-CLI-007.
func Begin(address string, now time.Time) (challenge string, err error) {
	v := verifier{Verifier: random(), Platform: address, Expires: now.Add(verifierLife).UTC().Round(0)}
	unlock, err := lock(context.Background())
	if err != nil {
		return "", err
	}
	defer unlock()
	p, err := verifierPath()
	if err != nil {
		return "", err
	}
	if err := write(p, v); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(v.Verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// LoginCode signs in with code, a one-time code that cli_login gave for the challenge of Begin,
// and the verifier Begin kept. It keeps the sign-in under the organisation the platform's answer
// names, next to those to other organisations, revokes the one to it that it replaces, and
// returns it. A code that is not one is E-CLI-013 before any request. So is a verifier that is
// missing, has expired or was made for another platform, which it deletes. Once the platform
// answered it deletes the verifier, since the platform uses the code up at the first attempt,
// and its refusal of the code is E-CLI-013 too.
func (c *Client) LoginCode(ctx context.Context, code string) (Credentials, error) {
	code = strings.ToLower(code)
	if !loginCode.MatchString(code) {
		return Credentials{}, codeRefused()
	}
	unlock, err := lock(ctx)
	if err != nil {
		return Credentials{}, err
	}
	cr, replaced, err := c.redeem(ctx, code)
	unlock()
	if err != nil {
		return Credentials{}, err
	}
	if replaced.RefreshToken != "" {
		_ = c.revoke(ctx, replaced.RefreshToken)
	}
	return cr, nil
}

// redeem is LoginCode for a caller that holds the lock on the credentials file. It also returns
// the sign-in it replaced.
func (c *Client) redeem(ctx context.Context, code string) (cr, replaced Credentials, err error) {
	if _, _, err := read(); err != nil {
		return Credentials{}, Credentials{}, err
	}
	p, err := verifierPath()
	if err != nil {
		return Credentials{}, Credentials{}, err
	}
	v, err := c.takeVerifier(p, time.Now())
	if err != nil {
		return Credentials{}, Credentials{}, err
	}
	form := url.Values{"client_id": {clientID}, "grant_type": {LoginCodeGrant}, "code": {code}, "code_verifier": {v}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Credentials{}, Credentials{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	body, status, err := c.do(req)
	if status != 0 {
		_ = os.Remove(p)
	}
	if err != nil {
		return Credentials{}, Credentials{}, fmt.Errorf("finish the sign-in: %w", err)
	}
	if cr, err = c.answer(body, status); err != nil {
		return Credentials{}, Credentials{}, err
	}
	if replaced, err = Load(c.address, cr.Org); err != nil {
		return Credentials{}, Credentials{}, err
	}
	return cr, replaced, save(c.address, cr)
}

// takeVerifier returns the verifier kept in the file p for the client's platform at now. One that
// is missing, has expired, was made for another platform or that others can read is E-CLI-013,
// and the file is deleted.
func (c *Client) takeVerifier(p string, now time.Time) (string, error) {
	v, err := readVerifier(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", codeRefused()
	}
	if err != nil || !verifierText.MatchString(v.Verifier) || v.Platform != c.address ||
		!now.Before(v.Expires) || v.Expires.Sub(now) > verifierLife {
		_ = os.Remove(p)
		return "", codeRefused()
	}
	return v.Verifier, nil
}

// readVerifier reads the verifier file p, which must be a file only the user can read.
func readVerifier(p string) (verifier, error) {
	fh, err := os.Open(filepath.Clean(p))
	if err != nil {
		return verifier{}, err
	}
	defer func() { _ = fh.Close() }()
	fi, err := fh.Stat()
	if err != nil {
		return verifier{}, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 != 0 {
		return verifier{}, errors.New("not a file only the user can read")
	}
	var v verifier
	err = json.NewDecoder(io.LimitReader(fh, 4096)).Decode(&v)
	return v, err
}

// answer returns the sign-in of the token endpoint's answer to a one-time code.
func (c *Client) answer(body []byte, status int) (Credentials, error) {
	if status != http.StatusOK {
		e := parseError(body)
		if old := unsupported(e.Error, e.Description); old != nil {
			return Credentials{}, old
		}
		switch {
		case e.Error == "invalid_grant":
			return Credentials{}, codeRefused()
		case e.Error != "":
			msg := "the platform refused the sign-in: " + clean(e.Error, 64)
			if e.Description != "" {
				msg += ": " + clean(e.Description, 300)
			}
			return Credentials{}, errs.New("E-CLI-006", msg, codeFix+"; if the platform refuses you again, ask your administrator")
		}
		return Credentials{}, fmt.Errorf("finish the sign-in: the platform answered %d", status)
	}
	var a struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Org          string `json:"org"`
	}
	if err := json.Unmarshal(body, &a); err != nil || !ValidOrg(a.Org) || a.ExpiresIn <= 0 || a.ExpiresIn > maxExpiresIn {
		return Credentials{}, errors.New("the platform's answer to the sign-in with a code is not valid")
	}
	return credentials(a.Org, &oauth2.Token{AccessToken: a.AccessToken, TokenType: a.TokenType, RefreshToken: a.RefreshToken,
		Expiry: time.Now().Add(time.Duration(a.ExpiresIn) * time.Second)})
}

// codeRefused is E-CLI-013.
func codeRefused() error {
	return errs.New("E-CLI-013", "the sign-in code is not valid", codeFix)
}
