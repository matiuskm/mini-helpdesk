package attachments

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeName membersihkan nama file asli dari klien HANYA untuk tampilan (ATT-02):
// buang komponen path (/ dan \), karakter kontrol, karakter format Unicode (bidi, zero-width),
// spasi/titik di ujung, lalu potong ke maxLen karakter dengan mempertahankan ekstensi.
// Penyimpanan di disk tidak pernah memakai nama ini.
func NormalizeName(raw string, maxLen int) string {
	s := strings.ReplaceAll(raw, `\`, "/")
	// Buang karakter kontrol & format DULU agar trik bidi/NUL tidak menyembunyikan "/" atau ekstensi.
	s = strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError, unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r):
			return -1
		}
		return r
	}, s)
	s = strings.ReplaceAll(s, `\`, "/")
	s = path.Base(s)
	if s == "." || s == "/" || s == ".." {
		s = ""
	}
	s = strings.Trim(s, " .")
	if maxLen < 1 {
		maxLen = Defaults.MaxNameLen
	}
	if utf8.RuneCountInString(s) > maxLen {
		ext := path.Ext(s)
		if utf8.RuneCountInString(ext) >= maxLen {
			ext = ""
		}
		stem := []rune(strings.TrimSuffix(s, ext))
		s = string(stem[:maxLen-utf8.RuneCountInString(ext)]) + ext
	}
	return s
}

// extOf mengembalikan ekstensi huruf kecil tanpa titik ("" bila tidak ada atau nama hanya ".xyz").
func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// knownExt: ekstensi yang dikenal (diizinkan maupun berbahaya). Segmen tengah nama yang cocok
// dengan salah satunya dianggap ekstensi ganda (`laporan.exe.pdf`, `a.pdf.txt`) dan ditolak.
var knownExt = func() map[string]bool {
	m := map[string]bool{}
	for e := range allowed {
		m[e] = true
	}
	for _, e := range strings.Fields(`exe msi bat cmd ps1 sh js vbs jar apk dll scr com pif hta lnk cpl reg msc
		html htm xhtml svg svgz xml xsl xslt php phtml asp aspx jsp py rb pl wsf vbe jse docm xlsm pptm dotm xlsb
		gz tgz rar 7z tar iso dmg bin elf so app deb rpm swf`) {
		m[e] = true
	}
	return m
}()

// ErrName memetakan alasan penolakan nama ke kode galat stabil.
type ErrName string

const (
	NameOK         ErrName = ""
	NameNoExt      ErrName = "attachment.no_extension"
	NameNotAllowed ErrName = "attachment.type_not_allowed"
	NameDoubleExt  ErrName = "attachment.double_extension"
	NameInvalid    ErrName = "attachment.name_invalid"
)

// CheckName memvalidasi nama yang SUDAH dinormalisasi: harus punya ekstensi allowlist dan tidak
// boleh ekstensi ganda. Mengembalikan ekstensi (huruf kecil).
func CheckName(name string) (ext string, why ErrName) {
	if name == "" {
		return "", NameInvalid
	}
	ext = extOf(name)
	if ext == "" {
		return "", NameNoExt
	}
	if _, ok := allowed[ext]; !ok {
		return ext, NameNotAllowed
	}
	parts := strings.Split(name, ".")
	for _, seg := range parts[1 : len(parts)-1] {
		if knownExt[strings.ToLower(strings.TrimSpace(seg))] {
			return ext, NameDoubleExt
		}
	}
	return ext, NameOK
}
