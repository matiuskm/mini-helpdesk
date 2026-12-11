package attachments

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Result adalah hasil pemindaian satu berkas.
type Result struct {
	Infected  bool
	Signature string // nama signature bila terinfeksi (mis. Eicar-Signature)
}

// Scanner memindai isi sebuah stream. Implementasi produksi: ClamdScanner (INSTREAM via TCP).
type Scanner interface {
	Scan(ctx context.Context, r io.Reader) (Result, error)
}

// Galat pemindai. ErrScannerUnavailable bersifat sementara: pemanggil WAJIB fail-closed
// (berkas tetap `scanning`, job dicoba ulang). ErrScanRejected permanen (mis. melewati StreamMaxLength).
var (
	ErrScannerUnavailable = errors.New("attachments: pemindai tidak tersedia")
	ErrScanRejected       = errors.New("attachments: pemindai menolak berkas")
)

// ClamdScanner adalah klien clamd minimal (protokol INSTREAM, command "zINSTREAM\0") tanpa
// pustaka pihak ketiga. Setiap pemindaian membuka koneksi TCP baru.
type ClamdScanner struct {
	Addr        string        // host:port
	DialTimeout time.Duration // default 5 dtk
	IOTimeout   time.Duration // batas per operasi tulis/baca, default 30 dtk
	ChunkSize   int           // default 64 KiB; clamd membatasi per chunk oleh StreamMaxLength total
}

// ScannerFromEnv membaca CLAMAV_HOST, CLAMAV_PORT (default 3310), CLAMAV_TIMEOUT (detik, default 30),
// CLAMAV_CHUNK_KB (default 64). Tanpa CLAMAV_HOST pemindai dianggap TIDAK tersedia (fail closed).
func ScannerFromEnv() Scanner {
	host := strings.TrimSpace(os.Getenv("CLAMAV_HOST"))
	if host == "" {
		return unavailableScanner{}
	}
	port := strings.TrimSpace(os.Getenv("CLAMAV_PORT"))
	if port == "" {
		port = "3310"
	}
	s := &ClamdScanner{Addr: net.JoinHostPort(host, port), DialTimeout: 5 * time.Second, IOTimeout: 30 * time.Second, ChunkSize: 64 << 10}
	if n, err := strconv.Atoi(os.Getenv("CLAMAV_TIMEOUT")); err == nil && n > 0 {
		s.IOTimeout = time.Duration(n) * time.Second
	}
	if n, err := strconv.Atoi(os.Getenv("CLAMAV_CHUNK_KB")); err == nil && n > 0 && n <= 1024 {
		s.ChunkSize = n << 10
	}
	return s
}

type unavailableScanner struct{}

func (unavailableScanner) Scan(context.Context, io.Reader) (Result, error) {
	return Result{}, fmt.Errorf("%w: CLAMAV_HOST belum dikonfigurasi", ErrScannerUnavailable)
}

func (s *ClamdScanner) Scan(ctx context.Context, r io.Reader) (Result, error) {
	d := net.Dialer{Timeout: orDur(s.DialTimeout, 5*time.Second)}
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrScannerUnavailable, err)
	}
	defer conn.Close()
	// Batalkan I/O bila ctx selesai.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	io_ := orDur(s.IOTimeout, 30*time.Second)
	write := func(b []byte) error {
		_ = conn.SetWriteDeadline(time.Now().Add(io_))
		_, err := conn.Write(b)
		return err
	}
	if err := write([]byte("zINSTREAM\x00")); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrScannerUnavailable, err)
	}
	chunk := s.ChunkSize
	if chunk <= 0 {
		chunk = 64 << 10
	}
	buf := make([]byte, 4+chunk)
	for {
		n, rerr := r.Read(buf[4:])
		if n > 0 {
			binary.BigEndian.PutUint32(buf[:4], uint32(n))
			if err := write(buf[:4+n]); err != nil {
				// clamd dapat menutup lebih awal sambil mengirim alasan (mis. size limit exceeded).
				if res, rerr2 := readReply(conn, io_); rerr2 != nil && !errors.Is(rerr2, ErrScannerUnavailable) {
					return res, rerr2
				}
				return Result{}, fmt.Errorf("%w: %v", ErrScannerUnavailable, err)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return Result{}, rerr // galat baca berkas lokal, bukan galat pemindai
		}
	}
	if err := write([]byte{0, 0, 0, 0}); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrScannerUnavailable, err)
	}
	return readReply(conn, io_)
}

