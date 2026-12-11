package apierr

import "go.laravel.com/web"

// WithFields mengembalikan galat dengan kode stabil dan parameter (mis. batas ukuran, sisa kuota)
// yang diterjemahkan frontend (I-02).
func WithFields(status int, code string, fields map[string]string) *web.Response {
	return web.JSON(body{detail{Code: code, Fields: fields}}).WithStatus(status)
}
