package platformtest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"aicoded.dev/framework/manifest"
)

// PartSize is the size of each part of an upload but the last.
const PartSize = 8 << 20

// fakeUpload is an upload of a data file into an app's uploads, with the parts it holds.
type fakeUpload struct {
	id, sha256 string
	size       int64
	parts      int
	data       [][]byte
	finished   time.Time
	keptBy     []string
}

func (u *fakeUpload) state() string {
	if u.finished.IsZero() {
		return "receiving"
	}
	return "finished"
}

// fileUploads is the state of the fake's uploads.
type fileUploads struct {
	// byApp holds each app's uploads by the app's name.
	byApp map[string][]*fakeUpload
	// partRequests holds the part number of each part request, oldest first.
	partRequests []int
	// dropPart is the part whose next dropTimes requests lose their connection; busy is how many
	// part requests answer 503.
	dropPart, dropTimes, busy int
	refusal                   *refusal
	// onPart is called with the number of each part request before it is answered, or nil.
	onPart func(n int)
}

// AddFileUpload adds to the uploads of the app name an upload of data of which the platform holds
// received parts, finished when it holds them all, and kept by keptBy.
func (p *Platform) AddFileUpload(name string, data []byte, received int, keptBy ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	sum := sha256.Sum256(data)
	u := newUpload(hex.EncodeToString(sum[:]), int64(len(data)))
	for n := range received {
		u.data = append(u.data, data[n*PartSize:min((n+1)*PartSize, len(data))])
	}
	if received == u.parts {
		u.finished = time.Now()
	}
	u.keptBy = keptBy
	p.uploadsOf()[name] = append(p.uploadsOf()[name], u)
}

// UploadedData returns the bytes of the finished upload sha of the app name, or nil.
func (p *Platform) UploadedData(name, sha string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.uploadBySHA(name, sha)
	if u == nil || u.finished.IsZero() {
		return nil
	}
	return bytes.Join(u.data, nil)
}

// PartRequests returns the part number of each part request it got, oldest first.
func (p *Platform) PartRequests() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.files.partRequests)
}

// DropPart closes the connection of the next times requests of part n without an answer, and
// without keeping the part.
func (p *Platform) DropPart(n, times int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files.dropPart, p.files.dropTimes = n, times
}

// OnPart calls f with the number of each part request before the request is answered, as
// another program would act while the part is sent. f must not call the platform.
func (p *Platform) OnPart(f func(n int)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files.onPart = f
}

// BusyParts answers the next n part requests 503 with Retry-After: 5, as a busy platform does.
func (p *Platform) BusyParts(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files.busy = n
}

// RefuseFileUpload refuses the next start of an upload with status, the error errorCode, the
// framework's code and the description.
func (p *Platform) RefuseFileUpload(status int, errorCode, code, description string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files.refusal = &refusal{status, errorCode, code, description}
}

func newUpload(sha string, size int64) *fakeUpload {
	return &fakeUpload{id: strings.TrimPrefix(publishID(), "pub_"), sha256: sha, size: size, parts: int((size + PartSize - 1) / PartSize)}
}

// uploadsOf returns the uploads of every app. The caller holds p.mu.
func (p *Platform) uploadsOf() map[string][]*fakeUpload {
	if p.files.byApp == nil {
		p.files.byApp = map[string][]*fakeUpload{}
	}
	return p.files.byApp
}

// uploadBySHA returns the upload sha of the app name, or nil. The caller holds p.mu.
func (p *Platform) uploadBySHA(name, sha string) *fakeUpload {
	for _, u := range p.uploadsOf()[name] {
		if u.sha256 == sha {
			return u
		}
	}
	return nil
}

// filesApp checks a request about the uploads of the app in its path as the platform does: the
// token must carry the app's files scope. It reads the JSON body into in, unless in is nil, and
// returns the app's name. It answers the request and returns false when it is refused. The caller
// holds p.mu.
func (p *Platform) filesApp(w http.ResponseWriter, r *http.Request, in any) (string, bool) {
	s, ok := p.builderCall(w, r, in)
	if !ok {
		return "", false
	}
	a := p.app(r.PathValue("app"))
	switch {
	case a == nil:
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-019", "your organisation has no app of that name")
		return "", false
	case a.archived || !may(s, a, "files"):
		notYours(w, a)
		return "", false
	}
	return a.name, true
}

// startUpload starts an upload as the platform does: a finished upload of the same sha256
// answers that it holds every part, an unfinished one its parts so far.
func (p *Platform) startUpload(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
		Store  string `json:"store"`
		Name   string `json:"name"`
	}
	name, ok := p.filesApp(w, r, &in)
	if !ok {
		return
	}
	u := p.uploadBySHA(name, in.SHA256)
	switch f := p.files.refusal; {
	case f != nil:
		p.files.refusal = nil
		apiError(w, f.status, f.errorCode, f.code, f.description)
		return
	case len(in.SHA256) != 64 || strings.Trim(in.SHA256, "0123456789abcdef") != "" || in.Size < 1 || in.Store == "":
		apiError(w, http.StatusBadRequest, "invalid_request", "", "the body is not valid")
		return
	case manifest.CheckFileName(in.Name) != nil:
		apiError(w, http.StatusBadRequest, "invalid_request", "E-FILE-001", "the name is not a valid file name in a store")
		return
	case in.Size > manifest.MaxPinSize:
		apiError(w, http.StatusBadRequest, "invalid_request", "E-FILE-002", "the file is over 1 GiB")
		return
	case u != nil && u.size != in.Size:
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-029", "an upload of the same sha256 has another size")
		return
	case u == nil:
		u = newUpload(in.SHA256, in.Size)
		p.uploadsOf()[name] = append(p.uploadsOf()[name], u)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": u.id, "part_size": PartSize, "parts": u.parts, "received": len(u.data), "state": u.state()})
}