func orDur(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}

// readReply membaca balasan clamd yang diakhiri NUL: "stream: OK", "stream: <sig> FOUND", "... ERROR".
func readReply(conn net.Conn, timeout time.Duration) (Result, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	b, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil && len(b) == 0 {
		return Result{}, fmt.Errorf("%w: %v", ErrScannerUnavailable, err)
	}
	return ParseClamdReply(string(bytes.TrimRight(b, "\x00\n")))
}

// ParseClamdReply menerjemahkan balasan satu baris clamd.
func ParseClamdReply(line string) (Result, error) {
	line = strings.TrimSpace(strings.TrimRight(line, "\x00"))
	switch {
	case strings.HasSuffix(line, " OK"):
		return Result{}, nil
	case strings.HasSuffix(line, " FOUND"):
		sig := strings.TrimSuffix(line, " FOUND")
		if i := strings.Index(sig, ": "); i >= 0 {
			sig = sig[i+2:]
		}
		return Result{Infected: true, Signature: sig}, nil
	case strings.Contains(line, "size limit exceeded"):
		return Result{}, fmt.Errorf("%w: %s", ErrScanRejected, line)
	case line == "":
		return Result{}, fmt.Errorf("%w: balasan kosong", ErrScannerUnavailable)
	}
	// ERROR / balasan tak dikenal: perlakukan sebagai tidak tersedia (dicoba ulang, fail closed).
	return Result{}, fmt.Errorf("%w: %s", ErrScannerUnavailable, line)
}

// --- Scanner global & fake untuk tes ---

var (
	scannerMu sync.RWMutex
	scannerV  Scanner
)

// SetScanner mengganti pemindai (dipakai tes). Argumen nil mengembalikan ke ScannerFromEnv.
func SetScanner(s Scanner) {
	scannerMu.Lock()
	scannerV = s
	scannerMu.Unlock()
}

// CurrentScanner mengembalikan pemindai aktif.
func CurrentScanner() Scanner {
	scannerMu.RLock()
	s := scannerV
	scannerMu.RUnlock()
	if s != nil {
		return s
	}
	return ScannerFromEnv()
}

// EICAR adalah string uji antivirus standar (aman; bukan malware).
const EICAR = `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`

// FakeScanner adalah pemindai tiruan untuk tes. Mode: "clean" (default; tetap mendeteksi EICAR),
// "infected" (semua dianggap terinfeksi), "down" (ErrScannerUnavailable).
type FakeScanner struct {
	mu    sync.Mutex
	mode  string
	Calls int
}

func NewFakeScanner(mode string) *FakeScanner { return &FakeScanner{mode: mode} }

func (f *FakeScanner) SetMode(mode string) { f.mu.Lock(); f.mode = mode; f.mu.Unlock() }

func (f *FakeScanner) Scan(_ context.Context, r io.Reader) (Result, error) {
	f.mu.Lock()
	mode := f.mode
	f.Calls++
	f.mu.Unlock()
	if mode == "down" {
		return Result{}, fmt.Errorf("%w: fake down", ErrScannerUnavailable)
	}
	b, err := io.ReadAll(io.LimitReader(r, 32<<20))
	if err != nil {
		return Result{}, err
	}
	if mode == "infected" || bytes.Contains(b, []byte(EICAR)) {
		return Result{Infected: true, Signature: "Eicar-Test-Signature"}, nil
	}
	return Result{}, nil
}
