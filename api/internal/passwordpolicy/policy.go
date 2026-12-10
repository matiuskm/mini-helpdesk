// Package passwordpolicy menegakkan kebijakan password FR-02:
// 12–64 karakter, bukan password umum/bocor (daftar lokal, tanpa layanan pihak ketiga),
// tidak memuat bagian email, dan bukan pola sepele.
package passwordpolicy

import (
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	MinLength = 12
	MaxLength = 64 // bcrypt memotong di 72 byte; 64 karakter aman untuk UTF-8 sehari-hari
)

// Kode galat yang dikirim ke frontend (frontend menerjemahkan lewat i18n, I-02).
const (
	ErrTooShort   = "password.too_short"
	ErrTooLong    = "password.too_long"
	ErrCommon     = "password.common"
	ErrContains   = "password.contains_identity"
	ErrRepetitive = "password.repetitive"
)

//go:embed common.txt
var commonRaw string

var (
	once   sync.Once
	common map[string]struct{}
)

func load() {
	common = make(map[string]struct{}, 2048)
	for _, line := range strings.Split(commonRaw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			common[line] = struct{}{}
		}
	}
}

// Check mengembalikan kode galat pertama yang dilanggar, atau "" bila password lolos.
// email dan name dipakai untuk menolak password yang memuat identitas pengguna.
func Check(password, email, name string) string {
	n := utf8.RuneCountInString(password)
	if n < MinLength {
		return ErrTooShort
	}
	if n > MaxLength || len(password) > 72 {
		return ErrTooLong
	}
	once.Do(load)
	lower := strings.ToLower(password)
	if _, ok := common[lower]; ok {
		return ErrCommon
	}
	if repetitive(lower) {
		return ErrRepetitive
	}
	if local, _, ok := strings.Cut(strings.ToLower(email), "@"); ok && len(local) >= 4 && strings.Contains(lower, local) {
		return ErrContains
	}
	for _, part := range strings.Fields(strings.ToLower(name)) {
		if len(part) >= 4 && strings.Contains(lower, part) {
			return ErrContains
		}
	}
	return ""
}

// repetitive menolak "aaaaaaaaaaaa", "abababababab", "123412341234", dan deret berurutan "abcdefghijkl".
func repetitive(s string) bool {
	r := []rune(s)
	same := true
	for _, c := range r {
		if c != r[0] {
			same = false
			break
		}
	}
	if same {
		return true
	}
	for period := 2; period <= len(r)/2; period++ {
		if len(r)%period != 0 {
			continue
		}
		ok := true
		for i := period; i < len(r); i++ {
			if r[i] != r[i-period] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	asc, desc := true, true
	for i := 1; i < len(r); i++ {
		if r[i] != r[i-1]+1 {
			asc = false
		}
		if r[i] != r[i-1]-1 {
			desc = false
		}
	}
	return asc || desc
}
