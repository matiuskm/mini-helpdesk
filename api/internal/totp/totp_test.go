package totp

import (
	"testing"
	"time"
)

// Vektor uji RFC 6238 Appendix B (SHA-1, rahasia ASCII "12345678901234567890"), 8 digit di RFC;
// kita memakai 6 digit sehingga yang dibandingkan adalah 6 digit terakhir.
func TestRFC6238Vectors(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	cases := map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	}
	for ts, want := range cases {
		got, err := Code(secret, ts/Period)
		if err != nil || got != want {
			t.Errorf("t=%d got %q err=%v want %q", ts, got, err, want)
		}
	}
}

func TestVerifySkewAndReplay(t *testing.T) {
	secret, err := NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	cur := now.Unix() / Period
	code, _ := Code(secret, cur)

	step, ok := Verify(secret, code, now, 0)
	if !ok || step != cur {
		t.Fatalf("kode valid ditolak: step=%d ok=%v", step, ok)
	}
	if _, ok := Verify(secret, code, now, step); ok {
		t.Error("replay kode yang sama harus ditolak")
	}
	prev, _ := Code(secret, cur-1)
	if _, ok := Verify(secret, prev, now, 0); !ok {
		t.Error("toleransi -1 langkah harus diterima")
	}
	old, _ := Code(secret, cur-3)
	if _, ok := Verify(secret, old, now, 0); ok {
		t.Error("kode 3 langkah lalu harus ditolak")
	}
	if _, ok := Verify(secret, "12345", now, 0); ok {
		t.Error("panjang salah harus ditolak")
	}
}
