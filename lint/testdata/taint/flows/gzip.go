// Package flows: compressed data read and written with the compress packages.
package flows

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/lzw"
	"compress/zlib"
	"io"
	"log/slog"
	"strings"

	"aicoded.dev/framework/web"
)

// Gzip carries the URL parameter login through a gzip reader: what it reads, its header, a slice
// its Read fills, and a reader that Reset gives it.
func Gzip(r *web.Request) {
	login := r.URLParam("login")
	zr, err := gzip.NewReader(strings.NewReader(login))
	if err != nil {
		return
	}
	slog.Info("gzip header", "v", zr.Name) // leak: a URL parameter reaches slog.Info
	all, _ := io.ReadAll(zr)
	slog.Info("gzip read all", "v", all) // leak: a URL parameter reaches slog.Info
	buf := make([]byte, 64)
	_, _ = zr.Read(buf)
	slog.Info("gzip read", "v", buf) // leak: a URL parameter reaches slog.Info
	var reset gzip.Reader
	_ = reset.Reset(strings.NewReader(login))
	again, _ := io.ReadAll(&reset)
	slog.Info("gzip reset", "v", again) // leak: a URL parameter reaches slog.Info
}

// GzipWrite carries the URL parameter login through a gzip writer into the buffer it keeps, and
// into a buffer that Reset gives it.
func GzipWrite(r *web.Request) {
	login := r.URLParam("login")
	var packed bytes.Buffer
	zw := gzip.NewWriter(&packed)
	_, _ = zw.Write([]byte(login))
	_ = zw.Close()
	slog.Info("gzip write", "v", packed.Bytes()) // leak: a URL parameter reaches slog.Info
	var again bytes.Buffer
	zw.Reset(&again)
	_, _ = zw.Write([]byte(login))
	slog.Info("gzip writer reset", "v", again.Bytes()) // leak: a URL parameter reaches slog.Info
}

// Compress carries the URL parameter login through the writers and readers of compress/flate,
// compress/zlib and compress/lzw, and through what their Reset keeps.
func Compress(r *web.Request) {
	login := r.URLParam("login")
	var dict bytes.Buffer
	fw, _ := flate.NewWriterDict(&dict, flate.BestSpeed, nil)
	_, _ = fw.Write([]byte(login))
	_ = fw.Close()
	slog.Info("flate writer", "v", dict.Bytes()) // leak: a URL parameter reaches slog.Info
	var zl bytes.Buffer
	zw, _ := zlib.NewWriterLevelDict(&zl, zlib.BestSpeed, nil)
	_, _ = zw.Write([]byte(login))
	slog.Info("zlib writer", "v", zl.Bytes()) // leak: a URL parameter reaches slog.Info
	var lz bytes.Buffer
	lw := lzw.NewWriter(io.Discard, lzw.LSB, 8).(*lzw.Writer)
	lw.Reset(&lz, lzw.LSB, 8)
	_, _ = lw.Write([]byte(login))
	slog.Info("lzw writer reset", "v", lz.Bytes()) // leak: a URL parameter reaches slog.Info
	fr := flate.NewReader(strings.NewReader(""))
	_ = fr.(flate.Resetter).Reset(strings.NewReader(login), nil)
	unflated, _ := io.ReadAll(fr)
	slog.Info("flate resetter", "v", unflated) // leak: a URL parameter reaches slog.Info
}
