package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"aicoded.dev/framework/internal/errs"
)

const (
	clientID = "aicoded"
	// scope is the scope aicoded asks for; the platform decides the scopes it grants.
	scope = "app:create"
	// refreshBefore is how long before it expires an access token is refreshed.
	refreshBefore = 30 * time.Second
	// maxAnswer is the largest answer read from the platform, but for a publish's.
	maxAnswer = 1 << 20
	// maxCodeWait is the longest a sign-in with a code waits, whatever the platform says.
	maxCodeWait = 15 * time.Minute
)

// ErrNoOrg is Login's error when it has no organisation to sign in to.
var ErrNoOrg = errors.New("no organisation to sign in to")

// ErrSeveralSignIns is the error of a client with no organisation when the platform has sign-ins
// to several organisations, so that it cannot tell which one to use.
var ErrSeveralSignIns = errors.New("signed in to several organisations: name one with --org <organisation>")

// ErrNotRevoked is the error of Logout and LogoutAll when they deleted a sign-in but the platform
// did not revoke it.
var ErrNotRevoked = errors.New("the platform did not revoke the sign-in")

// ErrCancelled is Login's error when its context ends before the sign-in does.
var ErrCancelled = errors.New("sign-in cancelled")

// Whoami is who a sign-in is for.
type Whoami struct {
	Org    string   `json:"org"`
	Email  string   `json:"email"`
	Scopes []string `json:"scopes"`
	// Err is, in an answer of WhoamiAll, why the platform did not say who the sign-in to Org is for.
	Err error `json:"-"`
}

// Client signs a builder in to the platform at one address and keeps the sign-ins. It uses the
// sign-in to its organisation, or, without one, the only sign-in kept for the platform.
type Client struct {
	// HTTP makes the requests to the platform. It must not follow redirects.
	HTTP *http.Client
	// Timeout is how long a sign-in in the browser may take.
	Timeout time.Duration

	address string
	org     string
	out     io.Writer
}

// New returns a client of the platform at address, which Address returned, that gives a sign-in
// in the browser 5 minutes and sends VersionHeader with every request. It tells the person what
// to do to sign in on out.
func New(address string, out io.Writer) *Client {
	return &Client{
		HTTP: &http.Client{Timeout: 30 * time.Second, Transport: versionTransport{http.DefaultTransport, Version()},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Timeout: 5 * time.Minute,
		address: address,
		out:     out,
	}
}

// WithOrg returns a copy of the client that uses the sign-in to the organisation org.
func (c *Client) WithOrg(org string) *Client {
	cp := *c
	cp.org = org
	return &cp
}

// Login signs in to the organisation org: in a browser on this computer, or, with device, with a
// code entered in a browser on any device. Without org, it returns ErrNoOrg. It keeps the new
// sign-in next to those to other organisations, revokes the one to org it replaces, and returns
// it. When ctx ends first, it returns ErrCancelled.
func (c *Client) Login(ctx context.Context, org string, device bool) (Credentials, error) {
	if org == "" {
		return Credentials{}, ErrNoOrg
	}
	if !ValidOrg(org) {
		return Credentials{}, fmt.Errorf("%q is not an organisation's name: 2 to 39 lowercase letters, digits and dashes", clean(org, 64))
	}
	if _, _, err := read(); err != nil {
		return Credentials{}, err
	}
	var tok *oauth2.Token
	var err error
	if device {
		tok, err = c.codeLogin(ctx, org)
	} else {
		tok, err = c.browserLogin(ctx, org)
	}
	if err != nil && ctx.Err() != nil {
		return Credentials{}, ErrCancelled
	}
	if err != nil {
		return Credentials{}, err
	}
	cr, err := credentials(org, tok)
	if err != nil {
		return Credentials{}, err
	}
	replaced, err := swap(c.address, cr)
	if err != nil {
		return Credentials{}, err
	}
	if replaced.RefreshToken != "" {
		_ = c.revoke(ctx, replaced.RefreshToken)
	}
	return cr, nil
}

// userCode is a code the person enters in the browser.
var userCode = regexp.MustCompile(`^[A-Z]{4}-[A-Z]{4}$`)

// codeLogin signs in with the device flow: it shows the page to open and the code to enter
// there, and polls as the platform says until the sign-in ends.
func (c *Client) codeLogin(ctx context.Context, org string) (*oauth2.Token, error) {
	cfg := c.config("")
	da, err := cfg.DeviceAuth(c.ctx(ctx), oauth2.SetAuthURLParam("org", org))
	if err != nil {
		return nil, failed("start the sign-in", org, err)
	}
	if !visible(da.DeviceCode, 4096) || !userCode.MatchString(da.UserCode) || !visible(da.VerificationURI, 512) ||
		!strings.HasPrefix(da.VerificationURI, c.address+"/") || da.Interval < 0 || da.Interval > 60 {
		return nil, errors.New("the platform's answer to the sign-in with a code is not valid")
	}
	_, _ = fmt.Fprintf(c.out, "To sign in to %s, open\n\n    %s\n\nin a browser on any device, and enter the code %s\n",
		org, da.VerificationURI, da.UserCode)
	wait, cancel := context.WithTimeout(c.ctx(ctx), maxCodeWait)
	defer cancel()
	tok, err := cfg.DeviceAccessToken(wait, da)
	var re *oauth2.RetrieveError
	switch {
	case err == nil:
		return tok, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &re) && re.ErrorCode == "expired_token":
		return nil, errs.New("E-CLI-008", "the code expired before the sign-in was finished",
			"run aicoded login --org "+org+" --device again, and finish the sign-in before the code expires")
	}
	return nil, failed("finish the sign-in", org, err)
}

