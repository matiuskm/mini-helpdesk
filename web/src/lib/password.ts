// Validasi sisi klien untuk umpan balik cepat. Aturan lengkap (daftar umum, riwayat, identitas) ditegakkan backend.
export const PASSWORD_MIN = 12;
export const PASSWORD_MAX = 64;

/** Mengembalikan kunci galat (namespace fieldErrors) atau null bila lolos. */
export function checkNewPassword(pw: string, confirm: string): "password_too_short" | "password_too_long" | "mismatch" | null {
  const len = [...pw].length;
  if (len < PASSWORD_MIN) return "password_too_short";
  if (len > PASSWORD_MAX) return "password_too_long";
  if (pw !== confirm) return "mismatch";
  return null;
}
