// Setiap kunci terjemahan literal yang dipakai di src/ harus ada di id.json dan en.json.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const msgs = { id: JSON.parse(readFileSync("messages/id.json", "utf8")), en: JSON.parse(readFileSync("messages/en.json", "utf8")) };
const has = (m: unknown, path: string) => path.split(".").reduce<unknown>((a, c) => (a && typeof a === "object" ? (a as Record<string, unknown>)[c] : undefined), m) !== undefined;

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : /\.tsx?$/.test(n) ? [p] : [];
  });
}

describe("pemakaian kunci i18n", () => {
  const used: { file: string; key: string }[] = [];
  for (const f of files("src")) {
    const src = readFileSync(f, "utf8");
    for (const m of src.matchAll(/const (\w+) = useTranslations\("([\w.]+)"\)/g)) {
      const [, v, ns] = m;
      for (const k of src.matchAll(new RegExp(`\\b${v}\\("([\\w.]+)"[,)]`, "g"))) used.push({ file: f, key: `${ns}.${k[1]}` });
    }
  }
  it("ada pemakaian yang terdeteksi", () => expect(used.length).toBeGreaterThan(100));
  it.each(["id", "en"] as const)("semua kunci ada di %s", (l) => {
    const missing = used.filter((u) => !has(msgs[l], u.key)).map((u) => `${u.file}: ${u.key}`);
    expect(missing).toEqual([]);
  });
});
