// Package inputguard menolak input berisi byte NUL di tepi API (middleware global). Postgres tidak bisa
// menyimpan NUL dalam text ("invalid byte sequence 0x00" -> 500), jadi semua jalur teks (body JSON/form,
// query string, path) diperiksa SEKALI di sini, bukan per-handler. Body multipart tidak dipindai (di-stream
// ke disk, FR-34); nama file/field-nya divalidasi oleh handler lampiran.
package inputguard

import (
	"bytes"
	"io"
	"mime"
	"net/url"
	"strings"

	"go.laravel.com/web"

	"app/internal/apierr"
)

const (
	// MaxScanBody: batas body JSON/form yang dibaca ke memori untuk dipindai (jauh di atas batas fitur: impor CSV 1 MiB).
	MaxScanBody = 8 << 20
	Code        = "validation.invalid_characters"
)

type Guard struct{}

func (Guard) Handle(r *web.Request, next web.Next) *web.Response {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return next(r)
	}
	if strings.ContainsRune(r.URL.Path, 0) || hasNULQuery(r.URL.RawQuery) {
		return apierr.New(422, Code)
	}
	for _, vs := range r.Header {
		for _, v := range vs {
			if strings.ContainsRune(v, 0) {
				return apierr.New(422, Code)
			}
		}
	}
	if r.Body == nil {
		return next(r)
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mt {
	case "multipart/form-data":
		return next(r)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, MaxScanBody+1))
	_ = r.Body.Close()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if len(b) > MaxScanBody {
		return apierr.New(413, "validation.too_large")
	}
	bad := false
	if mt == "application/x-www-form-urlencoded" {
		bad = hasNULQuery(string(b))
	} else {
		bad = jsonHasNUL(b)
	}
	if bad {
		return apierr.New(422, Code)
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	r.ContentLength = int64(len(b))
	return next(r)
}

// hasNULQuery: NUL mentah atau %00 pada kunci/nilai (setelah decode).
func hasNULQuery(raw string) bool {
	if strings.ContainsRune(raw, 0) {
		return true
	}
	for _, part := range strings.Split(raw, "&") {
		for _, kv := range strings.SplitN(part, "=", 2) {
			if d, err := url.QueryUnescape(kv); err == nil && strings.ContainsRune(d, 0) {
				return true
			} else if err != nil && strings.Contains(strings.ToLower(kv), "%00") {
				return true
			}
		}
	}
	return false
}

// jsonHasNUL: byte 0x00 mentah atau escape \u0000 (huruf besar/kecil) yang bukan bagian dari "\\u0000" (backslash literal).
func jsonHasNUL(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return true
	}
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		if i+5 < len(b) && b[i+1] == 'u' && b[i+2] == '0' && b[i+3] == '0' && b[i+4] == '0' && b[i+5] == '0' {
			return true
		}
		i++ // lewati karakter yang di-escape (termasuk backslash kedua)
	}
	return false
}
