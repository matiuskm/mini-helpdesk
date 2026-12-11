import { describe, expect, it } from "vitest";
import { parseCsv, previewCsv } from "../src/lib/csv";
import { credentialsToCsv, csvCell, setPasswordLink } from "../src/lib/credentials";

describe("previewCsv", () => {
  it("membaca koma, BOM, dan baris kosong", () => {
    const p = previewCsv("﻿email,name,role\r\na@x.id,A,agent\r\n\r\nb@x.id,B,admin\r\n");
    expect(p.delimiter).toBe(","); expect(p.rowCount).toBe(2); expect(p.missing).toEqual([]);
  });
  it("mendeteksi titik koma", () => expect(previewCsv("email;name\na@x.id;A\n").delimiter).toBe(";"));
  it("kolom wajib hilang dan kolom asing", () => {
    const p = previewCsv("email,foo\na@x.id,1\n");
    expect(p.missing).toEqual(["name"]); expect(p.unknownColumns).toEqual(["foo"]);
  });
  it("email ganda dalam berkas (case-insensitive)", () => expect(previewCsv("email,name\nA@x.id,A\na@x.id,B\n").duplicates).toEqual(["a@x.id"]));
  it("batas 2000 baris", () => {
    const rows = Array.from({ length: 2001 }, (_, i) => `u${i}@x.id,N`).join("\n");
    expect(previewCsv(`email,name\n${rows}`).tooMany).toBe(true);
  });
  it("parseCsv menangani kutip dan newline dalam sel", () => {
    expect(parseCsv('a,"b ""q"", x"\n"l1\nl2",c', ",")).toEqual([["a", 'b "q", x'], ["l1\nl2", "c"]]);
  });
});

describe("kredensial", () => {
  it("link memakai fragment, bukan query", () => expect(setPasswordLink("https://h.id", "id", "a+b/c")).toBe("https://h.id/id/reset-password#token=a%2Bb%2Fc"));
  it("csvCell menetralkan formula dan mengutip", () => {
    expect(csvCell("=1+1")).toBe("'=1+1"); expect(csvCell("a,b")).toBe('"a,b"'); expect(csvCell("-x")).toBe("'-x");
  });
  it("credentialsToCsv", () => {
    const out = credentialsToCsv([{ email: "a@x.id", token: "T", expires_at: "2026-01-01T00:00:00Z" }], "https://h.id", "en");
    expect(out.split("\r\n")[0]).toBe("email,set_password_link,expires_at");
    expect(out).toContain("a@x.id,https://h.id/en/reset-password#token=T,2026-01-01T00:00:00Z");
  });
});
