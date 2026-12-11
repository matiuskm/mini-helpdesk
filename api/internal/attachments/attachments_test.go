package attachments

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd.txt":            "passwd.txt",
		`..\..\windows\system.log`:        "system.log",
		"lap\u202Eorang.txt":              "laporang.txt", // bidi override dibuang
		"a\x00b\x07c.pdf":                 "abc.pdf",
		"  spasi dan titik.pdf. . ":       "spasi dan titik.pdf",
		"/":                               "",
		"..":                              "",
		"C:\\Users\\x\\foto.png":          "foto.png",
		"dokumen\u200B.pdf":               "dokumen.pdf", // zero width
		strings.Repeat("a", 300) + ".pdf": strings.Repeat("a", 146) + ".pdf",
	}
	for in, want := range cases {
		if got := NormalizeName(in, 150); got != want {
			t.Errorf("NormalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckName(t *testing.T) {
	ok := []string{"laporan.pdf", "Foto Liburan.JPG", "data.2024.12.csv", "laporan final.v2.docx", "a.zip"}
	for _, n := range ok {
		if _, why := CheckName(n); why != NameOK {
			t.Errorf("%q harus lolos, ditolak %s", n, why)
		}
	}
	bad := map[string]ErrName{
		"foto.svg":        NameNotAllowed,
		"x.html":          NameNotAllowed,
		"x.exe":           NameNotAllowed,
		"x.docm":          NameNotAllowed,
		"laporan.pdf.exe": NameNotAllowed,
		"laporan.exe.pdf": NameDoubleExt,
		"a.pdf.txt":       NameDoubleExt,
		"a.php.png":       NameDoubleExt,
		"tanpaekstensi":   NameNoExt,
		".pdf":            NameNoExt,
		"akhir.":          NameNoExt,
		"":                NameInvalid,
	}
	for n, want := range bad {
		if _, why := CheckName(n); why != want {
			t.Errorf("CheckName(%q) = %q, want %q", n, why, want)
		}
	}
}

func TestDetectKind(t *testing.T) {
	cases := []struct {
		name string
		data string
		want Kind
	}{
		{"png", "\x89PNG\r\n\x1a\nxxxx", KindPNG},
		{"jpeg", "\xff\xd8\xff\xe0abcd", KindJPEG},
		{"gif", "GIF89a....", KindGIF},
		{"webp", "RIFF\x04\x00\x00\x00WEBPVP8L", KindWebP},
		{"pdf", "%PDF-1.7\n...", KindPDF},
		{"zip", "PK\x03\x04....", KindZip},
		{"text", "halo dunia\nbaris dua\n", KindText},
		{"utf8 bom", "\xef\xbb\xbfid,nama\n1,Budi\n", KindText},
		{"exe", "MZ\x90\x00\x03", KindUnknown},
		{"elf", "\x7fELF\x02", KindUnknown},
		{"shebang", "#!/bin/sh\nrm -rf /", KindUnknown},
		{"svg", "<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>", KindUnknown},
		{"html", "  \n<!DOCTYPE html><html>", KindUnknown},
		{"xml", "<?xml version='1.0'?><a/>", KindUnknown},
		{"binary nul", "abc\x00def", KindUnknown},
		{"kosong", "", KindUnknown},
	}
	for _, c := range cases {
		if got := DetectKind([]byte(c.data)); got != c.want {
			t.Errorf("%s: DetectKind = %s, want %s", c.name, got, c.want)
		}
	}
	if !MatchExt("pdf", KindPDF) || MatchExt("pdf", KindUnknown) || MatchExt("png", KindJPEG) || !MatchExt("docx", KindZip) {
		t.Error("MatchExt salah")
	}
}

func writeZip(t *testing.T, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, b := range files {
		w, _ := zw.Create(n)
		w.Write(b)
	}
	zw.Close()
	f.Close()
	return p
}

func TestInspectZip(t *testing.T) {
	docx := writeZip(t, map[string][]byte{"[Content_Types].xml": []byte("<x/>"), "word/document.xml": []byte("<d/>")})
	if err := InspectZip(docx, "docx"); err != nil {
		t.Errorf("docx valid ditolak: %v", err)
	}
	if err := InspectZip(docx, "xlsx"); !errors.Is(err, ErrZipInvalid) {
		t.Errorf("docx berekstensi xlsx harus tidak valid, got %v", err)
	}
	macro := writeZip(t, map[string][]byte{"[Content_Types].xml": []byte("<x/>"), "word/document.xml": []byte("<d/>"), "word/vbaProject.bin": []byte("x")})
	if err := InspectZip(macro, "docx"); !errors.Is(err, ErrZipMacro) {
		t.Errorf("makro harus ditolak, got %v", err)
	}
	many := map[string][]byte{}
	for i := 0; i < MaxZipEntries+1; i++ {
		many[strings.Repeat("a", 3)+string(rune('A'+i%26))+strings.Repeat("b", i%50)+"/"+itoa(i)] = []byte("x")
	}
	if err := InspectZip(writeZip(t, many), "zip"); !errors.Is(err, ErrZipTooManyEntries) {
		t.Errorf("terlalu banyak entri harus ditolak, got %v", err)
	}
	// Zip bomb: 64 MiB nol terkompresi sangat kecil.
	p := filepath.Join(t.TempDir(), "bomb.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("nol.bin")
	chunk := make([]byte, 1<<20)
	for i := 0; i < 64; i++ {
		w.Write(chunk)
	}
	zw.Close()
	f.Close()
	if err := InspectZip(p, "zip"); !errors.Is(err, ErrZipRatio) {
		t.Errorf("zip bomb harus ditolak, got %v", err)
	}
	if err := InspectZip(filepath.Join(t.TempDir(), "tidak-ada"), "zip"); err == nil {
		t.Error("berkas tidak ada harus galat")
	}
	junk := filepath.Join(t.TempDir(), "j.zip")
	os.WriteFile(junk, []byte("PK\x03\x04bukan zip"), 0o600)
	if err := InspectZip(junk, "zip"); !errors.Is(err, ErrZipInvalid) {
		t.Errorf("zip rusak harus tidak valid, got %v", err)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func riff(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	return append(out, body...)
}

func chunk(id string, data []byte) []byte {
	c := []byte(id)
	c = binary.LittleEndian.AppendUint32(c, uint32(len(data)))
	c = append(c, data...)
	if len(data)%2 == 1 {
		c = append(c, 0)
	}
	return c
}

func TestWebPSizeAndSanitize(t *testing.T) {
	// VP8L: signature 0x2f lalu (w-1) 14 bit, (h-1) 14 bit -> 100x50.
	bits := uint32(99) | uint32(49)<<14
	vp8l := append([]byte{0x2f}, binary.LittleEndian.AppendUint32(nil, bits)...)
	src := riff(chunk("VP8L", vp8l), chunk("EXIF", []byte("GPS-RAHASIA-LOKASI")), chunk("XMP ", []byte("<x:xmp>rahasia</x:xmp>")))
	p := filepath.Join(t.TempDir(), "a.webp")
	os.WriteFile(p, src, 0o600)
	w, h, err := ImageSize(p, KindWebP)
	if err != nil || w != 100 || h != 50 {
		t.Fatalf("webp size = %d x %d, err %v", w, h, err)
	}
	var out bytes.Buffer
	if err := SanitizeWebP(p, &out); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("GPS-RAHASIA")) || bytes.Contains(out.Bytes(), []byte("EXIF")) || bytes.Contains(out.Bytes(), []byte("XMP ")) {
		t.Error("metadata webp tidak dibuang")
	}
	if !bytes.Contains(out.Bytes(), []byte("VP8L")) || !bytes.HasPrefix(out.Bytes(), []byte("RIFF")) {
		t.Error("data gambar webp hilang")
	}
	if int(binary.LittleEndian.Uint32(out.Bytes()[4:8]))+8 != out.Len() {
		t.Error("ukuran RIFF hasil tidak konsisten")
	}
	// Terlalu besar: VP8X kanvas 20000 x 20000.
	vp8x := make([]byte, 10)
	vp8x[4], vp8x[5], vp8x[6] = byte((20000-1)&0xff), byte((20000-1)>>8), 0
	vp8x[7], vp8x[8], vp8x[9] = byte((20000-1)&0xff), byte((20000-1)>>8), 0
	big := filepath.Join(t.TempDir(), "b.webp")
	os.WriteFile(big, riff(chunk("VP8X", vp8x), chunk("VP8L", vp8l)), 0o600)
	if _, _, err := ImageSize(big, KindWebP); !errors.Is(err, ErrImageTooBig) {
		t.Errorf("webp 20000px harus ditolak, got %v", err)
	}
	// Chunk melewati batas -> tidak valid.
	bad := riff(chunk("VP8L", vp8l))
	binary.LittleEndian.PutUint32(bad[16:20], 9999)
	badp := filepath.Join(t.TempDir(), "c.webp")
	os.WriteFile(badp, bad, 0o600)
	if err := SanitizeWebP(badp, io.Discard); !errors.Is(err, ErrImageInvalid) {
		t.Errorf("webp rusak harus ditolak, got %v", err)
	}
}

func TestAlertFor(t *testing.T) {
	for p, want := range map[float64]string{0: "none", 79.9: "none", 80: "warning", 89.9: "warning", 90: "critical", 100: "critical"} {
		if got := AlertFor(p); got != want {
			t.Errorf("AlertFor(%v) = %s, want %s", p, got, want)
		}
	}
}

func TestLimitsValidate(t *testing.T) {
	if bad := Defaults.Validate(); len(bad) != 0 {
		t.Fatalf("default harus valid: %v", bad)
	}
	if bad := Hard.Validate(); len(bad) != 0 {
		t.Fatalf("batas keras harus valid: %v", bad)
	}
	l := Defaults
	l.MaxFileBytes = Hard.MaxFileBytes + 1
	if Validate := l.Validate(); Validate["max_file_bytes"] != "exceeds_hard_limit" {
		t.Errorf("melewati batas keras harus ditolak: %v", Validate)
	}
	l = Defaults
	l.DailyQuotaBytes = 0
	if l.Validate()["daily_quota_bytes"] != "invalid" {
		t.Error("nol harus invalid")
	}
	l = Defaults
	l.MaxFileBytes = 30 * MiB // > MaxReplyBytes default 25
	l.MaxFileBytes = Hard.MaxFileBytes
	l.MaxReplyBytes = 20 * MiB
	if l.Validate()["max_file_bytes"] != "exceeds_reply_total" {
		t.Error("file > total balasan harus ditolak")
	}
}

// fakeClamd menjalankan server clamd minimal: membaca zINSTREAM + chunk, lalu membalas reply.
func fakeClamd(t *testing.T, reply func(data []byte) string) (addr string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				cmd := make([]byte, len("zINSTREAM\x00"))
				if _, err := io.ReadFull(c, cmd); err != nil || string(cmd) != "zINSTREAM\x00" {
					return
				}
				var data []byte
				for {
					var n uint32
					if err := binary.Read(c, binary.BigEndian, &n); err != nil {
						return
					}
					if n == 0 {
						break
					}
					b := make([]byte, n)
					if _, err := io.ReadFull(c, b); err != nil {
						return
					}
					data = append(data, b...)
				}
				c.Write([]byte(reply(data) + "\x00"))
			}(c)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func TestClamdScannerInstream(t *testing.T) {
	addr, stop := fakeClamd(t, func(d []byte) string {
		switch {
		case bytes.Contains(d, []byte("EICAR")):
			return "stream: Eicar-Signature FOUND"
		case bytes.Contains(d, []byte("BESAR")):
			return "INSTREAM size limit exceeded. ERROR"
		}
		return "stream: OK"
	})
	defer stop()
	sc := &ClamdScanner{Addr: addr, ChunkSize: 1024, IOTimeout: 3 * time.Second}
	ctx := context.Background()

	res, err := sc.Scan(ctx, strings.NewReader(strings.Repeat("aman ", 5000)))
	if err != nil || res.Infected {
		t.Fatalf("berkas bersih: %+v %v", res, err)
	}
	res, err = sc.Scan(ctx, strings.NewReader("xx"+EICAR+"yy"))
	if err != nil || !res.Infected || res.Signature != "Eicar-Signature" {
		t.Fatalf("EICAR: %+v %v", res, err)
	}
	if _, err := sc.Scan(ctx, strings.NewReader("BESAR")); !errors.Is(err, ErrScanRejected) {
		t.Fatalf("size limit harus ErrScanRejected, got %v", err)
	}
	stop()
	if _, err := sc.Scan(ctx, strings.NewReader("x")); !errors.Is(err, ErrScannerUnavailable) {
		t.Fatalf("clamd mati harus ErrScannerUnavailable (fail closed), got %v", err)
	}
}

func TestScannerFromEnvFailsClosedWithoutHost(t *testing.T) {
	t.Setenv("CLAMAV_HOST", "")
	if _, err := ScannerFromEnv().Scan(context.Background(), strings.NewReader("x")); !errors.Is(err, ErrScannerUnavailable) {
		t.Fatalf("tanpa CLAMAV_HOST harus fail closed, got %v", err)
	}
	t.Setenv("CLAMAV_HOST", "clamav")
	t.Setenv("CLAMAV_PORT", "3311")
	if s, ok := ScannerFromEnv().(*ClamdScanner); !ok || s.Addr != "clamav:3311" {
		t.Fatalf("env tidak terbaca: %#v", ScannerFromEnv())
	}
}

func TestParseClamdReply(t *testing.T) {
	if r, err := ParseClamdReply("stream: OK"); err != nil || r.Infected {
		t.Error("OK")
	}
	if r, _ := ParseClamdReply("stream: Win.Test.EICAR_HDB-1 FOUND"); !r.Infected || r.Signature != "Win.Test.EICAR_HDB-1" {
		t.Errorf("FOUND: %+v", r)
	}
	if _, err := ParseClamdReply("UNKNOWN COMMAND"); !errors.Is(err, ErrScannerUnavailable) {
		t.Error("balasan tak dikenal harus fail closed")
	}
}

func TestStoreRejectsBadKeys(t *testing.T) {
	st := Store{Root: t.TempDir()}
	for _, k := range []string{"../../etc/passwd", "", "abc", "00000000-0000-0000-0000-00000000000G", "..%2f..", "A0EEBC99-9C0B-4EF8-BB6D-6BB9BD380A11"} {
		if _, err := st.Path(k); err == nil {
			t.Errorf("key %q harus ditolak", k)
		}
		if _, err := st.Open(k); err == nil {
			t.Errorf("Open(%q) harus ditolak", k)
		}
		if err := st.Remove(k); err == nil {
			t.Errorf("Remove(%q) harus ditolak", k)
		}
	}
	p, err := st.Path("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	if err != nil || !strings.HasPrefix(p, st.Root) {
		t.Errorf("key valid: %v %v", p, err)
	}
}
