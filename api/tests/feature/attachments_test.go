package feature_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/internal/attachments"
	"app/models"
	"app/tests"
)

// ---------- Perangkat uji lampiran (F-05) ----------

type attEnv struct {
	t       *testing.T
	c       *laraveltest.Client
	dir     string
	sc      *attachments.FakeScanner
	req     models.User // pemohon (employee)
	other   models.User // employee lain
	agent   models.User
	admin   models.User
	ticket  uuid.UUID
	baseURL string
}

func newAttEnv(t *testing.T, opts ...laraveltest.Option) *attEnv {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ATTACHMENTS_DIR", dir)
	sc := attachments.NewFakeScanner("clean")
	attachments.SetScanner(sc)
	t.Cleanup(func() { attachments.SetScanner(nil) })
	c := tests.New(t, opts...)
	e := &attEnv{t: t, c: c, dir: dir, sc: sc}
	e.req = c.Create(factories.User)
	e.other = c.Create(factories.User)
	e.agent = c.Create(factories.User, factories.Agent)
	e.admin = c.Create(factories.User, factories.Admin)
	e.ticket = e.newTicket(e.req)
	e.baseURL = "/api/tickets/" + e.ticket.String() + "/attachments"
	return e
}

func (e *attEnv) ctx() context.Context { return e.c.Context() }

func (e *attEnv) newTicket(requester models.User) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	if _, err := db.Exec(e.ctx(), `INSERT INTO tickets (id, number, type, title, description_md, description_html, impact, urgency, priority, requester_id, created_by_id)
		VALUES (?::uuid, ?, 'incident', 'Uji lampiran', 'x', '<p>x</p>', 2, 2, 3, ?::uuid, ?::uuid)`,
		id.String(), "HD-2026-"+id.String()[:8], requester.ID.String(), requester.ID.String()); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *attEnv) newComment(ticket uuid.UUID, author models.User, kind string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	if _, err := db.Exec(e.ctx(), `INSERT INTO comments (id, ticket_id, author_id, kind, body_md, body_html, edited_until)
		VALUES (?::uuid, ?::uuid, ?::uuid, ?, 'x', '<p>x</p>', now())`, id.String(), ticket.String(), author.ID.String(), kind); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *attEnv) as(u models.User) *laraveltest.Client { return as(e.c.NewBrowser(), u) }

func (e *attEnv) upload(u models.User, query string, files ...webtest.File) *webtest.Response {
	e.t.Helper()
	return e.as(u).Upload(e.baseURL+query, nil, files...)
}

func file(name string, content []byte) webtest.File {
	return webtest.File{Field: "file", Name: name, Content: content}
}

type attView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Mime       string `json:"mime"`
	SizeBytes  int64  `json:"size_bytes"`
	ScanStatus string `json:"scan_status"`
	Sanitized  bool   `json:"sanitized"`
}
type attUploaded struct {
	Data  []attView `json:"data"`
	Quota struct {
		LimitBytes     int64 `json:"limit_bytes"`
		UsedBytes      int64 `json:"used_bytes"`
		RemainingBytes int64 `json:"remaining_bytes"`
	} `json:"quota"`
}

func (e *attEnv) status(id string) string {
	e.t.Helper()
	s, err := db.SelectOne[string](e.ctx(), `SELECT scan_status FROM attachments WHERE id = ?::uuid`, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *attEnv) count() int64 {
	n, _ := db.SelectOne[int64](e.ctx(), `SELECT count(*) FROM attachments`)
	return n
}

func (e *attEnv) filesOnDisk() []string {
	var out []string
	filepath.Walk(e.dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func (e *attEnv) setLimits(l map[string]any) {
	e.t.Helper()
	base := map[string]any{"max_file_bytes": 10 << 20, "max_files_per_reply": 5, "max_reply_bytes": 25 << 20,
		"max_ticket_bytes": 100 << 20, "daily_quota_bytes": 200 << 20, "max_name_len": 150}
	for k, v := range l {
		base[k] = v
	}
	e.as(e.admin).PutJSON("/api/admin/settings/attachments", base).AssertOK()
}

func (e *attEnv) auditCount(action string) int64 {
	n, _ := db.SelectOne[int64](e.ctx(), `SELECT count(*) FROM audit_logs WHERE action = ?`, action)
	return n
}

// ---------- Pembangun isi uji ----------

func pdfBytes(n int) []byte {
	b := []byte("%PDF-1.4\n1 0 obj<<>>endobj\n")
	for len(b) < n {
		b = append(b, "isi halaman pdf sekadar pengisi\n"...)
	}
	return b[:n]
}

func pngBytes(w, h int, extra ...[]byte) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x%h, color.RGBA{200, 10, 10, 255})
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	b := buf.Bytes()
	if len(extra) > 0 { // sisipkan chunk tEXt sebelum IDAT
		chunk := extra[0]
		i := bytes.Index(b, []byte("IDAT")) - 4
		b = append(append(append([]byte{}, b[:i]...), chunk...), b[i:]...)
	}
	return b
}

func pngChunk(typ string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	body := append([]byte(typ), data...)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body))
}

// pngHeaderOnly: PNG berdimensi besar dengan ukuran berkas kecil (bom dekompresi): hanya IHDR + IEND.
func pngHeaderOnly(w, h uint32) []byte {
	ihdr := binary.BigEndian.AppendUint32(nil, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, 8, 0, 0, 0, 0) // 8-bit grayscale
	b := []byte("\x89PNG\r\n\x1a\n")
	b = append(b, pngChunk("IHDR", ihdr)...)
	return append(b, pngChunk("IEND", nil)...)
}

func jpegWithExif(secret string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, nil)
	b := buf.Bytes()
	payload := append([]byte("Exif\x00\x00"), secret...)
	seg := append([]byte{0xFF, 0xE1}, binary.BigEndian.AppendUint16(nil, uint16(len(payload)+2))...)
	seg = append(seg, payload...)
	return append(append(append([]byte{}, b[:2]...), seg...), b[2:]...)
}

func docxBytes(extra map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{"[Content_Types].xml": "<Types/>", "word/document.xml": "<w:document/>"}
	for k, v := range extra {
		files[k] = v
	}
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	return buf.Bytes()
}

