package attachments

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Kind adalah jenis isi file hasil deteksi magic bytes (bukan Content-Type klien).
type Kind string

const (
	KindPNG     Kind = "png"
	KindJPEG    Kind = "jpeg"
	KindGIF     Kind = "gif"
	KindWebP    Kind = "webp"
	KindPDF     Kind = "pdf"
	KindZip     Kind = "zip"
	KindText    Kind = "text"
	KindUnknown Kind = "unknown"
)

type spec struct {
	mime string
	kind Kind
}

// allowed adalah allowlist ekstensi PRD 8.2 (gambar, dokumen, arsip). SVG/HTML/XML, executable,
// dan dokumen bermakro sengaja tidak ada.
var allowed = map[string]spec{
	"png":  {"image/png", KindPNG},
	"jpg":  {"image/jpeg", KindJPEG},
	"jpeg": {"image/jpeg", KindJPEG},
	"webp": {"image/webp", KindWebP},
	"gif":  {"image/gif", KindGIF},
	"pdf":  {"application/pdf", KindPDF},
	"txt":  {"text/plain; charset=utf-8", KindText},
	"log":  {"text/plain; charset=utf-8", KindText},
	"csv":  {"text/csv; charset=utf-8", KindText},
	"docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", KindZip},
	"xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", KindZip},
	"pptx": {"application/vnd.openxmlformats-officedocument.presentationml.presentation", KindZip},
	"odt":  {"application/vnd.oasis.opendocument.text", KindZip},
	"ods":  {"application/vnd.oasis.opendocument.spreadsheet", KindZip},
	"zip":  {"application/zip", KindZip},
}

// MimeFor mengembalikan MIME yang ditentukan SERVER dari ekstensi tervalidasi.
func MimeFor(ext string) string { return allowed[ext].mime }

// IsImage: gambar yang dapat disanitasi (dan dipratinjau inline setelah itu).
func (k Kind) IsImage() bool { return k == KindPNG || k == KindJPEG || k == KindGIF || k == KindWebP }

// HeaderLen: jumlah byte awal yang dibaca untuk deteksi tipe.
const HeaderLen = 8192

