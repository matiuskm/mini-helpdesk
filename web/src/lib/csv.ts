// Pratinjau CSV di klien sebelum dikirim. Validasi otoritatif tetap di backend (dry_run); ini hanya umpan balik cepat.
export const IMPORT_MAX_ROWS = 2000;
export const IMPORT_MAX_BYTES = 1 << 20;
export const IMPORT_REQUIRED = ["email", "name"] as const;
export const IMPORT_OPTIONAL = ["role", "department", "manager_email", "location", "phone", "locale"] as const;

export type CsvPreview = {
  delimiter: "," | ";";
  headers: string[];
  missing: string[];
  rows: string[][]; // seluruh baris data (tanpa header, tanpa baris kosong)
  rowCount: number;
  tooMany: boolean;
  duplicates: string[]; // email ganda dalam berkas
  unknownColumns: string[];
};

/** Parser CSV RFC 4180 sederhana (kutip ganda, kutip di-escape, newline dalam kutipan). */
export function parseCsv(text: string, delimiter: string): string[][] {
  const out: string[][] = [];
  let row: string[] = [], cell = "", q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) {
      if (c === '"') { if (text[i + 1] === '"') { cell += '"'; i++; } else q = false; }
      else cell += c;
    } else if (c === '"') q = true;
    else if (c === delimiter) { row.push(cell); cell = ""; }
    else if (c === "\n" || c === "\r") {
      if (c === "\r" && text[i + 1] === "\n") i++;
      row.push(cell); cell = "";
      out.push(row); row = [];
    } else cell += c;
  }
  if (cell !== "" || row.length > 0) { row.push(cell); out.push(row); }
  return out;
}

export function previewCsv(raw: string): CsvPreview {
  const text = raw.replace(/^﻿/, "");
  const firstLine = text.split(/\r?\n/, 1)[0] ?? "";
  const delimiter: "," | ";" = (firstLine.match(/;/g)?.length ?? 0) > (firstLine.match(/,/g)?.length ?? 0) ? ";" : ",";
  const all = parseCsv(text, delimiter);
  const headers = (all[0] ?? []).map((h) => h.trim().toLowerCase());
  const rows = all.slice(1).filter((r) => !(r.length === 1 && r[0].trim() === ""));
  const missing = IMPORT_REQUIRED.filter((c) => !headers.includes(c));
  const known = new Set<string>([...IMPORT_REQUIRED, ...IMPORT_OPTIONAL]);
  const unknownColumns = headers.filter((h) => h && !known.has(h));
  const ei = headers.indexOf("email");
  const seen = new Set<string>(), dup = new Set<string>();
  if (ei >= 0) for (const r of rows) {
    const e = (r[ei] ?? "").trim().toLowerCase();
    if (!e) continue;
    if (seen.has(e)) dup.add(e); else seen.add(e);
  }
  return { delimiter, headers, missing, rows, rowCount: rows.length, tooMany: rows.length > IMPORT_MAX_ROWS, duplicates: [...dup], unknownColumns };
}

/** Jumlah baris yang mengisi kolom role (untuk akun yang sudah ada, ini MENGUBAH role; kosong = tidak diubah). */
export function rowsSettingRole(p: CsvPreview): number {
  const i = p.headers.indexOf("role");
  return i < 0 ? 0 : p.rows.filter((r) => (r[i] ?? "").trim() !== "").length;
}
