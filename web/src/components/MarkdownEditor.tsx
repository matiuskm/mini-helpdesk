"use client";
import { useId, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Bold, Code, Italic, Link2, List, ListOrdered, Quote } from "lucide-react";
import { applyFormat, parseBlocks, type Inline } from "@/lib/md";

function Inl({ items }: { items: Inline[] }) {
  return <>{items.map((x, i) => {
    if (x.t === "a") return <a key={i} href={x.href} target="_blank" rel="noopener noreferrer">{x.v}</a>;
    if (x.t === "text") return <span key={i}>{x.v}</span>;
    if (x.t === "b") return <strong key={i}>{x.v}</strong>;
    if (x.t === "i") return <em key={i}>{x.v}</em>;
    return <code key={i}>{x.v}</code>;
  })}</>;
}

/** Pratinjau perkiraan dari markdown-subset sebagai elemen React (tanpa HTML mentah). */
export function MdPreview({ source }: { source: string }) {
  return (
    <div className="prose-hd">
      {parseBlocks(source).map((b, i) => {
        if (b.t === "p") return <p key={i} className="whitespace-pre-wrap"><Inl items={b.inl} /></p>;
        if (b.t === "ul") return <ul key={i}>{b.items.map((it, j) => <li key={j}><Inl items={it} /></li>)}</ul>;
        if (b.t === "ol") return <ol key={i}>{b.items.map((it, j) => <li key={j}><Inl items={it} /></li>)}</ol>;
        if (b.t === "quote") return <blockquote key={i}><Inl items={b.inl} /></blockquote>;
        return <pre key={i}><code>{b.v}</code></pre>;
      })}
    </div>
  );
}

const TOOLS = [["bold", Bold], ["italic", Italic], ["code", Code], ["link", Link2], ["ul", List], ["ol", ListOrdered], ["quote", Quote]] as const;

export function MarkdownEditor({ label, value, onChange, error, rows = 6, maxLength, required }: {
  label: string; value: string; onChange: (v: string) => void; error?: string; rows?: number; maxLength?: number; required?: boolean;
}) {
  const t = useTranslations("editor");
  const id = useId();
  const ref = useRef<HTMLTextAreaElement>(null);
  const [preview, setPreview] = useState(false);

  function fmt(kind: (typeof TOOLS)[number][0]) {
    const el = ref.current;
    if (!el) return;
    const r = applyFormat(value, el.selectionStart, el.selectionEnd, kind);
    onChange(r.text);
    requestAnimationFrame(() => { el.focus(); el.setSelectionRange(r.start, r.end); });
  }
  return (
    <div>
      <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
        <label htmlFor={id} className="text-sm font-medium">{label}{required && <span aria-hidden className="text-danger"> *</span>}</label>
        <div className="flex flex-wrap items-center gap-1" role="toolbar" aria-label={t("toolbar")}>
          {TOOLS.map(([k, Icon]) => (
            <button key={k} type="button" aria-label={t(k)} title={t(k)} disabled={preview} onClick={() => fmt(k)} className="rounded-md border border-line p-1.5 hover:bg-sage-light disabled:opacity-50"><Icon size={16} aria-hidden /></button>
          ))}
          <button type="button" aria-pressed={preview} onClick={() => setPreview(!preview)} className={`rounded-md border border-line px-2 py-1 text-sm font-medium ${preview ? "bg-primary text-on-primary" : "hover:bg-sage-light"}`}>{t("preview")}</button>
        </div>
      </div>
      {preview ? (
        <div className="layer-inset min-h-24 rounded-md border-2 border-line p-3" aria-live="polite">
          {value.trim() ? <MdPreview source={value} /> : <p className="text-sm text-muted">{t("previewEmpty")}</p>}
          <p className="mt-2 text-xs text-muted">{t("previewNote")}</p>
        </div>
      ) : (
        <textarea id={id} ref={ref} rows={rows} value={value} maxLength={maxLength} onChange={(e) => onChange(e.target.value)} aria-invalid={!!error}
          aria-describedby={error ? `${id}-err` : undefined} className={`layer-inset w-full rounded-md border-2 px-3 py-2 ${error ? "border-danger" : "border-line"}`} />
      )}
      {error && <p id={`${id}-err`} role="alert" className="mt-1 text-sm text-danger">{error}</p>}
    </div>
  );
}
