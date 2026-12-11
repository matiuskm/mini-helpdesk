/** Normalisasi input kode 2FA: TOTP 6 digit (spasi/strip diabaikan) dan kode pemulihan (huruf kecil, tanpa spasi). */
export function normalizeTotp(v: string): string {
  return v.replace(/[\s-]/g, "");
}
export function normalizeRecoveryCode(v: string): string {
  return v.trim().toLowerCase().replace(/\s+/g, "");
}
/** Kunci rahasia dikelompokkan 4 karakter agar mudah diketik manual. */
export function groupSecret(s: string): string {
  return s.replace(/\s+/g, "").replace(/(.{4})/g, "$1 ").trim();
}