// credentials returns the sign-in to org that tok holds.
func credentials(org string, tok *oauth2.Token) (Credentials, error) {
	if !visible(tok.AccessToken, 4096) || !visible(tok.RefreshToken, 4096) || !strings.EqualFold(tok.Type(), "Bearer") ||
		tok.Expiry.IsZero() {
		return Credentials{}, errors.New("the platform's tokens are not valid")
	}
	return Credentials{Org: org, AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, Expires: tok.Expiry.UTC().Round(0)}, nil
}

// Token returns the access token of the client's sign-in, refreshed first when it expires within
// 30 seconds. It holds the lock on the credentials file meanwhile, so that of the aicoded
// commands that run at once only one refreshes the sign-in, and the others use its new token.
// Without a sign-in it is E-CLI-004, and with several and no organisation, ErrSeveralSignIns.
// When the platform no longer refreshes the sign-in, Token deletes it and returns E-CLI-004 too.
// When the platform cannot refresh it right now, Token keeps it and returns E-CLI-009, and when
// the platform no longer accepts this aicoded, Token keeps it and returns E-CLI-011.
func (c *Client) Token(ctx context.Context) (string, error) {
	return c.token(ctx, "")
}

// Refresh refreshes the sign-in at once, as Token does when it expires, and returns its new
// access token. stale is the access token the platform refused for want of a scope: when another
// command has refreshed the sign-in since, Refresh returns the new token as it is. A refresh
// brings the scopes of the apps the builder owns now, such as the app its first publish created.
func (c *Client) Refresh(ctx context.Context, stale string) (string, error) {
	return c.token(ctx, stale)
}

// token is Token, which also refreshes the sign-in while its access token is stale.
func (c *Client) token(ctx context.Context, stale string) (string, error) {
	unlock, err := lock(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	cr, err := c.chosen()
	if err != nil {
		return "", err
	}
	if time.Until(cr.Expires) > refreshBefore && cr.AccessToken != stale {
		return cr.AccessToken, nil
	}
	tok, err := c.config("").TokenSource(c.ctx(ctx), &oauth2.Token{RefreshToken: cr.RefreshToken}).Token()
	if old := outdated(err); old != nil {
		return "", old
	}
	var re *oauth2.RetrieveError
	switch {
	case errors.As(err, &re) && re.ErrorCode == "invalid_grant":
		if err := remove(c.address, cr.Org); err != nil {
			return "", err
		}
		msg := "your sign-in to " + c.where(cr.Org) + " has ended"
		if re.ErrorDescription != "" {
			msg += ": " + clean(re.ErrorDescription, 300)
		}
		return "", signedOut(msg)
	case err != nil && ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil && temporary(err):
		return "", notRefreshed(err)
	case err != nil:
		return "", failed("refresh the sign-in", cr.Org, err)
	}
	next, err := credentials(cr.Org, tok)
	if err != nil {
		return "", err
	}
	if err := save(c.address, next); err != nil {
		return "", err
	}
	return next.AccessToken, nil
}

// chosen returns the client's sign-in, which it reads without the lock on the credentials file:
// the one to its organisation, or, without one, the only one kept for the platform. None is
// E-CLI-004, and several when the client has no organisation, ErrSeveralSignIns.
func (c *Client) chosen() (Credentials, error) {
	if c.org != "" {
		cr, err := Load(c.address, c.org)
		if err == nil && cr.RefreshToken == "" {
			err = signedOut("not signed in to " + c.where(c.org))
		}
		return cr, err
	}
	all, err := LoadAll(c.address)
	switch {
	case err != nil:
		return Credentials{}, err
	case len(all) == 0:
		return Credentials{}, signedOut("not signed in to " + c.where(""))
	case len(all) > 1:
		return Credentials{}, ErrSeveralSignIns
	}
	return all[0], nil
}

// where names the platform, and the organisation org at it when org is set.
func (c *Client) where(org string) string {
	if org == "" {
		return "the platform at " + c.address
	}
	return org + " at the platform at " + c.address
}

// temporary reports whether err, of a request to the platform's OAuth endpoints, is a failure
// that may pass: no connection, no answer in time, an answer with a 5xx status, or the error
// server_error or temporarily_unavailable.
func temporary(err error) bool {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		return re.ErrorCode == "server_error" || re.ErrorCode == "temporarily_unavailable" ||
			re.Response != nil && re.Response.StatusCode >= 500
	}
	var ue *url.Error
	var oe *net.OpError
	return errors.As(err, &ue) &&
		(ue.Timeout() || errors.As(ue.Err, &oe) || errors.Is(ue.Err, io.EOF) || errors.Is(ue.Err, io.ErrUnexpectedEOF))
}

