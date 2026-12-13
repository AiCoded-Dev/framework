package platform_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/internal/errs"
)

func hexSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestUploadRoundTrip(t *testing.T) {
	p, c := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	data := bytes.Repeat([]byte("x"), platformtest.PartSize+10)
	sha := hexSHA(data)

	up, err := c.StartUpload(t.Context(), "demo", sha, int64(len(data)), "snapshots", "cells.bin")
	require.NoError(t, err)
	assert.Equal(t, platform.FileUpload{ID: up.ID, PartSize: platformtest.PartSize, Parts: 2, State: "receiving"}, up)
	for n, part := range [][]byte{data[:platformtest.PartSize], data[platformtest.PartSize:]} {
		require.NoError(t, c.PutPart(t.Context(), "demo", up.ID, n, hexSHA(part), bytes.NewReader(part), int64(len(part))))
	}
	got, err := c.FinishUpload(t.Context(), "demo", up.ID)
	require.NoError(t, err)
	assert.Equal(t, sha, got)
	assert.Equal(t, data, p.UploadedData("demo", sha))

	again, err := c.StartUpload(t.Context(), "demo", sha, int64(len(data)), "snapshots", "other.bin")
	require.NoError(t, err)
	assert.Equal(t, platform.FileUpload{ID: up.ID, PartSize: platformtest.PartSize, Parts: 2, Received: 2, State: "finished"}, again)

	list, err := c.Uploads(t.Context(), "demo", "")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.WithinDuration(t, time.Now(), list[0].Finished, time.Minute)
	assert.Equal(t, platform.UploadInfo{SHA256: sha, Size: int64(len(data)), State: "finished", Received: 2, Parts: 2, Finished: list[0].Finished,
		KeptBy: []string{}}, list[0])

	require.NoError(t, c.DropUpload(t.Context(), "demo", sha))
	list, err = c.Uploads(t.Context(), "demo", sha)
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestPutRetries503(t *testing.T) {
	platform.SetRetryCap(t, time.Millisecond)
	p, c := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	data := []byte("data")
	up, err := c.StartUpload(t.Context(), "demo", hexSHA(data), 4, "snapshots", "a.bin")
	require.NoError(t, err)

	p.BusyParts(20)
	require.NoError(t, c.PutPart(t.Context(), "demo", up.ID, 0, hexSHA(data), bytes.NewReader(data), 4))
	assert.Len(t, p.PartRequests(), 21)

	p.BusyParts(21)
	err = c.PutPart(t.Context(), "demo", up.ID, 0, hexSHA(data), bytes.NewReader(data), 4)
	require.EqualError(t, err, "the platform is busy: run the command again in a few minutes")
	assert.Len(t, p.PartRequests(), 21+21, "at most 20 retries")
}

func TestPutPartRefusesOtherBytes(t *testing.T) {
	p, c := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	up, err := c.StartUpload(t.Context(), "demo", hexSHA([]byte("data")), 4, "snapshots", "a.bin")
	require.NoError(t, err)

	err = c.PutPart(t.Context(), "demo", up.ID, 0, hexSHA([]byte("data")), bytes.NewReader([]byte("dat")), 4)
	require.Error(t, err)
	err = c.PutPart(t.Context(), "demo", up.ID, 0, hexSHA([]byte("data")), bytes.NewReader([]byte("date")), 4)
	require.Error(t, err)
	assert.Empty(t, p.PartRequests(), "nothing is sent that does not match")
}

func TestUploadRefusals(t *testing.T) {
	p, c := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	p.AddApp("payroll", "bo@acme.example")
	sha := hexSHA([]byte("data"))

	p.RefuseFileUpload(http.StatusConflict, "conflict", "E-PUB-033", `the store snapshots held other data under "a.bin" in publish pub_x`)
	_, err := c.StartUpload(t.Context(), "demo", sha, 4, "snapshots", "a.bin")
	assert.Equal(t, "E-PUB-033: the store snapshots held other data under \"a.bin\" in publish pub_x\n"+
		"  fix: pin the new data under a new name\n"+
		"  docs: https://aicoded.dev/docs/errors/E-PUB-033", err.Error())

	_, err = c.StartUpload(t.Context(), "payroll", sha, 4, "snapshots", "a.bin")
	assert.Equal(t, "E-PUB-005", errs.Code(err))
	_, err = c.Uploads(t.Context(), "payroll", "")
	assert.Equal(t, "E-PUB-005", errs.Code(err))
	_, err = c.FinishUpload(t.Context(), "demo", "aaaaaaaaaaaaaaaaaaaaaaaaaa")
	assert.Equal(t, "E-PUB-005", errs.Code(err))

	p.AddFileUpload("demo", []byte("data"), 1, "live", "publish pub_aaaaaaaaaaaaaaaaaaaaaaaaaa")
	err = c.DropUpload(t.Context(), "demo", sha)
	assert.Equal(t, "E-PUB-032", errs.Code(err))
	assert.Contains(t, err.Error(), "kept by live, publish pub_aaaaaaaaaaaaaaaaaaaaaaaaaa")
	err = c.DropUpload(t.Context(), "demo", hexSHA([]byte("other")))
	assert.EqualError(t, err, "the uploads of demo hold no upload "+hexSHA([]byte("other")))
}

func TestStartUploadChecksTheAnswer(t *testing.T) {
	sha := hexSHA([]byte("data"))
	good := map[string]any{"id": "aaaaaaaaaaaaaaaaaaaaaaaaaa", "part_size": 8 << 20, "parts": 1, "received": 0, "state": "receiving"}
	for name, edit := range map[string]func(map[string]any){
		"an id with a slash":   func(a map[string]any) { a["id"] = "aaaaaaaaaaaaa/aaaaaaaaaaaa" },
		"no part size":         func(a map[string]any) { a["part_size"] = 0 },
		"too large parts":      func(a map[string]any) { a["part_size"] = 1 << 30 },
		"another part count":   func(a map[string]any) { a["parts"] = 2 },
		"more parts received":  func(a map[string]any) { a["received"] = 2 },
		"an unknown state":     func(a map[string]any) { a["state"] = "deleting" },
		"finished, not all in": func(a map[string]any) { a["state"] = "finished" },
	} {
		answer := map[string]any{}
		for k, v := range good {
			answer[k] = v
		}
		edit(answer)
		_, err := answering(t, http.StatusCreated, answer).StartUpload(t.Context(), "demo", sha, 4, "snapshots", "a.bin")
		require.EqualError(t, err, "the platform's answer to the upload of snapshots a.bin is not valid", name)
	}
	_, err := answering(t, http.StatusCreated, good).StartUpload(t.Context(), "demo", sha, 4, "snapshots", "a.bin")
	assert.NoError(t, err)
}
