"use client";
import { useEffect, useState } from "react";
import { THEMES, applyTheme, type Theme } from "@/lib/theme";

/** Pilihan tema. Dengan `onChange` (AuthProvider) state dipegang pemanggil; tanpa itu (halaman design) cukup terapkan ke dokumen. */
export function ThemeSwitch({ current, labels, legend, onChange }: { current: Theme; labels: Record<Theme, string>; legend: string; onChange?: (t: Theme) => void }) {
  const [theme, setTheme] = useState<Theme>(current);
  useEffect(() => setTheme(current), [current]);
  function choose(t: Theme) {
    setTheme(t);
    if (onChange) onChange(t); else applyTheme(t);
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
