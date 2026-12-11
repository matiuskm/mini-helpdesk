// Package richtext mengubah subset Markdown (tebal, miring, daftar, kutipan, kode, tautan) menjadi
// HTML aman (FR-29, SEC-07). Pendekatan: SEMUA teks di-escape lalu hanya tag allowlist yang dihasilkan
// parser ini sendiri, sehingga HTML mentah dari pengguna (<script>, onerror=, dsb.) tidak pernah menjadi
// markup. Tautan hanya http/https/mailto; tautan eksternal diberi rel="noopener noreferrer".
// Tidak memakai dependensi pihak ketiga (DEPENDENCY_POLICY: seminimal mungkin).
package richtext

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// MaxLen adalah panjang maksimum sumber markdown (rune diukur kasar lewat byte).
const MaxLen = 20000

var (
	linkRe  = regexp.MustCompile(`^\[([^\]\n]{1,300})\]\(([^)\s]{1,1000})\)`)
	ulRe    = regexp.MustCompile(`^\s{0,3}[-*+]\s+(.*)$`)
	olRe    = regexp.MustCompile(`^\s{0,3}\d{1,9}[.)]\s+(.*)$`)
	fenceRe = regexp.MustCompile("^\\s{0,3}```")
)

// Render menghasilkan HTML aman dari sumber markdown.
func Render(src string) string {
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	return blocks(strings.Split(src, "\n"), 0)
}

func blocks(lines []string, depth int) string {
	var out strings.Builder
	var para []string
	flush := func() {
		if len(para) > 0 {
			parts := make([]string, len(para))
			for i, l := range para {
				parts[i] = inline(strings.TrimSpace(l), 0)
			}
			out.WriteString("<p>" + strings.Join(parts, "<br>") + "</p>")
			para = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		switch {
		case strings.TrimSpace(l) == "":
			flush()
		case fenceRe.MatchString(l):
			flush()
			var code []string
			i++
			for ; i < len(lines) && !fenceRe.MatchString(lines[i]); i++ {
				code = append(code, lines[i])
			}
			out.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>")
		case strings.HasPrefix(strings.TrimLeft(l, " "), ">") && depth < 3:
			flush()
			var q []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimLeft(lines[i], " "), ">"); i++ {
				t := strings.TrimLeft(lines[i], " ")[1:]
				q = append(q, strings.TrimPrefix(t, " "))
			}
			i--
			out.WriteString("<blockquote>" + blocks(q, depth+1) + "</blockquote>")
		case ulRe.MatchString(l) || olRe.MatchString(l):
			flush()
			ordered := olRe.MatchString(l)
			tag := "ul"
			re := ulRe
			if ordered {
				tag, re = "ol", olRe
			}
			out.WriteString("<" + tag + ">")
			for ; i < len(lines); i++ {
				m := re.FindStringSubmatch(lines[i])
				if m == nil {
					break
				}
				out.WriteString("<li>" + inline(strings.TrimSpace(m[1]), 0) + "</li>")
			}
			i--
			out.WriteString("</" + tag + ">")
		default:
			para = append(para, l)
		}
	}
	flush()
	return out.String()
}

// SafeURL mengembalikan true bila URL boleh dijadikan href.
func SafeURL(raw string) bool {
	for _, r := range raw {
		if r < 0x21 || r == 0x7f || r == '"' || r == '\'' || r == '<' || r == '>' || r == '`' {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != ""
	}
	return false
}

func inline(s string, depth int) string {
	var out strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		c := rs[i]
		rest := string(rs[i:])
		switch {
		case c == '`':
			if j := indexRune(rs, '`', i+1); j > i+1 {
				out.WriteString("<code>" + html.EscapeString(string(rs[i+1:j])) + "</code>")
				i = j + 1
				continue
			}
		case c == '[' && depth < 4:
			if m := linkRe.FindStringSubmatch(rest); m != nil {
				if SafeURL(m[2]) {
					out.WriteString(`<a href="` + html.EscapeString(m[2]) + `" rel="noopener noreferrer" target="_blank">` + inline(m[1], depth+1) + "</a>")
				} else {
					out.WriteString(html.EscapeString(m[1])) // tautan berbahaya: hanya teksnya
				}
				i += len([]rune(m[0]))
				continue
			}
		case c == '*' && i+1 < len(rs) && rs[i+1] == '*' && depth < 4:
			if j := indexStr(rs, "**", i+2); j > i+2 {
				out.WriteString("<strong>" + inline(string(rs[i+2:j]), depth+1) + "</strong>")
				i = j + 2
				continue
			}
		case (c == '*' || c == '_') && depth < 4:
			boundaryOK := c == '*' || i == 0 || !isWord(rs[i-1])
			if j := indexRune(rs, c, i+1); boundaryOK && j > i+1 && (c == '*' || j+1 >= len(rs) || !isWord(rs[j+1])) && !unicode.IsSpace(rs[i+1]) {
				out.WriteString("<em>" + inline(string(rs[i+1:j]), depth+1) + "</em>")
				i = j + 1
				continue
			}
		}
		out.WriteString(html.EscapeString(string(c)))
		i++
	}
	return out.String()
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func indexRune(rs []rune, c rune, from int) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == c {
			return i
		}
	}
	return -1
}

func indexStr(rs []rune, sub string, from int) int {
	t := []rune(sub)
	for i := from; i+len(t) <= len(rs); i++ {
		if string(rs[i:i+len(t)]) == sub {
			return i
		}
	}
	return -1
}
