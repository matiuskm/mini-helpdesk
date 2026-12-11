// Pratinjau markdown-subset di klien: menghasilkan AST (bukan HTML) sehingga tidak ada risiko injeksi.
// Hasil akhir yang tersimpan/ditampilkan tetap HTML sanitasi dari server.
export type Inline = { t: "text"; v: string } | { t: "b"; v: string } | { t: "i"; v: string } | { t: "code"; v: string } | { t: "a"; v: string; href: string };
export type Block =
  | { t: "p"; inl: Inline[] } | { t: "ul"; items: Inline[][] } | { t: "ol"; items: Inline[][] } | { t: "quote"; inl: Inline[] } | { t: "pre"; v: string };

export function safeHref(h: string): string | null {
  try { const u = new URL(h); return u.protocol === "http:" || u.protocol === "https:" || u.protocol === "mailto:" ? u.href : null; } catch { return null; }
}

export function parseInline(s: string): Inline[] {
  const out: Inline[] = [];
  const re = /\*\*(.+?)\*\*|\*(.+?)\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)/g;
  let last = 0, m: RegExpExecArray | null;
  while ((m = re.exec(s))) {
    if (m.index > last) out.push({ t: "text", v: s.slice(last, m.index) });
    if (m[1] !== undefined) out.push({ t: "b", v: m[1] });
    else if (m[2] !== undefined) out.push({ t: "i", v: m[2] });
    else if (m[3] !== undefined) out.push({ t: "code", v: m[3] });
    else {
      const href = safeHref(m[5]);
      out.push(href ? { t: "a", v: m[4], href } : { t: "text", v: m[0] });
    }
    last = re.lastIndex;
  }
  if (last < s.length) out.push({ t: "text", v: s.slice(last) });
  return out;
}

export function parseBlocks(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, "\n").split("\n");
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const l = lines[i];
    if (l.trim() === "") { i++; continue; }
    if (l.startsWith("```")) {
      const buf: string[] = []; i++;
      while (i < lines.length && !lines[i].startsWith("```")) buf.push(lines[i++]);
      i++; blocks.push({ t: "pre", v: buf.join("\n") }); continue;
    }
    if (/^\s*[-*] /.test(l) || /^\s*\d+\. /.test(l)) {
      const ordered = /^\s*\d+\. /.test(l);
      const re = ordered ? /^\s*\d+\. (.*)$/ : /^\s*[-*] (.*)$/;
      const items: Inline[][] = [];
      while (i < lines.length && re.test(lines[i])) items.push(parseInline(lines[i++].replace(re, "$1")));
      blocks.push(ordered ? { t: "ol", items } : { t: "ul", items }); continue;
    }
    if (l.startsWith("> ")) {
      const buf: string[] = [];
      while (i < lines.length && lines[i].startsWith("> ")) buf.push(lines[i++].slice(2));
      blocks.push({ t: "quote", inl: parseInline(buf.join(" ")) }); continue;
    }
    const buf: string[] = [];
    while (i < lines.length && lines[i].trim() !== "" && !lines[i].startsWith("```") && !/^\s*([-*]|\d+\.) /.test(lines[i]) && !lines[i].startsWith("> ")) buf.push(lines[i++]);
    blocks.push({ t: "p", inl: parseInline(buf.join("\n")) });
  }
  return blocks;
}

/** Sisipan toolbar: membungkus pilihan atau menyisipkan awalan baris. Mengembalikan teks baru + posisi seleksi. */
export function applyFormat(text: string, start: number, end: number, kind: "bold" | "italic" | "code" | "link" | "ul" | "ol" | "quote"): { text: string; start: number; end: number } {
  const sel = text.slice(start, end);
  const wrap = (a: string, b: string, ph: string) => {
    const mid = sel || ph;
    return { text: text.slice(0, start) + a + mid + b + text.slice(end), start: start + a.length, end: start + a.length + mid.length };
  };
  if (kind === "bold") return wrap("**", "**", "teks");
  if (kind === "italic") return wrap("*", "*", "teks");
  if (kind === "code") return wrap("`", "`", "kode");
  if (kind === "link") {
    const label = sel || "teks";
    const ins = `[${label}](https://)`;
    const s = start + label.length + 3;
    return { text: text.slice(0, start) + ins + text.slice(end), start: s, end: s + 8 };
  }
  const lineStart = text.lastIndexOf("\n", start - 1) + 1;
  const block = text.slice(lineStart, end);
  const prefixed = block.split("\n").map((ln, i) => (kind === "ul" ? "- " : kind === "ol" ? `${i + 1}. ` : "> ") + ln).join("\n");
  return { text: text.slice(0, lineStart) + prefixed + text.slice(end), start: lineStart, end: lineStart + prefixed.length };
}
