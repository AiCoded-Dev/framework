package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"aicoded.dev/framework/manifest"
)

const (
	// maxPartSize is the largest part size aicoded takes from the platform; it holds a part in
	// memory.
	maxPartSize = 64 << 20
	// partTimeout bounds the sending of one part.
	partTimeout = 5 * time.Minute
	// maxRetries is how often an upload call the platform answers busy is sent again.
	maxRetries = 20
	// busyWait is the wait before a busy upload call is sent again when the platform names none.
	busyWait = 5 * time.Second
)

// retryCap is the longest wait before a busy upload call is sent again.
var retryCap = 30 * time.Second

var (
	uploadID  = regexp.MustCompile(`^[0-9a-z]{26}$`)
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// errBusy is the error of an upload call the platform still answers busy after maxRetries.
var errBusy = errors.New("the platform is busy: run the command again in a few minutes")

// FileUpload is an upload of a data file into an app's uploads on the platform, as StartUpload
// answers it: its id, the size of each part but the last, how many parts the file has and how
// many of them, from the first, the platform holds, and its state, receiving or finished.
type FileUpload struct {
	ID       string
	PartSize int64
	Parts    int
	Received int
	State    string
}

// UploadInfo is an upload in an app's uploads on the platform, as Uploads lists it: its sha256
// and size, its state (receiving, finished or deleting), how many of its parts the platform holds,
// when it finished, and what keeps it, such as "live", "release rel_…" or "preview".
type UploadInfo struct {
	SHA256   string
	Size     int64
	State    string
	Received int
	Parts    int
	Finished time.Time
	KeptBy   []string
}

// StartUpload starts the upload of a data file of size bytes with the sha256 into the uploads
// of the app, to be pinned as name in its store store, and returns it. An upload of the same
// sha256 that the app's uploads hold answers how many parts the platform has, all of them when it
// finished. The platform refuses before any byte is sent: In your own cloud (E-PUB-031), a name
// that held other data (E-PUB-033), uploads over the app's limit (E-PUB-028), and an app the
// builder does not own (E-PUB-005, E-PUB-006).
func (c *Client) StartUpload(ctx context.Context, app, sha string, size int64, store, name string) (FileUpload, error) {
	what := "the upload of " + store + " " + name
	body, err := json.Marshal(map[string]any{"sha256": sha, "size": size, "store": store, "name": name})
	if err != nil {
		return FileUpload{}, err
	}
	status, answer, err := c.uploadCall(ctx, c.HTTP, app, http.MethodPost, "", "application/json", body, nil)
	if err != nil {
		return FileUpload{}, err
	}
	if status != http.StatusCreated {
		return FileUpload{}, uploadRefusal(app, status, answer, "the platform refused "+what)
	}
	var a struct {
		ID       string `json:"id"`
		PartSize int64  `json:"part_size"`
		Parts    int    `json:"parts"`
		Received int    `json:"received"`
		State    string `json:"state"`
	}
	if json.Unmarshal(answer, &a) != nil || !uploadID.MatchString(a.ID) || a.PartSize < 1 || a.PartSize > maxPartSize ||
		int64(a.Parts) != (size+a.PartSize-1)/a.PartSize || a.Received < 0 || a.Received > a.Parts ||
		a.State != "receiving" && a.State != "finished" || a.State == "finished" && a.Received != a.Parts {
		return FileUpload{}, errors.New("the platform's answer to " + what + " is not valid")
	}
	return FileUpload(a), nil
}

// PutPart sends part n, counted from 0, of the upload id of the app: size bytes read from body,
// whose sha256 must be sha. It reads the part into memory first and sends nothing when its bytes
// do not match. A part out of order or whose bytes the platform finds other than sha is E-PUB-029.
func (c *Client) PutPart(ctx context.Context, app, id string, n int, sha string, body io.Reader, size int64) error {
	if !uploadID.MatchString(id) || n < 0 || size < 1 || size > maxPartSize {
		return errors.New("not a part of an upload")
	}
	part := make([]byte, size)
	if _, err := io.ReadFull(body, part); err != nil {
		return err
	}
	if sum := sha256.Sum256(part); hex.EncodeToString(sum[:]) != sha {
		return errors.New("part " + strconv.Itoa(n) + " changed while it was read")
	}
	hc := *c.HTTP
	hc.Timeout = partTimeout
	status, answer, err := c.uploadCall(ctx, &hc, app, http.MethodPut, "/"+id+"/parts/"+strconv.Itoa(n), "application/octet-stream", part,
		http.Header{"Aicoded-Part-Sha256": {sha}})
	if err != nil {
		return err
	}
	if status != http.StatusNoContent {
		return uploadRefusal(app, status, answer, "the platform refused part "+strconv.Itoa(n)+" of the upload")
	}
	return nil
}

// FinishUpload finishes the upload id of the app once the platform holds all its parts, and
// returns the sha256 the platform stored. A file whose sha256 or size is not the declared one is
// E-PUB-029, and the platform then deletes its parts.
func (c *Client) FinishUpload(ctx context.Context, app, id string) (string, error) {
	if !uploadID.MatchString(id) {
		return "", errors.New("not an upload's id")
	}
	status, answer, err := c.uploadCall(ctx, c.HTTP, app, http.MethodPost, "/"+id+"/finish", "", nil, nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", uploadRefusal(app, status, answer, "the platform refused to finish the upload")
	}
	var a struct {
		SHA256 string `json:"sha256"`
	}
	if json.Unmarshal(answer, &a) != nil || !sha256Hex.MatchString(a.SHA256) {
		return "", errors.New("the platform's answer to the finish of the upload is not valid")
	}
	return a.SHA256, nil
}

// Uploads lists the uploads of the app, or only the one of the sha256 sha unless it is "".
func (c *Client) Uploads(ctx context.Context, app, sha string) ([]UploadInfo, error) {
	query := ""
	if sha != "" {
		query = "?sha256=" + url.QueryEscape(sha)
	}
	status, answer, err := c.uploadCall(ctx, c.HTTP, app, http.MethodGet, query, "", nil, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, uploadRefusal(app, status, answer, "the platform refused to list the uploads of "+app)
	}
	var a struct {
		Uploads []struct {
			SHA256     string   `json:"sha256"`
			Size       int64    `json:"size"`
			State      string   `json:"state"`
			Received   int      `json:"received"`
			Parts      int      `json:"parts"`
			FinishedMS int64    `json:"finished_ms"`
			KeptBy     []string `json:"kept_by"`
		} `json:"uploads"`
	}
	if json.Unmarshal(answer, &a) != nil {
		return nil, errors.New("the platform's answer about the uploads of " + app + " is not valid")
	}
	out := make([]UploadInfo, 0, len(a.Uploads))
	for _, u := range a.Uploads {
		if !sha256Hex.MatchString(u.SHA256) || u.Size < 0 || u.Received < 0 || u.Received > u.Parts || u.FinishedMS < 0 {
			return nil, errors.New("the platform's answer about the uploads of " + app + " is not valid")
		}
		info := UploadInfo{SHA256: u.SHA256, Size: u.Size, State: clean(u.State, 16), Received: u.Received, Parts: u.Parts, KeptBy: []string{}}
		if u.FinishedMS > 0 {
			info.Finished = time.UnixMilli(u.FinishedMS).UTC()
		}
		for _, k := range u.KeptBy {
			info.KeptBy = append(info.KeptBy, clean(k, 64))
		}
		out = append(out, info)
	}
	return out, nil
}

// DropUpload deletes the upload of the sha256 sha from the uploads of the app. One that something
// keeps is E-PUB-032, whose message names what keeps it.
func (c *Client) DropUpload(ctx context.Context, app, sha string) error {
	body, err := json.Marshal(map[string]string{"sha256": sha})
	if err != nil {
		return err
	}
	status, answer, err := c.uploadCall(ctx, c.HTTP, app, http.MethodPost, "/drop", "application/json", body, nil)
	if err != nil {
		return err
	}
	e := parseError(answer)
	switch {
	case status == http.StatusNoContent:
		return nil
	case status == http.StatusNotFound && e.Code == "":
		return errors.New("the uploads of " + app + " hold no upload " + sha)
	}
	return uploadRefusal(app, status, answer, "the platform refused to drop the upload "+sha)
}

// uploadCall sends a request of method to the uploads of the app at path below them, as call does,
// with the header extra. An answer 503 is sent again after the wait its Retry-After names, at most
// retryCap, and at most maxRetries times; then it is errBusy.
func (c *Client) uploadCall(ctx context.Context, hc *http.Client, app, method, path, contentType string, body []byte,
	extra http.Header) (int, []byte, error) {
	if !manifest.ValidApp(app) {
		return 0, nil, errors.New("not an app's name: " + clean(app, 64))
	}
	for try := 0; ; try++ {
		status, header, answer, err := c.callHeader(ctx, hc, method, "/v1/apps/"+url.PathEscape(app)+"/uploads"+path, contentType, body,
			maxAnswer, extra)
		if err != nil || status != http.StatusServiceUnavailable {
			return status, answer, err
		}
		if try == maxRetries {
			return 0, nil, errBusy
		}
		wait := busyWait
		if s, err := strconv.Atoi(header.Get("Retry-After")); err == nil && s >= 0 {
			wait = time.Duration(s) * time.Second
		}
		t := time.NewTimer(min(wait, retryCap))
		select {
		case <-ctx.Done():
			t.Stop()
			return 0, nil, ctx.Err()
		case <-t.C:
		}
	}
}

// uploadRefusal is the error of an answer status of the uploads of the app that is not their
// success: a known code's, E-PUB-005 for a 403 without one, as previews answer an app the builder
// may not use, and msg when the platform gives no description.
func uploadRefusal(app string, status int, answer []byte, msg string) error {
	e := parseError(answer)
	switch {
	case known(e.Code):
		return refusal(e, e.Code, msg)
	case status == http.StatusForbidden:
		return refusal(e, "E-PUB-005", "the app "+app+" belongs to another builder")
	}
	return unexpected(status, answer)
}
