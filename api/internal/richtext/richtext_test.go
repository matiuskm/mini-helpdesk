package richtext

import (
	"strings"
	"testing"
)

func TestRenderNeutralisesMarkup(t *testing.T) {
	bad := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`[klik](javascript:alert(1))`,
		`[klik](data:text/html;base64,PHNjcmlwdD4=)`,
		`[klik](JaVaScRiPt:alert(1))`,
		`**<b onclick=x>**`,
	}
	for _, in := range bad {
		out := Render(in)
		for _, frag := range []string{"<script", "<img", "href=\"javascript", "href=\"data", "<b "} {
			if strings.Contains(strings.ToLower(out), frag) {
				t.Errorf("%q -> %q mengandung %q", in, out, frag)
			}
		}
	}
}

func TestRenderSubset(t *testing.T) {
	out := Render("**tebal** dan *miring* `kode`\n\n- satu\n- dua\n\n> kutip\n\n[docs](https://contoh.id/a?b=1&c=2)")
	for _, want := range []string{"<strong>tebal</strong>", "<em>miring</em>", "<code>kode</code>", "<ul><li>satu</li><li>dua</li></ul>",
		"<blockquote><p>kutip</p></blockquote>", `rel="noopener noreferrer"`, `href="https://contoh.id/a?b=1&amp;c=2"`} {
		if !strings.Contains(out, want) {
			t.Errorf("tidak ada %q di %q", want, out)
		}
	}
}
