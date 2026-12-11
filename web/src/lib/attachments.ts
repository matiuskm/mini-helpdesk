// Validasi lampiran sisi klien: HANYA kenyamanan (umpan balik cepat). Server otoritatif (ekstensi + magic bytes + ClamAV). PRD 8.2.
export type AttachLimits = { max_file_bytes: number; max_files_per_reply: number; max_reply_bytes: number; max_ticket_bytes: number; daily_quota_bytes: number; max_name_len: number };
export type Quota = { limit_bytes: number; used_bytes: number; remaining_bytes: number };
/** Default PRD 8.2; diganti nilai nyata dari GET /api/attachments/quota bila tersedia. */
export const DEFAULT_LIMITS: AttachLimits = { max_file_bytes: 10 * 1024 * 1024, max_files_per_reply: 5, max_reply_bytes: 25 * 1024 * 1024, max_ticket_bytes: 100 * 1024 * 1024, daily_quota_bytes: 200 * 1024 * 1024, max_name_len: 150 };
export const ALLOWED_EXT = ["png", "jpg", "jpeg", "webp", "gif", "pdf", "txt", "log", "csv", "docx", "xlsx", "pptx", "odt", "ods", "zip"];
export const DENIED_EXT = ["exe", "msi", "bat", "cmd", "ps1", "sh", "js", "vbs", "jar", "apk", "dll", "scr", "html", "htm", "svg", "xml", "docm", "xlsm", "pptm"];

export type AttachProblem = "empty" | "too_big" | "type" | "no_ext" | "double_ext" | "name_long" | "too_many" | "total_big" | "quota";
export function extOf(name: string): string { const i = name.lastIndexOf("."); return i < 0 ? "" : name.slice(i + 1).toLowerCase(); }

export function validateFile(f: { name: string; size: number }, limits: AttachLimits = DEFAULT_LIMITS): AttachProblem | null {
  if (f.size <= 0) return "empty";
  if (f.name.length > limits.max_name_len) return "name_long";
  const parts = f.name.split(".");
  const ext = extOf(f.name);
  if (parts.length < 2 || !ext) return "no_ext";
  // Ekstensi ganda: bagian sebelum ekstensi terakhir berupa ekstensi berbahaya (mis. laporan.pdf.exe).
  if (parts.length > 2 && DENIED_EXT.includes(ext)) return "type";
  if (parts.slice(1, -1).some((p) => DENIED_EXT.includes(p.toLowerCase()))) return "double_ext";
  if (!ALLOWED_EXT.includes(ext) || DENIED_EXT.includes(ext)) return "type";
  if (f.size > limits.max_file_bytes) return "too_big";
  return null;
}

/** Memvalidasi daftar berkas yang dikirim bersama (jumlah, total balasan, sisa kuota harian). */
export function validateBatch(files: { name: string; size: number }[], existing = 0, limits: AttachLimits = DEFAULT_LIMITS, quota?: Quota | null): { perFile: (AttachProblem | null)[]; global: AttachProblem | null } {
  const perFile = files.map((f) => validateFile(f, limits));
  const total = files.reduce((a, f) => a + f.size, 0);
  let global: AttachProblem | null = null;
  if (files.length + existing > limits.max_files_per_reply) global = "too_many";
  else if (total > limits.max_reply_bytes) global = "total_big";
  else if (quota && total > quota.remaining_bytes) global = "quota";
  return { perFile, global };
}
export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

// Formulir pengaturan admin: bidang byte ditampilkan dalam MiB; jumlah/nama dalam satuan aslinya.
const MB = 1024 * 1024;
export const LIMIT_FIELDS: { key: keyof AttachLimits; unit: "mb" | "n" }[] = [
  { key: "max_file_bytes", unit: "mb" }, { key: "max_files_per_reply", unit: "n" }, { key: "max_reply_bytes", unit: "mb" },
  { key: "max_ticket_bytes", unit: "mb" }, { key: "daily_quota_bytes", unit: "mb" }, { key: "max_name_len", unit: "n" },
];
export const toLimitsForm = (l: AttachLimits): Record<string, string> => Object.fromEntries(LIMIT_FIELDS.map((f) => [f.key, String(f.unit === "mb" ? Math.round(l[f.key] / MB) : l[f.key])]));
export const fromLimitsForm = (v: Record<string, string>): AttachLimits => Object.fromEntries(LIMIT_FIELDS.map((f) => [f.key, Number(v[f.key]) * (f.unit === "mb" ? MB : 1)])) as unknown as AttachLimits;
