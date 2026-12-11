// Package apierr menyeragamkan galat JSON: {"error":{"code":"...","fields":{...}}}.
// Kode bersifat stabil dan diterjemahkan oleh frontend (I-02); pesan teks tidak dikirim.
package apierr

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

type body struct {
	Error detail `json:"error"`
}

type detail struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields,omitempty"`
	// RetryAfter (detik) untuk rate limit / lockout.
	RetryAfter int `json:"retry_after,omitempty"`
}

func New(status int, code string) *web.Response {
	return web.JSON(body{detail{Code: code}}).WithStatus(status)
}

func Invalid(fields map[string]string) *web.Response {
	return web.JSON(body{detail{Code: "validation", Fields: fields}}).WithStatus(http.StatusUnprocessableEntity)
}

func Locked(code string, retryAfterSeconds int) *web.Response {
	return web.JSON(body{detail{Code: code, RetryAfter: retryAfterSeconds}}).
		WithStatus(http.StatusTooManyRequests).
		WithHeader("Retry-After", itoa(retryAfterSeconds))
}

func Unauthorized() *web.Response { return New(http.StatusUnauthorized, "auth.unauthenticated") }
func Forbidden() *web.Response    { return New(http.StatusForbidden, "auth.forbidden") }
func NotFound() *web.Response     { return New(http.StatusNotFound, "not_found") }

func itoa(n int) string {
	if n <= 0 {
		return "1"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// RenderFramework menyeragamkan galat dari lapisan framework (401/403/404/405 dan CSRF) pada
// jalur /api ke bentuk {"error":{"code":...}}. Kode yang sudah dipakai frontend tidak berubah.
// Galat lain (422 validasi, 429, 5xx) dibiarkan ke perenderan bawaan.
func RenderFramework(r *web.Request, err error) *web.Response {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return nil
	}
	if errors.Is(err, middleware.ErrCSRFTokenMismatch) {
		return New(http.StatusForbidden, "auth.csrf_mismatch").WithHeader("X-Csrf-Error", "token-mismatch")
	}
	switch web.StatusOf(err) {
	case http.StatusUnauthorized:
		return Unauthorized()
	case http.StatusForbidden:
		return Forbidden()
	case http.StatusNotFound:
		return NotFound()
	case http.StatusMethodNotAllowed:
		return New(http.StatusMethodNotAllowed, "method_not_allowed")
	}
	return nil
}
