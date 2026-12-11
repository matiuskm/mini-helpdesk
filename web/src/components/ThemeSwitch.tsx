"use client";
import { useState } from "react";
import { THEMES, THEME_COOKIE, type Theme } from "@/lib/theme";

export function ThemeSwitch({ current, labels, legend, onChange }: { current: Theme; labels: Record<Theme, string>; legend: string; onChange?: (t: Theme) => void }) {
  const [theme, setTheme] = useState<Theme>(current);
  function choose(t: Theme) {
    setTheme(t);
    document.documentElement.dataset.theme = t;
    // Cookie tema bukan rahasia; dibaca server agar tidak ada kedipan saat muat.
    document.cookie = `${THEME_COOKIE}=${t}; Path=/; Max-Age=31536000; SameSite=Lax; Secure`;
    onChange?.(t);
  }
  return (
    <fieldset className="flex items-center gap-1 rounded-lg border border-line p-1">
      <legend className="sr-only">{legend}</legend>
      {THEMES.map((t) => (
        <button key={t} type="button" aria-pressed={theme === t} onClick={() => choose(t)}
          className={`rounded-sm px-3 py-1 text-sm font-medium ${theme === t ? "bg-primary text-on-primary" : "text-fg hover:bg-sage-light"}`}>
          {labels[t]}
        </button>
      ))}
    </fieldset>
  );
}
