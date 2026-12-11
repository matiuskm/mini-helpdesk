// Package lazysession mencegah tamu anonim membuat baris di tabel sessions. Sesi baru hanya
// disimpan bila sudah milik pengguna login, sudah ada sebelumnya, atau handler memintanya
// lewat Persist (tahap pra-autentikasi: password benar, menunggu 2FA / enroll 2FA).
//
// Konsekuensi CSRF: tamu tidak punya token tersimpan, sehingga POST anonim (login) dilindungi
// oleh pemeriksaan Sec-Fetch-Site same-origin dari browser; setelah login, token sesi berlaku.
package lazysession

import (
	"context"
	"sync"
	"time"

	"go.laravel.com/session"
	"go.laravel.com/web"
)

var pending sync.Map // id sesi -> waktu ditandai

// Persist menandai sesi request ini harus disimpan walau masih tamu (dipanggil setelah
// sesi punya data pra-autentikasi). Tanda dibuang saat sesi ditulis.
func Persist(r *web.Request) {
	now := time.Now()
	pending.Range(func(k, v any) bool { // buang tanda yatim (request gagal sebelum menyimpan)
		if now.Sub(v.(time.Time)) > 5*time.Minute {
			pending.Delete(k)
		}
		return true
	})
	pending.Store(r.Session().ID(), now)
}

// Wrap membungkus store agar tidak menulis sesi tamu.
func Wrap(s session.Store) session.Store { return &store{inner: s} }

type store struct{ inner session.Store }

func (s *store) Read(ctx context.Context, id string) ([]byte, error) { return s.inner.Read(ctx, id) }
func (s *store) Destroy(ctx context.Context, id string) error        { return s.inner.Destroy(ctx, id) }

func (s *store) Write(ctx context.Context, id string, payload []byte, w session.Write) error {
	// Hanya Write dari request HTTP yang disaring (penulisan di luar request, mis. seeding tes, lolos).
	if web.RequestID(ctx) != "" && !w.Existing && w.UserID == "" {
		if _, ok := pending.LoadAndDelete(id); !ok {
			return nil
		}
	}
	return s.inner.Write(ctx, id, payload, w)
}

func (s *store) CollectGarbage(ctx context.Context) error {
	if g, ok := s.inner.(session.GarbageCollector); ok {
		return g.CollectGarbage(ctx)
	}
	return nil
}

func (s *store) DestroyOthers(ctx context.Context, userID, except string) error {
	if u, ok := s.inner.(session.UserSessions); ok {
		return u.DestroyOthers(ctx, userID, except)
	}
	return nil
}