// notRefreshed is E-CLI-009 for err, a temporary failure of a refresh.
func notRefreshed(err error) error {
	msg := "the platform could not refresh your sign-in right now"
	var re *oauth2.RetrieveError
	var ue *url.Error
	switch {
	case errors.As(err, &re) && re.Response != nil:
		msg += fmt.Sprintf(": it answered %d", re.Response.StatusCode)
		if re.ErrorCode != "" {
			msg += ": " + clean(re.ErrorCode, 64)
		}
		if re.ErrorDescription != "" {
			msg += ": " + clean(re.ErrorDescription, 300)
		}
	case errors.As(err, &ue):
		msg += ": " + clean(ue.Err.Error(), 300)
	}
	return errs.New("E-CLI-009", msg, "try again in a minute: your sign-in is kept")
}

func signedOut(msg string) error {
	return errs.New("E-CLI-004", msg, "run aicoded login --org <your organisation>")
}

// Whoami asks the platform who the client's sign-in is for, after refreshing it when needed.
func (c *Client) Whoami(ctx context.Context) (Whoami, error) {
	tok, err := c.Token(ctx)
	if err != nil {
		return Whoami{}, err
	}
	return c.whoami(ctx, tok)
}

// WhoamiAll asks the platform who each sign-in kept for it is for, by organisation. A sign-in it
// cannot tell has its organisation and its error in Err. Without a sign-in it is E-CLI-004, and
// once ctx is done, ctx's error.
func (c *Client) WhoamiAll(ctx context.Context) ([]Whoami, error) {
	all, err := LoadAll(c.address)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, signedOut("not signed in to " + c.where(""))
	}
	who := make([]Whoami, 0, len(all))
	for _, cr := range all {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		w, err := c.WithOrg(cr.Org).Whoami(ctx)
		if err != nil {
			w = Whoami{Org: cr.Org, Err: err}
		}
		who = append(who, w)
	}
	return who, nil
}