// DetectKind mengenali jenis isi dari byte awal. Teks dianggap valid hanya bila tidak ada NUL,
// bukan markup (HTML/SVG/XML), bukan skrip shebang, dan bukan header executable.
func DetectKind(h []byte) Kind {
	switch {
	case bytes.HasPrefix(h, []byte("\x89PNG\r\n\x1a\n")):
		return KindPNG
	case bytes.HasPrefix(h, []byte{0xFF, 0xD8, 0xFF}):
		return KindJPEG
	case bytes.HasPrefix(h, []byte("GIF87a")), bytes.HasPrefix(h, []byte("GIF89a")):
		return KindGIF
	case len(h) >= 12 && bytes.Equal(h[:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WEBP")):
		return KindWebP
	case bytes.HasPrefix(h, []byte("PK\x03\x04")), bytes.HasPrefix(h, []byte("PK\x05\x06")):
		return KindZip
	case bytes.Contains(h[:min(len(h), 1024)], []byte("%PDF-")):
		return KindPDF
	}
	if looksExecutable(h) {
		return KindUnknown
	}
	if isPlainText(h) {
		return KindText
	}
	return KindUnknown
}

func looksExecutable(h []byte) bool {
	for _, sig := range [][]byte{
		[]byte("MZ"), []byte("\x7fELF"), []byte("#!"),
		{0xCA, 0xFE, 0xBA, 0xBE}, {0xFE, 0xED, 0xFA, 0xCE}, {0xFE, 0xED, 0xFA, 0xCF}, {0xCF, 0xFA, 0xED, 0xFE}, {0xCE, 0xFA, 0xED, 0xFE},
	} {
		if bytes.HasPrefix(h, sig) {
			return true
		}
	}
	return false
}

// isPlainText: UTF-8 valid tanpa NUL/kontrol aneh dan bukan markup aktif.
func isPlainText(h []byte) bool {
	if len(h) == 0 {
		return false
	}
	b := bytes.TrimPrefix(h, []byte{0xEF, 0xBB, 0xBF})
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	// Potongan di batas buffer boleh memotong rune di akhir.
	for i := 0; i < 3 && len(b) > 0; i++ {
		if isUTF8(b) {
			break
		}
		b = b[:len(b)-1]
	}
	if !isUTF8(b) {
		return false
	}
	for _, c := range b {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' && c != '\f' && c != 0x1b {
			return false
		}
	}
	t := strings.ToLower(strings.TrimLeft(string(b[:min(len(b), 512)]), " \t\r\n"))
	for _, p := range []string{"<?xml", "<svg", "<html", "<!doctype", "<script", "<!--", "<body", "<head", "<iframe", "<?php"} {
		if strings.HasPrefix(t, p) {
			return false
		}
	}
	return true
}

func isUTF8(b []byte) bool { return utf8.Valid(b) }

// MatchExt memeriksa apakah isi (Kind terdeteksi) cocok dengan ekstensi yang diklaim (TC-F05-03).
func MatchExt(ext string, k Kind) bool {
	s, ok := allowed[ext]
	return ok && s.kind == k
}

// --- Inspeksi ZIP / OOXML / ODF (ATT-07) ---

// Batas anti zip bomb. ZIP TIDAK PERNAH diekstrak; hanya direktori pusatnya yang dibaca.
const (
	MaxZipEntries = 2000
	MaxZipRatio   = 100     // total tak terkompresi (dideklarasikan) / ukuran file
	MaxZipTotal   = 2 << 30 // 2 GiB total tak terkompresi dideklarasikan
)

var (
	ErrZipTooManyEntries = errors.New("zip: terlalu banyak entri")
	ErrZipRatio          = errors.New("zip: rasio kompresi mencurigakan")
	ErrZipInvalid        = errors.New("zip: struktur tidak valid")
	ErrZipMacro          = errors.New("zip: berisi makro")
)

// InspectZip memeriksa jumlah entri, rasio kompresi, dan (untuk OOXML/ODF) struktur & makro.
// Hanya membaca direktori pusat; tidak ada dekompresi.
func InspectZip(path, ext string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		return fmt.Errorf("%w: %v", ErrZipInvalid, err)
	}
	if len(zr.File) > MaxZipEntries {
		return ErrZipTooManyEntries
	}
	var total uint64
	names := map[string]*zip.File{}
	for _, e := range zr.File {
		total += e.UncompressedSize64
		names[e.Name] = e
		if strings.Contains(e.Name, "..") && (strings.HasPrefix(e.Name, "../") || strings.Contains(e.Name, "/../")) {
			return fmt.Errorf("%w: path mencurigakan", ErrZipInvalid) // zip-slip (tidak diekstrak, tetap ditolak)
		}
	}
	if total > MaxZipTotal || (st.Size() > 0 && total/uint64(st.Size()) > MaxZipRatio && total > 10*MiB) {
		return ErrZipRatio
	}
	has := func(n string) bool { _, ok := names[n]; return ok }
	switch ext {
	case "docx", "xlsx", "pptx":
		main := map[string]string{"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml"}[ext]
		if !has("[Content_Types].xml") || !has(main) {
			return fmt.Errorf("%w: bukan dokumen %s", ErrZipInvalid, ext)
		}
		for n := range names {
			ln := strings.ToLower(n)
			if strings.HasSuffix(ln, "vbaproject.bin") || strings.HasSuffix(ln, "vbadata.xml") {
				return ErrZipMacro
			}
		}
	case "odt", "ods":
		e, ok := names["mimetype"]
		if !ok {
			return fmt.Errorf("%w: bukan dokumen %s", ErrZipInvalid, ext)
		}
		rc, err := e.Open()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrZipInvalid, err)
		}
		b, _ := io.ReadAll(io.LimitReader(rc, 256))
		rc.Close()
		want := allowed[ext].mime
		if strings.TrimSpace(string(b)) != want {
			return fmt.Errorf("%w: mimetype ODF tidak cocok", ErrZipInvalid)
		}
		for n := range names {
			if strings.HasPrefix(n, "Basic/") || strings.HasPrefix(n, "Scripts/") {
				return ErrZipMacro
			}
		}
	}
	return nil
}

// IsImageExt: apakah ekstensi termasuk gambar yang diizinkan.
func IsImageExt(ext string) bool { return allowed[ext].kind.IsImage() }

// KindOfExt mengembalikan jenis isi yang diharapkan untuk ekstensi.
func KindOfExt(ext string) Kind { return allowed[ext].kind }