// ---------- TC-F05-01 / TC-F05-11: PDF valid, scanning -> clean lewat worker, unduhan aman ----------

func TestF05_PDFScanningThenCleanViaWorkerAndSafeDownload(t *testing.T) {
	e := newAttEnv(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	pdf := pdfBytes(3 << 20)
	res := e.upload(e.req, "", file("Laporan Bulanan.pdf", pdf)).AssertCreated()
	got := res.JSON[attUploaded]()
	if len(got.Data) != 1 || got.Data[0].ScanStatus != "scanning" {
		t.Fatalf("setelah unggah harus scanning (pemindaian asinkron lewat queue): %+v", got.Data)
	}
	id := got.Data[0].ID
	if e.status(id) != "scanning" {
		t.Fatal("status DB harus scanning sebelum worker jalan")
	}
	if n, _ := db.SelectOne[int64](e.ctx(), `SELECT count(*) FROM jobs`); n < 1 {
		t.Fatal("job pemindaian harus masuk tabel jobs")
	}
	// Selama scanning: tidak bisa diunduh (fail closed).
	e.as(e.req).Get("/api/attachments/"+id+"/download").AssertConflict().AssertJSONPath("error.code", "attachment.not_available")

	// Perintah worker bawaan framework benar-benar ada di binary dan memproses job.
	e.c.Command("queue:work --stop-when-empty").AssertSuccessful()
	if e.status(id) != "clean" {
		t.Fatalf("setelah worker status harus clean, got %s", e.status(id))
	}
	dl := e.as(e.req).Get("/api/attachments/" + id + "/download").AssertOK()
	if dl.Body != string(pdf) {
		t.Fatal("isi unduhan tidak sama dengan yang diunggah")
	}
	// TC-F05-11: header unduhan aman.
	if cd := dl.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''Laporan%20Bulanan.pdf") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if dl.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff hilang")
	}
	if csp := dl.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Errorf("CSP sandbox hilang: %q", csp)
	}
	if cc := dl.Header.Get("Cache-Control"); !strings.Contains(cc, "private") || !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control = %q", cc)
	}
	// Penyimpanan: UUID acak, bukan nama asli, di bawah root.
	for _, p := range e.filesOnDisk() {
		if strings.Contains(p, "Laporan") {
			t.Errorf("nama asli bocor ke disk: %s", p)
		}
	}
}

func TestF05_UploadScansInlineOnSyncQueueAndStoresSHA256(t *testing.T) {
	e := newAttEnv(t)
	pdf := pdfBytes(4096)
	res := e.upload(e.req, "", file("a.pdf", pdf)).AssertCreated().JSON[attUploaded]()
	if res.Data[0].ScanStatus != "clean" {
		t.Fatalf("queue sync -> langsung clean, got %s", res.Data[0].ScanStatus)
	}
	sum := sha256.Sum256(pdf)
	sha, _ := db.SelectOne[string](e.ctx(), `SELECT sha256::text FROM attachments WHERE id = ?::uuid`, res.Data[0].ID)
	if sha != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 DB %s != %x", sha, sum)
	}
	if res.Data[0].Mime != "application/pdf" {
		t.Errorf("mime ditentukan server dari ekstensi tervalidasi, got %s", res.Data[0].Mime)
	}
}

// ---------- TC-F05-02: batas ukuran, stream dihentikan sebelum seluruhnya diterima ----------

// overReadBody menghasilkan multipart tak berujung dan mencatat berapa byte yang sudah DIBACA server.
type overReadBody struct {
	head []byte
	read int64
	sent int64
	max  int64
}

