// TC-F16-02: kontras teks >= 4.5:1 dan batas kontrol >= 3:1 di kedua tema (WCAG 2.2 AA)
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync("src/app/globals.css", "utf8");

function block(selector: string): Record<string, string> {
  const start = css.indexOf(selector + " {");
  if (start < 0) throw new Error("blok tidak ditemukan: " + selector);
  const body = css.slice(css.indexOf("{", start) + 1, css.indexOf("}", start));
  const out: Record<string, string> = {};
  for (const m of body.matchAll(/--([\w-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) out[m[1]] = m[2];
  return out;
}
function lum(hex: string) {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}
function ratio(a: string, b: string) {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

const themes: Record<string, Record<string, string>> = {
  light: block(':root[data-theme="light"]'),
  dark: block(':root[data-theme="dark"]'),
};

describe.each(Object.entries(themes))("tema %s", (_name, t) => {
  const text: [string, string][] = [
    ["text", "bg"], ["text", "surface"], ["text-muted", "bg"], ["text-muted", "surface"],
    ["on-primary", "primary"], ["danger", "surface"], ["success", "surface"], ["warning", "surface"],
    ["text", "sage-light"], ["text", "peach"], ["text", "pink"], ["text", "cream"], ["text", "surface-inset"],
  ];
  it.each(text)("teks %s di atas %s >= 4.5", (fg, bg) => {
    expect(t[fg], `token ${fg}`).toBeTruthy();
    expect(ratio(t[fg], t[bg])).toBeGreaterThanOrEqual(4.5);
  });
  const ui: [string, string][] = [["border", "bg"], ["border", "surface"], ["border", "surface-inset"], ["ring", "bg"], ["primary", "bg"]];
  it.each(ui)("komponen UI %s terhadap %s >= 3", (fg, bg) => {
    expect(ratio(t[fg], t[bg])).toBeGreaterThanOrEqual(3);
  });
});
