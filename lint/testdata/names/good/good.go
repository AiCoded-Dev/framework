// Package good calls outside services the way app code may.
package good

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"aicoded.dev/framework/outbound"
)

// deps holds the client the app shares.
type deps struct{ client *http.Client }

// Fetch reads a page of an outside service through the runner.
func Fetch(ctx context.Context, u string) (string, error) {
	c := outbound.Client()
	var held *http.Client
	held = c
	d := deps{client: held}
	_ = fmt.Sprint(d)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return "", err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return read(resp)
}

// Post sends a form to an outside service through the runner.
func Post(ctx context.Context, c *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, u, strings.NewReader("a=1"))
	if err != nil {
		return nil, err
	}
	defer c.CloseIdleConnections()
	return c.Do(req.WithContext(ctx))
}

func read(resp *http.Response) (string, error) {
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// Pack compresses data.
func Pack(data []byte) ([]byte, error) {
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	err = w.Close()
	return b.Bytes(), err
}

// Unpack reads compressed data, at most limit bytes of it.
func Unpack(r io.Reader, limit int64) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	zr.Multistream(false)
	var h gzip.Header = zr.Header
	_ = h.Name
	unpacked := &io.LimitedReader{R: zr, N: limit + 1}
	data, err := io.ReadAll(unpacked)
	if unpacked.N == 0 {
		return nil, errors.New("too large")
	}
	return data, err
}