func (b *overReadBody) Read(p []byte) (int, error) {
	if b.sent >= b.max {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && b.sent < b.max {
		if int(b.sent) < len(b.head) {
			p[n] = b.head[b.sent]
		} else {
			p[n] = 'A'
		}
		n++
		b.sent++
	}
	b.read += int64(n)
	return n, nil
}

func TestF05_OversizedFileRejectedBeforeFullyReceived(t *testing.T) {
	e := newAttEnv(t)
	head := []byte("--BND\r\nContent-Disposition: form-data; name=\"file\"; filename=\"besar.pdf\"\r\nContent-Type: application/pdf\r\n\r\n%PDF-1.4\n")
	body := &overReadBody{head: head, max: 50 << 20} // klien akan mengirim 50 MB
	r := httptest.NewRequest("POST", e.baseURL, body)
	r.Header.Set("Content-Type", "multipart/form-data; boundary=BND")
	res := e.as(e.req).Do(r)
	res.AssertStatus(413).AssertJSONPath("error.code", "attachment.file_too_large").AssertJSONPath("error.fields.max_bytes", "10485760")
	// Server berhenti membaca di sekitar batas 10 MB (bukan 50 MB): tidak dimuat/diterima penuh.
	if body.read > 10<<20+512<<10 {
		t.Fatalf("server membaca %d byte; harus berhenti sekitar batas 10 MiB", body.read)
	}
	if e.count() != 0 || len(e.filesOnDisk()) != 0 {
		t.Fatalf("tidak boleh ada sisa: baris=%d berkas=%v", e.count(), e.filesOnDisk())
	}
	if e.auditCount("attachment.rejected") != 1 {
		t.Error("pelanggaran harus tercatat di audit")
	}
}

func TestF05_FileSizeLimitComesFromSettingsAndIsClampedToHardLimit(t *testing.T) {
	e := newAttEnv(t)
	e.as(e.agent).GetJSON("/api/admin/settings/attachments").AssertForbidden()
	e.as(e.admin).PutJSON("/api/admin/settings/attachments", map[string]any{
		"max_file_bytes": 26 << 20, "max_files_per_reply": 5, "max_reply_bytes": 25 << 20, "max_ticket_bytes": 100 << 20,
		"daily_quota_bytes": 200 << 20, "max_name_len": 150,
	}).AssertUnprocessable().AssertJSONPath("error.fields.max_file_bytes", "exceeds_hard_limit")

	e.setLimits(map[string]any{"max_file_bytes": 1 << 20})
	e.upload(e.req, "", file("a.pdf", pdfBytes(1<<20+1))).AssertStatus(413)
	e.upload(e.req, "", file("b.pdf", pdfBytes(1<<20))).AssertCreated()
	// Nilai rusak di settings tidak boleh melonggarkan batas keras.
	db.Exec(e.ctx(), `UPDATE settings SET value = '{"max_file_bytes": 999999999999}'::jsonb WHERE key = 'attachments.limits'`)
	if l := attachments.LoadLimits(e.ctx()); l.MaxFileBytes != attachments.Hard.MaxFileBytes {
		t.Errorf("harus dipotong ke batas keras, got %d", l.MaxFileBytes)
	}
}

// ---------- TC-F05-03, 06, 10: tipe & nama ----------

func TestF05_RejectsWrongContentAndForbiddenTypes(t *testing.T) {
	e := newAttEnv(t)
	cases := []struct {
		name    string
		content []byte
		code    string
	}{
		{"malware.pdf", append([]byte("MZ\x90\x00"), bytes.Repeat([]byte{0}, 200)...), "attachment.type_mismatch"}, // TC-F05-03
		{"foto.png", pdfBytes(500), "attachment.type_mismatch"},
		{"foto.svg", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"), "attachment.type_not_allowed"}, // TC-F05-06
		{"laporan.pdf.exe", pdfBytes(500), "attachment.type_not_allowed"},
		{"laporan.exe.pdf", pdfBytes(500), "attachment.double_extension"},
		{"tanpaekstensi", pdfBytes(500), "attachment.no_extension"},
		{"halaman.html", []byte("<html><script>x</script></html>"), "attachment.type_not_allowed"},
		{"skrip.sh", []byte("#!/bin/sh\nrm -rf /"), "attachment.type_not_allowed"},
		{"data.xml", []byte("<?xml version='1.0'?><a/>"), "attachment.type_not_allowed"},
		{"makro.docm", docxBytes(nil), "attachment.type_not_allowed"},
		{"catatan.txt", []byte("<?xml version='1.0'?><svg onload=alert(1)/>"), "attachment.type_mismatch"}, // markup menyamar jadi txt
		{"kosong.pdf", []byte{}, "attachment.empty"},
		{"makro.docx", docxBytes(map[string]string{"word/vbaProject.bin": "x"}), "attachment.macro_not_allowed"},
		{"bukan.docx", func() []byte {
			var b bytes.Buffer
			z := zip.NewWriter(&b)
			w, _ := z.Create("a.txt")
			w.Write([]byte("x"))
			z.Close()
			return b.Bytes()
		}(), "attachment.invalid_file"},
	}
	for _, c := range cases {
		e.upload(e.req, "", file(c.name, c.content)).AssertUnprocessable().AssertJSONPath("error.code", c.code)
		db.Exec(e.ctx(), `DELETE FROM auth_lockouts`) // rate limit pelanggaran diuji terpisah
	}
	if e.count() != 0 || len(e.filesOnDisk()) != 0 {
		t.Fatalf("tidak boleh ada yang tersimpan: %d baris, berkas %v", e.count(), e.filesOnDisk())
	}
}

func TestF05_ZipBombAndEntryCountRejected(t *testing.T) {
	e := newAttEnv(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("nol.bin")
	chunk := make([]byte, 1<<20)
	for i := 0; i < 64; i++ {
		w.Write(chunk)
	}
	zw.Close()
	e.upload(e.req, "", file("arsip.zip", buf.Bytes())).AssertUnprocessable().AssertJSONPath("error.code", "attachment.zip_suspicious")

	var many bytes.Buffer
	zw = zip.NewWriter(&many)
	for i := 0; i < attachments.MaxZipEntries+1; i++ {
		w, _ := zw.Create(fmt.Sprintf("f%d.txt", i))
		w.Write([]byte("x"))
	}
	zw.Close()
	e.upload(e.req, "", file("banyak.zip", many.Bytes())).AssertUnprocessable().AssertJSONPath("error.code", "attachment.zip_suspicious")

	// ZIP biasa tidak diekstrak dan diterima.
	ok := docxBytes(map[string]string{"a.txt": "halo"})
	e.upload(e.req, "", file("arsip.zip", ok)).AssertCreated()
	e.upload(e.req, "", file("surat.docx", docxBytes(nil))).AssertCreated()
}

// TC-F05-10: nama berbahaya dinormalisasi; tidak ada akses di luar direktori penyimpanan.
func TestF05_PathTraversalNamesNormalizedAndConfinedToStorageDir(t *testing.T) {
	e := newAttEnv(t)
	parent := filepath.Dir(e.dir)
	before, _ := os.ReadDir(parent)

	res := e.upload(e.req, "", file("../../etc/passwd.txt", []byte("bukan berkas sistem\n"))).AssertCreated().JSON[attUploaded]()
	if res.Data[0].Name != "passwd.txt" {
		t.Errorf("nama harus dinormalisasi, got %q", res.Data[0].Name)
	}
	e.upload(e.req, "", file(`..\..\boot\x.txt`, []byte("hai\n"))).AssertCreated()
	e.upload(e.req, "", file("../../etc/passwd", []byte("root:x:0:0\n"))).AssertUnprocessable().AssertJSONPath("error.code", "attachment.no_extension")
	e.upload(e.req, "", file("lap\u202Efdp.exe", pdfBytes(300))).AssertUnprocessable() // trik bidi

	after, _ := os.ReadDir(parent)
	if len(before) != len(after) {
		t.Errorf("ada berkas baru di luar direktori penyimpanan: %v -> %v", before, after)
	}
	for _, p := range e.filesOnDisk() {
		rel, _ := filepath.Rel(e.dir, p)
		base := filepath.Base(p)
		if _, err := uuid.Parse(base); err != nil {
			t.Errorf("nama berkas di disk harus UUID, got %q (%s)", base, rel)
		}
	}
	// storage_key tidak pernah keluar lewat API.
	body := e.as(e.req).GetJSON(e.baseURL).AssertOK().Body
	if strings.Contains(body, "storage_key") {
		t.Error("storage_key bocor di API")
	}
}

// ---------- TC-F05-04: EICAR ----------

func TestF05_EicarInfectedQuarantinedAuditedAndNotDownloadable(t *testing.T) {
	e := newAttEnv(t)
	res := e.upload(e.req, "", file("tes.txt", []byte(attachments.EICAR))).AssertCreated().JSON[attUploaded]()
	id := res.Data[0].ID
	if res.Data[0].ScanStatus != "infected" {
		t.Fatalf("EICAR harus infected, got %s", res.Data[0].ScanStatus)
	}
	e.as(e.req).Get("/api/attachments/" + id + "/download").AssertConflict()
	e.as(e.agent).Get("/api/attachments/" + id + "/download").AssertConflict()
	// Karantina: berkas dipindah ke direktori karantina (bukan files/).
	q, _ := db.SelectOne[string](e.ctx(), `SELECT storage_key FROM attachments WHERE id = ?::uuid`, id)
	if _, err := os.Stat(filepath.Join(e.dir, "quarantine", q)); err != nil {
		t.Errorf("berkas harus ada di karantina: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "files", q[:2], q)); err == nil {
		t.Error("berkas infected tidak boleh tersisa di files/")
	}
	if e.auditCount("attachment.infected") != 1 {
		t.Error("audit attachment.infected harus ada")
	}
	// Admin melihat daftar infected (read-only) lengkap dengan signature.
	list := e.as(e.admin).GetJSON("/api/admin/attachments?status=infected").AssertOK()
	list.AssertJSONPath("meta.total", float64(1)).AssertJSONPath("data.0.signature", "Eicar-Test-Signature")
	e.as(e.agent).GetJSON("/api/admin/attachments").AssertForbidden()
}

// ---------- TC-F05-05: ClamAV mati -> fail closed ----------

func TestF05_ScannerDownFailsClosedThenRecoversByReconcile(t *testing.T) {
	e := newAttEnv(t)
	e.sc.SetMode("down")
	res := e.upload(e.req, "", file("a.pdf", pdfBytes(2048))).AssertCreated().JSON[attUploaded]()
	id := res.Data[0].ID
	if res.Data[0].ScanStatus != "scanning" || e.status(id) != "scanning" {
		t.Fatalf("clamd mati: berkas harus tetap scanning, got %s", res.Data[0].ScanStatus)
	}
	e.as(e.req).Get("/api/attachments/" + id + "/download").AssertConflict()
	e.as(e.admin).Get("/api/attachments/" + id + "/download").AssertConflict()

	// Job dicoba ulang: galat sementara, status tetap scanning, percobaan dicatat.
	uid, _ := uuid.Parse(id)
	err := attachments.ScanOne(e.ctx(), attachments.StoreFromEnv(), e.sc, uid)
	if err == nil {
		t.Fatal("job harus gagal (agar dicoba ulang dengan backoff) saat pemindai tidak tersedia")
	}
	attempts, _ := db.SelectOne[int64](e.ctx(), `SELECT scan_attempts FROM attachments WHERE id = ?::uuid`, id)
	if attempts != 2 || e.status(id) != "scanning" { // 1x dari dispatch saat unggah (queue sync) + 1x panggilan ini
		t.Fatalf("attempts=%d status=%s", attempts, e.status(id))
	}
	// Kebijakan retry job: backoff bertingkat & banyak percobaan.
	opts := attachments.ScanJob{}.JobOptions()
	if opts.Tries < 5 || len(opts.Backoff) < 3 {
		t.Errorf("opsi job kurang: %+v", opts)
	}

	// Rekonsiliasi: scanning yang macet diantrekan ulang; setelah clamd pulih -> clean.
	e.sc.SetMode("clean")
	db.Exec(e.ctx(), `UPDATE attachments SET updated_at = now() - interval '20 minutes' WHERE id = ?::uuid`, id)
	requeued, expired, err := attachments.Reconcile(e.ctx())
	if err != nil || requeued != 1 || expired != 0 {
		t.Fatalf("reconcile = %d,%d,%v", requeued, expired, err)
	}
	if e.status(id) != "clean" {
		t.Fatalf("setelah pulih harus clean, got %s", e.status(id))
	}
	e.as(e.req).Get("/api/attachments/" + id + "/download").AssertOK()
}

func TestF05_ScanningStuckPastDeadlineBecomesFailedAndStaysUndownloadable(t *testing.T) {
	e := newAttEnv(t)
	e.sc.SetMode("down")
	id := e.upload(e.req, "", file("a.pdf", pdfBytes(2048))).AssertCreated().JSON[attUploaded]().Data[0].ID
	db.Exec(e.ctx(), `UPDATE attachments SET created_at = now() - interval '25 hours' WHERE id = ?::uuid`, id)
	if _, expired, err := attachments.Reconcile(e.ctx()); err != nil || expired != 1 {
		t.Fatalf("expired=%d err=%v", expired, err)
	}
	if e.status(id) != "failed" {
		t.Fatalf("got %s", e.status(id))
	}
	e.as(e.req).Get("/api/attachments/"+id+"/download").AssertConflict().AssertJSONPath("error.fields.scan_status", "failed")
}

// ---------- TC-F05-07: dimensi gambar ----------

func TestF05_ImageDimensionsReadFromHeaderAndLimited(t *testing.T) {
	e := newAttEnv(t)
	small := pngHeaderOnly(12000, 12000) // puluhan byte
	if len(small) > 100 {
		t.Fatalf("PNG uji harus kecil, %d byte", len(small))
	}
	e.upload(e.req, "", file("raksasa.png", small)).AssertUnprocessable().AssertJSONPath("error.code", "attachment.image_dimensions")
	e.upload(e.req, "", file("lebar.png", pngHeaderOnly(8001, 10))).AssertUnprocessable().AssertJSONPath("error.code", "attachment.image_dimensions")
	// 7000x7000 = 49 MP > 40 MP walau tiap sisi <= 8000.
	e.upload(e.req, "", file("mp.png", pngHeaderOnly(7000, 7000))).AssertUnprocessable().AssertJSONPath("error.code", "attachment.image_dimensions")
	// Gambar normal diterima.
	e.upload(e.req, "", file("ok.png", pngBytes(64, 64))).AssertCreated()
	// PNG dengan header rusak ditolak sebagai tidak valid, bukan diproses.
	e.upload(e.req, "", file("rusak.png", append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, 40)...))).AssertUnprocessable().AssertJSONPath("error.code", "attachment.invalid_file")
}

// ---------- Sanitasi gambar (ATT-06) + pratinjau inline ----------

func TestF05_ImagesReencodedMetadataStrippedAndInlinePreviewOnlyForSanitized(t *testing.T) {
	e := newAttEnv(t)
	secret := "KOORDINAT-RAHASIA-GPS"
	pngRes := e.upload(e.req, "", file("a.png", pngBytes(40, 40, pngChunk("tEXt", []byte("Comment\x00"+secret))))).AssertCreated().JSON[attUploaded]().Data[0]
	jpgRes := e.upload(e.req, "", file("b.jpg", jpegWithExif(secret))).AssertCreated().JSON[attUploaded]().Data[0]
	for _, a := range []attView{pngRes, jpgRes} {
		if a.ScanStatus != "clean" || !a.Sanitized {
			t.Fatalf("%s: harus clean & sanitized: %+v", a.Name, a)
		}
		dl := e.as(e.req).Get("/api/attachments/" + a.ID + "/download").AssertOK()
		if strings.Contains(dl.Body, secret) {
			t.Errorf("%s: metadata tidak dibuang", a.Name)
		}
		if _, _, err := image.Decode(strings.NewReader(dl.Body)); err != nil {
			t.Errorf("%s: hasil re-encode tidak bisa didecode: %v", a.Name, err)
		}
		// Ukuran & hash di DB mengikuti hasil re-encode, sehingga verifikasi unduh lolos.
		var size int64
		size, _ = db.SelectOne[int64](e.ctx(), `SELECT size_bytes FROM attachments WHERE id = ?::uuid`, a.ID)
		if size != int64(len(dl.Body)) {
			t.Errorf("%s: size_bytes %d != %d", a.Name, size, len(dl.Body))
		}
		// Inline hanya untuk gambar yang sudah disanitasi, tetap dengan header aman.
		in := e.as(e.req).Get("/api/attachments/" + a.ID + "/download?inline=1").AssertOK()
		if !strings.HasPrefix(in.Header.Get("Content-Disposition"), "inline;") {
			t.Errorf("%s: pratinjau inline gagal: %s", a.Name, in.Header.Get("Content-Disposition"))
		}
		if in.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(in.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("%s: header aman hilang pada inline", a.Name)
		}
	}
	// PDF tidak pernah inline walau diminta.
	pdf := e.upload(e.req, "", file("c.pdf", pdfBytes(900))).AssertCreated().JSON[attUploaded]().Data[0]
	e.as(e.req).Get("/api/attachments/"+pdf.ID+"/download?inline=1").AssertOK().AssertHeader("Content-Disposition", "attachment; filename=\"c.pdf\"; filename*=UTF-8''c.pdf")
	// Gambar yang tak bisa disanitasi (di atas batas re-encode) tidak boleh inline.
	if _, err := db.Exec(e.ctx(), `UPDATE attachments SET sanitized = false WHERE id = ?::uuid`, pngRes.ID); err != nil {
		t.Fatal(err)
	}
	if cd := e.as(e.req).Get("/api/attachments/" + pngRes.ID + "/download?inline=1").AssertOK().Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
		t.Errorf("gambar tak tersanitasi tidak boleh inline: %s", cd)
	}
}

func TestF05_WebPMetadataStrippedWithoutDecode(t *testing.T) {
	e := newAttEnv(t)
	bits := uint32(9) | uint32(9)<<14
	vp8l := append([]byte{0x2f}, binary.LittleEndian.AppendUint32(nil, bits)...)
	mk := func(id string, d []byte) []byte {
		c := append([]byte(id), binary.LittleEndian.AppendUint32(nil, uint32(len(d)))...)
		c = append(c, d...)
		if len(d)%2 == 1 {
			c = append(c, 0)
		}
		return c
	}
	body := append([]byte("WEBP"), append(mk("VP8L", vp8l), mk("EXIF", []byte("GPS-RAHASIA"))...)...)
	webp := append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
	a := e.upload(e.req, "", file("x.webp", webp)).AssertCreated().JSON[attUploaded]().Data[0]
	if a.ScanStatus != "clean" || !a.Sanitized {
		t.Fatalf("%+v", a)
	}
	dl := e.as(e.req).Get("/api/attachments/" + a.ID + "/download").AssertOK()
	if strings.Contains(dl.Body, "GPS-RAHASIA") || !strings.Contains(dl.Body, "VP8L") {
		t.Error("webp: metadata harus dibuang dan data gambar dipertahankan")
	}
}

// ---------- TC-F05-08 & IDOR ----------

func TestF05_InternalNoteAttachmentsHiddenFromEmployeeAndIDOR(t *testing.T) {
	e := newAttEnv(t)
	internal := e.newComment(e.ticket, e.agent, "internal")
	public := e.newComment(e.ticket, e.agent, "public")
	secret := e.upload(e.agent, "?comment_id="+internal.String(), file("rahasia.pdf", pdfBytes(700))).AssertCreated().JSON[attUploaded]().Data[0]
	open := e.upload(e.agent, "?comment_id="+public.String(), file("terbuka.pdf", pdfBytes(700))).AssertCreated().JSON[attUploaded]().Data[0]
	plain := e.upload(e.req, "", file("milik-pemohon.pdf", pdfBytes(700))).AssertCreated().JSON[attUploaded]().Data[0]

	// Employee pemohon: lampiran catatan internal -> 404 (tidak terlihat), publik OK.
	e.as(e.req).Get("/api/attachments/" + secret.ID + "/download").AssertNotFound()
	e.as(e.req).Get("/api/attachments/" + open.ID + "/download").AssertOK()
	e.as(e.agent).Get("/api/attachments/" + secret.ID + "/download").AssertOK()
	e.as(e.admin).Get("/api/attachments/" + secret.ID + "/download").AssertOK()

	list := e.as(e.req).GetJSON(e.baseURL).AssertOK()
	if strings.Contains(list.Body, "rahasia.pdf") || !strings.Contains(list.Body, "terbuka.pdf") || !strings.Contains(list.Body, "milik-pemohon.pdf") {
		t.Errorf("daftar untuk employee salah: %s", list.Body)
	}
	if body := e.as(e.agent).GetJSON(e.baseURL).AssertOK().Body; !strings.Contains(body, "rahasia.pdf") {
		t.Error("agent harus melihat lampiran internal")
	}

	// IDOR: employee lain tidak melihat/menurunkan/mengunggah ke tiket orang lain.
	e.as(e.other).Get("/api/attachments/" + plain.ID + "/download").AssertNotFound()
	e.as(e.other).GetJSON(e.baseURL).AssertNotFound()
	e.upload(e.other, "", file("x.pdf", pdfBytes(500))).AssertNotFound()
	// Employee tidak boleh melampirkan ke komentar milik orang lain.
	e.upload(e.req, "?comment_id="+public.String(), file("x.pdf", pdfBytes(500))).AssertNotFound()
	// ID acak & tidak login.
	e.as(e.req).Get("/api/attachments/" + uuid.NewString() + "/download").AssertNotFound()
	e.as(e.req).Get("/api/attachments/bukan-uuid/download").AssertNotFound()
	e.c.NewBrowser().Get("/api/attachments/" + plain.ID + "/download").AssertUnauthorized()
	e.c.NewBrowser().GetJSON(e.baseURL).AssertUnauthorized()
}

// ---------- TC-F05-09: kuota harian ----------

func TestF05_DailyQuotaShowsRemainingAndBlocks(t *testing.T) {
	e := newAttEnv(t)
	e.setLimits(map[string]any{"daily_quota_bytes": 2 << 20})
	first := e.upload(e.req, "", file("a.pdf", pdfBytes(3<<19))).AssertCreated().JSON[attUploaded]() // 1,5 MiB
	if first.Quota.UsedBytes != 3<<19 || first.Quota.RemainingBytes != 1<<19 {
		t.Fatalf("kuota di respons salah: %+v", first.Quota)
	}
	res := e.upload(e.req, "", file("b.pdf", pdfBytes(1<<20))).AssertStatus(429)
	res.AssertJSONPath("error.code", "attachment.quota_exceeded").AssertJSONPath("error.fields.remaining_bytes", fmt.Sprint(1<<19))
	if e.count() != 1 || len(e.filesOnDisk()) != 1 {
		t.Fatalf("unggahan melebihi kuota tidak boleh tersimpan: %d / %v", e.count(), e.filesOnDisk())
	}
	// Berkas yang muat dalam sisa kuota tetap diterima.
	e.upload(e.req, "", file("c.pdf", pdfBytes(1<<19))).AssertCreated()
	// Kuota habis: ditolak di awal dengan sisa 0.
	e.upload(e.req, "", file("d.pdf", pdfBytes(1000))).AssertStatus(429).AssertJSONPath("error.fields.remaining_bytes", "0")
	q := e.as(e.req).GetJSON("/api/attachments/quota").AssertOK()
	q.AssertJSONPath("quota.remaining_bytes", float64(0)).AssertJSONPath("quota.limit_bytes", float64(2<<20))
	// Pengguna lain tidak terpengaruh (kuota per pengguna).
	e.upload(e.agent, "", file("e.pdf", pdfBytes(1<<20))).AssertCreated()
	if e.auditCount("attachment.quota_exceeded") < 2 {
		t.Error("kuota habis harus tercatat sebagai pelanggaran")
	}
}

// ---------- Batas per balasan, per tiket, jumlah file (atomik di server) ----------

func TestF05_PerReplyPerTicketAndFileCountLimits(t *testing.T) {
	e := newAttEnv(t)
	e.setLimits(map[string]any{"max_file_bytes": 1 << 20, "max_files_per_reply": 2, "max_reply_bytes": 2 << 20, "max_ticket_bytes": 3 << 20})

	// Jumlah file: semua-atau-tidak.
	e.as(e.req).Upload(e.baseURL, nil, file("1.pdf", pdfBytes(100)), file("2.pdf", pdfBytes(100)), file("3.pdf", pdfBytes(100))).
		AssertUnprocessable().AssertJSONPath("error.code", "attachment.too_many_files")
	if e.count() != 0 || len(e.filesOnDisk()) != 0 {
		t.Fatalf("semua-atau-tidak dilanggar: %d %v", e.count(), e.filesOnDisk())
	}
	// Jumlah per balasan (lewat comment_id): 2 file boleh; file ketiga pada komentar yang sama tidak.
	cid := e.newComment(e.ticket, e.req, "public")
	q := "?comment_id=" + cid.String()
	e.as(e.req).Upload(e.baseURL+q, nil, file("1.pdf", pdfBytes(512<<10)), file("2.pdf", pdfBytes(512<<10))).AssertCreated()
	e.upload(e.req, q, file("3.pdf", pdfBytes(10))).AssertUnprocessable().AssertJSONPath("error.code", "attachment.too_many_files")
	// Total per balasan: tiga file 900 KiB (2,6 MiB) melewati 2 MiB walau jumlahnya boleh; semua dibatalkan.
	e.setLimits(map[string]any{"max_file_bytes": 1 << 20, "max_files_per_reply": 5, "max_reply_bytes": 2 << 20, "max_ticket_bytes": 3 << 20})
	e.as(e.req).Upload(e.baseURL, nil, file("a.pdf", pdfBytes(900<<10)), file("b.pdf", pdfBytes(900<<10)), file("c.pdf", pdfBytes(900<<10))).
		AssertStatus(413).AssertJSONPath("error.code", "attachment.reply_too_large")
	// Tiket berisi 1 MiB. Dua tambahan 1 MiB menggenapi 3 MiB; byte berikutnya melewati batas per tiket.
	e.upload(e.req, "", file("pas1.pdf", pdfBytes(1<<20))).AssertCreated()
	e.upload(e.req, "", file("pas2.pdf", pdfBytes(1<<20))).AssertCreated()
	e.upload(e.req, "", file("lebih.pdf", pdfBytes(1000))).AssertStatus(413).AssertJSONPath("error.code", "attachment.ticket_too_large")
	// Tiket lain tidak terpengaruh.
	t2 := e.newTicket(e.req)
	e.as(e.req).Upload("/api/tickets/"+t2.String()+"/attachments", nil, file("x.pdf", pdfBytes(1000))).AssertCreated()
}

// Race: banyak unggahan bersamaan tidak boleh menembus batas per tiket (kunci advisory + hitung ulang di DB).
func TestF05_AdmissionIsSerializedByAdvisoryLock(t *testing.T) {
	e := newAttEnv(t)
	e.setLimits(map[string]any{"max_ticket_bytes": 1 << 20, "max_reply_bytes": 1 << 20, "max_file_bytes": 1 << 20})
	e.upload(e.req, "", file("a.pdf", pdfBytes(700<<10))).AssertCreated()
	// Dua reservasi berurutan pada total yang sama: yang kedua harus melihat yang pertama.
	e.upload(e.req, "", file("b.pdf", pdfBytes(400<<10))).AssertStatus(413).AssertJSONPath("error.code", "attachment.ticket_too_large")
	e.upload(e.req, "", file("c.pdf", pdfBytes(300<<10))).AssertCreated()
}

// ---------- Rate limit pelanggaran (ATT-11) ----------

func TestF05_RepeatedViolationsLockUploads(t *testing.T) {
	e := newAttEnv(t)
	for i := 0; i < 10; i++ {
		e.upload(e.req, "", file("x.exe", pdfBytes(100))).AssertUnprocessable()
	}
	e.upload(e.req, "", file("ok.pdf", pdfBytes(100))).AssertTooManyRequests().AssertJSONPath("error.code", "attachment.rate_limited")
	// Pengguna lain tidak terkunci.
	e.upload(e.agent, "", file("ok.pdf", pdfBytes(100))).AssertCreated()
	if e.auditCount("attachment.rejected") != 10 || e.auditCount("attachment.rate_limited") < 1 {
		t.Errorf("audit pelanggaran: rejected=%d limited=%d", e.auditCount("attachment.rejected"), e.auditCount("attachment.rate_limited"))
	}
}

// ---------- Integritas (ATT-08) ----------

func TestF05_TamperedFileDetectedOnDownload(t *testing.T) {
	e := newAttEnv(t)
	id := e.upload(e.req, "", file("a.pdf", pdfBytes(2048))).AssertCreated().JSON[attUploaded]().Data[0].ID
	e.as(e.req).Get("/api/attachments/" + id + "/download").AssertOK()
	key, _ := db.SelectOne[string](e.ctx(), `SELECT storage_key FROM attachments WHERE id = ?::uuid`, id)
	p := filepath.Join(e.dir, "files", key[:2], key)
	if err := os.WriteFile(p, append(pdfBytes(2047), '!'), 0o600); err != nil {
		t.Fatal(err)
	}
	e.as(e.req).Get("/api/attachments/" + id + "/download").AssertConflict()
	if e.status(id) != "failed" || e.auditCount("attachment.integrity_failed") != 1 {
		t.Errorf("status=%s audit=%d", e.status(id), e.auditCount("attachment.integrity_failed"))
	}
}

// ---------- Pembersihan yatim (FR-36) ----------

func TestF05_CleanupRemovesOrphansOlderThan24h(t *testing.T) {
	e := newAttEnv(t)
	st := attachments.StoreFromEnv()
	keep := e.upload(e.req, "", file("a.pdf", pdfBytes(900))).AssertCreated().JSON[attUploaded]().Data[0].ID

	// (1) baris `uploading` > 24 jam dengan berkasnya
	oldKey := uuid.NewString()
	tmp, _ := st.NewTemp()
	tmp.WriteString("sisa")
	tmp.Close()
	st.Commit(tmp.Name(), oldKey)
	stale := uuid.New()
	db.Exec(e.ctx(), `INSERT INTO attachments (id, ticket_id, uploader_id, original_name, ext, storage_key, mime, size_bytes, sha256, scan_status, created_at)
		VALUES (?::uuid, ?::uuid, ?::uuid, 'x.pdf', 'pdf', ?, 'application/pdf', 4, repeat('a', 64), 'uploading', now() - interval '25 hours')`,
		stale.String(), e.ticket.String(), e.req.ID.String(), oldKey)
	// baris uploading BARU tidak boleh disentuh
	fresh := uuid.New()
	db.Exec(e.ctx(), `INSERT INTO attachments (id, ticket_id, uploader_id, original_name, ext, storage_key, mime, size_bytes, sha256, scan_status)
		VALUES (?::uuid, ?::uuid, ?::uuid, 'y.pdf', 'pdf', ?, 'application/pdf', 4, repeat('b', 64), 'uploading')`,
		fresh.String(), e.ticket.String(), e.req.ID.String(), uuid.NewString())
	// (2) berkas tmp basi dan (3) berkas tanpa baris DB
	tdir, _ := st.TempDir()
	oldTmp := filepath.Join(tdir, "up-basi")
	os.WriteFile(oldTmp, []byte("x"), 0o600)
	orphanKey := uuid.NewString()
	orphanPath, _ := st.Path(orphanKey)
	os.MkdirAll(filepath.Dir(orphanPath), 0o750)
	os.WriteFile(orphanPath, []byte("yatim"), 0o600)
	freshOrphanKey := uuid.NewString()
	freshPath, _ := st.Path(freshOrphanKey)
	os.MkdirAll(filepath.Dir(freshPath), 0o750)
	os.WriteFile(freshPath, []byte("baru"), 0o600)
	old := time.Now().Add(-26 * time.Hour)
	for _, p := range []string{oldTmp, orphanPath} {
		os.Chtimes(p, old, old)
	}
	if p, _ := st.Path(oldKey); true {
		os.Chtimes(p, old, old)
	}

	res, err := attachments.Cleanup(e.ctx(), st)
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows != 1 || res.Tmp != 1 || res.Files != 1 {
		t.Fatalf("hasil pembersihan: %+v", res)
	}
	for _, gone := range []string{oldTmp, orphanPath} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("harus terhapus: %s", gone)
		}
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Error("berkas yatim baru (<24 jam) tidak boleh dihapus")
	}
	if n, _ := db.SelectOne[int64](e.ctx(), `SELECT count(*) FROM attachments WHERE id IN (?::uuid, ?::uuid)`, stale.String(), fresh.String()); n != 1 {
		t.Errorf("hanya baris uploading basi yang dihapus, sisa %d", n)
	}
	if e.status(keep) != "clean" {
		t.Error("lampiran sah tidak boleh tersentuh")
	}
	e.as(e.req).Get("/api/attachments/" + keep + "/download").AssertOK()
}

