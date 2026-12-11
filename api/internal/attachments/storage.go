package attachments

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/google/uuid"
)

// Store mengelola berkas lampiran di disk, di luar web root (ATT-03). Struktur:
//
//	<Root>/files/<2 hex pertama>/<storage_key>   berkas aktif
//	<Root>/quarantine/<storage_key>              berkas terinfeksi
//	<Root>/tmp/                                  unggahan sedang berjalan
//
// Nama berkas SELALU storage_key UUID yang dibuat server; nama dari klien tidak pernah menyentuh disk.
type Store struct{ Root string }

// StoreFromEnv memakai ATTACHMENTS_DIR (default storage/attachments, relatif terhadap direktori kerja;
// pada image = /app/storage/attachments di volume api_storage).
func StoreFromEnv() Store {
	root := os.Getenv("ATTACHMENTS_DIR")
	if root == "" {
		root = "storage/attachments"
	}
	return Store{Root: root}
}

var ErrBadKey = errors.New("attachments: storage key tidak valid")

// checkKey hanya menerima UUID kanonik huruf kecil, sehingga path traversal mustahil.
func checkKey(key string) error {
	id, err := uuid.Parse(key)
	if err != nil || id.String() != key {
		return ErrBadKey
	}
	return nil
}

func (s Store) filePath(key string) (string, error) {
	if err := checkKey(key); err != nil {
		return "", err
	}
	return filepath.Join(s.Root, "files", key[:2], key), nil
}

func (s Store) quarantinePath(key string) (string, error) {
	if err := checkKey(key); err != nil {
		return "", err
	}
	return filepath.Join(s.Root, "quarantine", key), nil
}

// TempDir menjamin direktori tmp ada dan mengembalikannya.
func (s Store) TempDir() (string, error) {
	d := filepath.Join(s.Root, "tmp")
	return d, os.MkdirAll(d, 0o750)
}

// NewTemp membuat berkas sementara (0600) di tmp/ yang satu volume dengan tujuan akhir, sehingga rename atomik.
func (s Store) NewTemp() (*os.File, error) {
	d, err := s.TempDir()
	if err != nil {
		return nil, err
	}
	return os.CreateTemp(d, "up-*")
}

// Commit memindahkan berkas sementara ke lokasi akhir bernama key.
func (s Store) Commit(tmp, key string) error {
	dst, err := s.filePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// Open membuka berkas aktif.
func (s Store) Open(key string) (*os.File, error) {
	p, err := s.filePath(key)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// Path mengembalikan path berkas aktif (untuk pembacaan oleh pemindai/inspeksi).
func (s Store) Path(key string) (string, error) { return s.filePath(key) }

// Replace mengganti isi berkas aktif secara atomik dengan berkas sementara (hasil sanitasi).
func (s Store) Replace(tmp, key string) error { return s.Commit(tmp, key) }

// Remove menghapus berkas aktif dan/atau karantina; tidak error bila sudah tidak ada.
func (s Store) Remove(key string) error {
	for _, f := range []func(string) (string, error){s.filePath, s.quarantinePath} {
		p, err := f(key)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Quarantine memindahkan berkas ke direktori karantina dengan izin 0000-ish (0400, bukan eksekusi).
func (s Store) Quarantine(key string) error {
	src, err := s.filePath(key)
	if err != nil {
		return err
	}
	dst, err := s.quarantinePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	return os.Chmod(dst, 0o400)
}

// Usage adalah pemakaian disk volume penyimpanan.
type Usage struct {
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
	Alert       string  `json:"alert"` // none | warning (>=80%) | critical (>=90%)
}

// DiskUsage membaca statfs volume tempat Root berada (membuat Root bila belum ada).
func (s Store) DiskUsage() (Usage, error) {
	if err := os.MkdirAll(s.Root, 0o750); err != nil {
		return Usage{}, err
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.Root, &st); err != nil {
		return Usage{}, err
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	u := Usage{TotalBytes: total, FreeBytes: free, UsedBytes: total - st.Bfree*uint64(st.Bsize), Alert: "none"}
	if total > 0 {
		u.UsedPercent = float64(total-free) * 100 / float64(total)
	}
	return u.withAlert(), nil
}

func (u Usage) withAlert() Usage {
	switch {
	case u.UsedPercent >= 90:
		u.Alert = "critical"
	case u.UsedPercent >= 80:
		u.Alert = "warning"
	default:
		u.Alert = "none"
	}
	return u
}

// AlertFor menghitung level alert dari persentase pemakaian (dipakai tes & dashboard).
func AlertFor(percent float64) string { return Usage{UsedPercent: percent}.withAlert().Alert }

// walkFiles memanggil fn untuk setiap berkas biasa di bawah dir (mengabaikan symlink).
func walkFiles(dir string, fn func(path string, info fs.FileInfo) error) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		return fn(p, info)
	})
}

func keyFromPath(p string) string {
	base := filepath.Base(p)
	if checkKey(base) == nil {
		return base
	}
	return ""
}