// uploadByID returns the upload of the request's path among the uploads of the app name, or
// answers 404 with E-PUB-005 and returns nil. The caller holds p.mu.
func (p *Platform) uploadByID(w http.ResponseWriter, r *http.Request, name string) *fakeUpload {
	for _, u := range p.uploadsOf()[name] {
		if u.id == r.PathValue("id") {
			return u
		}
	}
	apiError(w, http.StatusNotFound, "not_found", "E-PUB-005", "the app has no such upload")
	return nil
}

// putPart takes a part as the platform does: in order, with the sha256 of its bytes in the
// header Aicoded-Part-SHA256, and the size of its place in the file; a repeat of the last part
// with the same sha256 is answered OK.
func (p *Platform) putPart(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name, ok := p.filesApp(w, r, nil)
	if !ok {
		return
	}
	u := p.uploadByID(w, r, name)
	if u == nil {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-029", "the part number is not a number")
		return
	}
	p.files.partRequests = append(p.files.partRequests, n)
	if p.files.onPart != nil {
		p.files.onPart(n)
	}
	switch {
	case p.files.dropTimes > 0 && p.files.dropPart == n:
		p.files.dropTimes--
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	case p.files.busy > 0:
		p.files.busy--
		w.Header().Set("Retry-After", "5")
		apiError(w, http.StatusServiceUnavailable, "busy", "", "try again in a few seconds")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, PartSize+1))
	sum := sha256.Sum256(body)
	want := int(min(PartSize, u.size-int64(n)*PartSize))
	switch {
	case err != nil:
		apiError(w, http.StatusBadRequest, "invalid_request", "", "the part cannot be read")
	case hex.EncodeToString(sum[:]) != r.Header.Get("Aicoded-Part-SHA256"):
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-029", "the part's bytes do not have the sha256 sent with them")
	case n == len(u.data)-1 && bytes.Equal(body, u.data[n]):
		w.WriteHeader(http.StatusNoContent)
	case n != len(u.data) || len(body) != want:
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-029", "the part is out of order or of the wrong size")
	default:
		u.data = append(u.data, body)
		w.WriteHeader(http.StatusNoContent)
	}
}

// finishUpload finishes an upload as the platform does: the whole file must have the declared
// sha256 and size, or its parts are deleted.
func (p *Platform) finishUpload(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name, ok := p.filesApp(w, r, nil)
	if !ok {
		return
	}
	u := p.uploadByID(w, r, name)
	if u == nil {
		return
	}
	data := bytes.Join(u.data, nil)
	sum := sha256.Sum256(data)
	if len(u.data) != u.parts || hex.EncodeToString(sum[:]) != u.sha256 {
		u.data = nil
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-029", "the file's sha256 or size is not the declared one")
		return
	}
	if u.finished.IsZero() {
		u.finished = time.Now()
	}
	writeJSON(w, http.StatusOK, map[string]any{"sha256": u.sha256, "size": u.size})
}

// listUploads lists the uploads of an app as the platform does, or only the one of the query's
// sha256.
func (p *Platform) listUploads(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name, ok := p.filesApp(w, r, nil)
	if !ok {
		return
	}
	out := []map[string]any{}
	for _, u := range p.uploadsOf()[name] {
		if sha := r.URL.Query().Get("sha256"); sha != "" && sha != u.sha256 {
			continue
		}
		var finished int64
		if !u.finished.IsZero() {
			finished = u.finished.UnixMilli()
		}
		out = append(out, map[string]any{"sha256": u.sha256, "size": u.size, "state": u.state(), "received": len(u.data), "parts": u.parts,
			"finished_ms": finished, "kept_by": append([]string{}, u.keptBy...)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"uploads": out})
}

// dropUpload deletes an upload that nothing keeps as the platform does, and refuses one that
// something keeps with E-PUB-032.
func (p *Platform) dropUpload(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		SHA256 string `json:"sha256"`
	}
	name, ok := p.filesApp(w, r, &in)
	if !ok {
		return
	}
	u := p.uploadBySHA(name, in.SHA256)
	switch {
	case u == nil:
		apiError(w, http.StatusNotFound, "not_found", "", "the app has no upload of that sha256")
	case len(u.keptBy) > 0:
		apiError(w, http.StatusConflict, "conflict", "E-PUB-032", "the upload is still in use: kept by "+strings.Join(u.keptBy, ", "))
	default:
		p.files.byApp[name] = slices.DeleteFunc(p.files.byApp[name], func(o *fakeUpload) bool { return o == u })
		w.WriteHeader(http.StatusNoContent)
	}
}