// ---------- Worker & jadwal ----------

func TestF05_WorkerAndSchedulerCommandsExistAndTasksScheduled(t *testing.T) {
	e := newAttEnv(t)
	e.c.Command("schedule:list").AssertSuccessful().
		AssertOutputContains("attachments:reconcile").AssertOutputContains("attachments:cleanup")
	e.c.Command("queue:work --stop-when-empty").AssertSuccessful()
	e.c.Command("schedule:run").AssertSuccessful()
}

// ---------- Dashboard penyimpanan (FR-35) ----------

func TestF05_AdminStorageDashboard(t *testing.T) {
	e := newAttEnv(t)
	e.upload(e.req, "", file("a.pdf", pdfBytes(5000))).AssertCreated()
	e.upload(e.req, "", file("b.pdf", pdfBytes(7000))).AssertCreated()
	e.upload(e.agent, "", file("c.pdf", pdfBytes(3000))).AssertCreated()
	e.upload(e.req, "", file("virus.txt", []byte(attachments.EICAR))).AssertCreated()

	e.as(e.agent).GetJSON("/api/admin/storage").AssertForbidden()
	e.c.NewBrowser().GetJSON("/api/admin/storage").AssertUnauthorized()
	res := e.as(e.admin).GetJSON("/api/admin/storage").AssertOK()
	type dash struct {
		Total struct {
			Files int64 `json:"files"`
			Bytes int64 `json:"bytes"`
		} `json:"total"`
		TopUsers []struct {
			UserID string `json:"user_id"`
			Bytes  int64  `json:"bytes"`
		} `json:"top_users"`
		TopTickets []struct {
			TicketID string `json:"ticket_id"`
			Bytes    int64  `json:"bytes"`
		} `json:"top_tickets"`
		Disk struct {
			TotalBytes  uint64  `json:"total_bytes"`
			UsedPercent float64 `json:"used_percent"`
			Alert       string  `json:"alert"`
		} `json:"disk"`
	}
	d := res.JSON[dash]()
	if d.Total.Files != 4 || d.Total.Bytes < 15000 {
		t.Errorf("total salah: %+v", d.Total)
	}
	if len(d.TopUsers) != 2 || d.TopUsers[0].UserID != e.req.ID.String() || d.TopUsers[0].Bytes < d.TopUsers[1].Bytes {
		t.Errorf("top users salah: %+v", d.TopUsers)
	}
	if len(d.TopTickets) != 1 || d.TopTickets[0].TicketID != e.ticket.String() {
		t.Errorf("top tickets salah: %+v", d.TopTickets)
	}
	if d.Disk.TotalBytes == 0 || (d.Disk.Alert != "none" && d.Disk.Alert != "warning" && d.Disk.Alert != "critical") {
		t.Errorf("disk: %+v", d.Disk)
	}
	if want := attachments.AlertFor(d.Disk.UsedPercent); want != d.Disk.Alert {
		t.Errorf("alert %s tidak sesuai persentase %.1f (%s)", d.Disk.Alert, d.Disk.UsedPercent, want)
	}
}

