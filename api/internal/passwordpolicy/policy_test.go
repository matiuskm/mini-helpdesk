package passwordpolicy

import "testing"

func TestCheck(t *testing.T) {
	cases := []struct {
		name, pw, email, user, want string
	}{
		{"terlalu pendek", "Abc!2345", "a@b.id", "A", ErrTooShort},
		{"pas 12 karakter lolos", "k7#Vq9!mZr2L", "a@b.id", "Budi", ""},
		{"terlalu panjang", "k7#Vq9!mZr2L" + string(make([]byte, 0)) + "k7#Vq9!mZr2Lk7#Vq9!mZr2Lk7#Vq9!mZr2Lk7#Vq9!mZr2Lk7#Vq9!mZr2L", "a@b.id", "Budi", ErrTooLong},
		{"umum", "password1234", "a@b.id", "Budi", ErrCommon},
		{"umum huruf besar", "PASSWORD1234", "a@b.id", "Budi", ErrCommon},
		{"memuat email", "budi.santoso-2026!x", "budi.santoso@kantor.id", "Siti", ErrContains},
		{"memuat nama", "xxSantosaxx-91!qq", "u@kantor.id", "Budi Santosa", ErrContains},
		{"berulang", "vvvvvvvvvvvvv", "u@kantor.id", "Budi", ErrRepetitive},
		{"pola periodik", "x9x9x9x9x9x9", "u@kantor.id", "Budi", ErrRepetitive},
		{"deret naik", "defghijklmno", "u@kantor.id", "Budi", ErrRepetitive},
		{"kuat", "Kopi-Hitam_Tanpa-Gula-7", "u@kantor.id", "Budi", ""},
	}
	for _, c := range cases {
		if got := Check(c.pw, c.email, c.user); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