func (c *Client) whoami(ctx context.Context, token string) (Whoami, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address+"/v1/whoami", nil)
	if err != nil {
		return Whoami{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	body, status, err := c.do(req)
	if err != nil {
		return Whoami{}, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Whoami{}, signedOut(c.where(c.org) + " no longer accepts your sign-in")
	case http.StatusUpgradeRequired:
		return Whoami{}, refusal(parseError(body), "E-CLI-011", outdatedMsg)
	default:
		return Whoami{}, fmt.Errorf("the platform answered %d%s", status, reason(body))
	}
	var w Whoami
	if err := json.Unmarshal(body, &w); err != nil || w.Org == "" || w.Email == "" {
		return Whoami{}, errors.New("the platform's answer to whoami is not valid")
	}
	w.Org, w.Email = clean(w.Org, 64), clean(w.Email, 320)
	scopes := make([]string, 0, len(w.Scopes))
	for _, s := range w.Scopes {
		scopes = append(scopes, clean(s, 128))
	}
	w.Scopes = scopes
	return w, nil
}

// Logout deletes the sign-in to the organisation org, or, without org, the client's sign-in, and
// revokes it at the platform (RFC 7009). Without a sign-in it is E-CLI-004, and with several and no
// organisation, ErrSeveralSignIns. It deletes the sign-in even when the platform cannot revoke it,
// and then returns ErrNotRevoked.
func (c *Client) Logout(ctx context.Context, org string) error {
	if org != "" {
		c = c.WithOrg(org)
	}
	unlock, err := lock(ctx)
	if err != nil {
		return err
	}
	cr, err := c.chosen()
	if err == nil {
		err = remove(c.address, cr.Org)
	}
	unlock()
	if cr.RefreshToken != "" && c.revoke(ctx, cr.RefreshToken) != nil && err == nil {
		err = fmt.Errorf("%w to %s", ErrNotRevoked, cr.Org)
	}
	return err
}

// LogoutAll deletes every sign-in kept for the platform and revokes each at the platform. Without
// one it is E-CLI-004. It deletes them even when the platform cannot revoke them, and then returns
// ErrNotRevoked, naming their organisations.
func (c *Client) LogoutAll(ctx context.Context) error {
	unlock, err := lock(ctx)
	if err != nil {
		return err
	}
	all, err := LoadAll(c.address)
	if err == nil {
		err = removeAll(c.address)
	}
	unlock()
	if err == nil && len(all) == 0 {
		return signedOut("not signed in to " + c.where(""))
	}
	var kept []string
	for _, cr := range all {
		if c.revoke(ctx, cr.RefreshToken) != nil {
			kept = append(kept, cr.Org)
		}
	}
	if err == nil && len(kept) > 0 {
		err = fmt.Errorf("%w to %s", ErrNotRevoked, strings.Join(kept, ", "))
	}
	return err
}

// revoke asks the platform to revoke the refresh token and the sign-in it belongs to.
func (c *Client) revoke(ctx context.Context, refresh string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form := url.Values{"token": {refresh}, "token_type_hint": {"refresh_token"}, "client_id": {clientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address+"/oauth/revoke", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, status, err := c.do(req)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("the platform answered %d", status)
	}
	return err
}

// do sends req and returns the answer's body and status. It follows no redirect.
func (c *Client) do(req *http.Request) ([]byte, int, error) {
	return send(c.HTTP, req, maxAnswer)
}

// send sends req with hc and returns the answer's body and status. A body longer than limit
// bytes is an error.
func send(hc *http.Client, req *http.Request, limit int64) ([]byte, int, error) {
	body, status, _, err := sendHeader(hc, req, limit)
	return body, status, err
}

// sendHeader is send that also returns the answer's header.
func sendHeader(hc *http.Client, req *http.Request, limit int64) ([]byte, int, http.Header, error) {
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("reach the platform: %s", clean(err.Error(), 300))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, 0, nil, fmt.Errorf("read the platform's answer: %s", clean(err.Error(), 300))
	}
	if int64(len(body)) > limit {
		return nil, 0, nil, fmt.Errorf("the platform's answer is larger than %d MiB, more than aicoded reads", limit>>20)
	}
	return body, resp.StatusCode, resp.Header, nil
}

// config returns the OAuth configuration of aicoded at the platform, with the loopback address
// redirect.
func (c *Client) config(redirect string) *oauth2.Config {
	return &oauth2.Config{ClientID: clientID, RedirectURL: redirect, Scopes: []string{scope},
		Endpoint: oauth2.Endpoint{AuthURL: c.address + "/oauth/authorize", TokenURL: c.address + "/oauth/token",
			DeviceAuthURL: c.address + "/oauth/device", AuthStyle: oauth2.AuthStyleInParams}}
}

// ctx returns ctx with the client's HTTP client, which oauth2 sends its requests with.
func (c *Client) ctx(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, c.HTTP)
}

// failed returns the error of a request to the platform's OAuth endpoints about a sign-in to org:
// E-CLI-011 when the platform no longer accepts this aicoded, and E-CLI-006 when it refused it
// with another RFC 6749 error.
func failed(what, org string, err error) error {
	if old := outdated(err); old != nil {
		return old
	}
	var re *oauth2.RetrieveError
	switch {
	case errors.As(err, &re) && re.ErrorCode != "":
		return refused(org, re.ErrorCode, re.ErrorDescription)
	case errors.As(err, &re) && re.Response != nil:
		return fmt.Errorf("%s: the platform answered %d", what, re.Response.StatusCode)
	}
	return fmt.Errorf("%s: %s", what, clean(err.Error(), 300))
}

// refused is E-CLI-006 for a sign-in to org, quoting the platform's error and its description.
func refused(org, code, description string) error {
	fix := "run aicoded login --org " + org + " again; if the platform refuses you again, ask your administrator"
	switch {
	case code == "access_denied" &&
		(strings.HasPrefix(description, "not in the builder group") || strings.HasPrefix(description, "not invited to")):
		fix = "ask your administrator to add you to the builder group"
	case code == "invalid_request" && description == "no organisation has that name":
		fix = "check the organisation's name with your administrator, then run aicoded login --org <organisation>"
	}
	msg := "the platform refused the sign-in: " + clean(code, 64)
	if description != "" {
		msg += ": " + clean(description, 300)
	}
	return errs.New("E-CLI-006", msg, fix)
}

// reason returns ": <error>: <description>" of an RFC 6749 error answer, or "".
func reason(body []byte) string {
	var e struct {
		Code        string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &e) != nil || e.Code == "" {
		return ""
	}
	return ": " + clean(e.Code, 64) + ": " + clean(e.Description, 300)
}