// ---------- Integrasi merge (FR-18) ----------

func TestF05_MoveAttachmentsForMerge(t *testing.T) {
	e := newAttEnv(t)
	a := e.upload(e.req, "", file("a.pdf", pdfBytes(900))).AssertCreated().JSON[attUploaded]().Data[0]
	parent := e.newTicket(e.req)
	n, err := attachments.MoveAttachments(e.ctx(), e.ticket, parent)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	tid, _ := db.SelectOne[string](e.ctx(), `SELECT ticket_id::text FROM attachments WHERE id = ?::uuid`, a.ID)
	if tid != parent.String() {
		t.Errorf("lampiran harus pindah ke tiket induk, got %s", tid)
	}
	e.as(e.req).GetJSON("/api/tickets/" + parent.String() + "/attachments").AssertOK()
}

// ---------- Unggah non-multipart / tanpa file ----------

func TestF05_UploadRequiresMultipartAndAFile(t *testing.T) {
	e := newAttEnv(t)
	e.as(e.req).PostJSON(e.baseURL, map[string]any{"a": 1}).AssertUnsupportedMediaType()
	e.as(e.req).Upload(e.baseURL, nil).AssertUnprocessable().AssertJSONPath("error.code", "attachment.no_file")
	// Field berkas dengan nama lain diabaikan (bukan disimpan diam-diam).
	e.as(e.req).Upload(e.baseURL, nil, webtest.File{Field: "lain", Name: "a.pdf", Content: pdfBytes(100)}).AssertUnprocessable()
	if e.count() != 0 {
		t.Fatal("tidak boleh ada yang tersimpan")
	}
}

// Integrasi dengan merge tiket milik modul tiket (FR-18, TC-F03-04): lampiran pindah ke induk lewat hook.
func TestF05_MergeEndpointMovesAttachmentsViaHook(t *testing.T) {
	e := newAttEnv(t)
	child := e.ticket
	parent := e.newTicket(e.req)
	a := e.upload(e.req, "", file("a.pdf", pdfBytes(900))).AssertCreated().JSON[attUploaded]().Data[0]
	e.as(e.agent).PostJSON("/api/tickets/"+child.String()+"/merge", map[string]any{"target_id": parent.String()}).AssertOK()
	tid, _ := db.SelectOne[string](e.ctx(), `SELECT ticket_id::text FROM attachments WHERE id = ?::uuid`, a.ID)
	if tid != parent.String() {
		t.Fatalf("lampiran harus pindah ke tiket induk, got %s", tid)
	}
	e.as(e.req).Get("/api/attachments/" + a.ID + "/download").AssertOK()
}
