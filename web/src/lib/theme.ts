export const THEMES = ["light", "dark", "system"] as const;
export type Theme = (typeof THEMES)[number];
export const THEME_COOKIE = "theme";
export function parseTheme(v: string | undefined): Theme {
  return (THEMES as readonly string[]).includes(v ?? "") ? (v as Theme) : "system";
}

/** Menerapkan tema ke dokumen + cookie (bukan rahasia; dibaca server agar tanpa kedipan). Hanya di browser. */
export function applyTheme(t: Theme): void {
  document.documentElement.dataset.theme = t;
  document.cookie = `${THEME_COOKIE}=${t}; Path=/; Max-Age=31536000; SameSite=Lax; Secure`;
}
