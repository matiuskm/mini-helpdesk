"use client";
import { useEffect, useId, useRef } from "react";
import type { ReactNode, ButtonHTMLAttributes } from "react";
import { Check, CircleAlert, Circle, PauseCircle, XCircle, CircleDot, ArrowRightCircle, TriangleAlert, Search } from "lucide-react";

export function Button({ variant = "primary", className = "", ...p }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "danger" }) {
  const base = "rounded-md px-5 py-2.5 font-semibold transition disabled:cursor-not-allowed disabled:opacity-60 disabled:shadow-none";
  const v = variant === "primary"
    ? "bg-primary text-on-primary border-2 border-primary shadow-[var(--shadow-raised)] active:shadow-[var(--shadow-pressed)]"
    : variant === "danger"
      ? "bg-transparent text-danger border-2 border-danger hover:bg-pink"
      : "bg-transparent text-primary border-2 border-primary hover:bg-sage-light";
  return <button className={`${base} ${v} ${className}`} {...p} />;
}

export function Field({ id, label, hint, state, defaultValue }: { id: string; label: string; hint?: string; state?: "valid" | "invalid"; defaultValue?: string }) {
  const border = state === "invalid" ? "border-danger" : state === "valid" ? "border-success" : "border-line";
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}</label>
      <input id={id} type="email" defaultValue={defaultValue} aria-invalid={state === "invalid"} aria-describedby={hint ? `${id}-hint` : undefined}
        className={`layer-inset w-full rounded-md border-2 px-3 py-2 ${border}`} />
      {hint && (
        <p id={`${id}-hint`} className={`mt-1 flex items-center gap-1 text-sm ${state === "invalid" ? "text-danger" : "text-success"}`}>
          {state === "invalid" ? <CircleAlert size={16} aria-hidden /> : <Check size={16} aria-hidden />}{hint}
        </p>
      )}
    </div>
  );
}

const STATUS = {
  new: { cls: "bg-cream border-primary", Icon: Circle },
  open: { cls: "bg-sage-light border-sage", Icon: ArrowRightCircle },
  inProgress: { cls: "bg-sage-light border-sage", Icon: CircleDot },
  pending: { cls: "bg-peach border-line", Icon: PauseCircle },
  resolved: { cls: "bg-primary text-on-primary border-primary", Icon: Check },
  closed: { cls: "bg-primary text-on-primary border-primary", Icon: Check },
  cancelled: { cls: "bg-inset border-line", Icon: XCircle },
} as const;
export type StatusKey = keyof typeof STATUS;

export function StatusBadge({ status, label }: { status: StatusKey; label: string }) {
  const { cls, Icon } = STATUS[status];
  return <span className={`inline-flex items-center gap-1 rounded-xl border px-3 py-0.5 text-sm font-semibold ${cls}`}><Icon size={14} aria-hidden />{label}</span>;
}

const PRIO = { p1: "bg-pink border-danger", p2: "bg-peach border-line", p3: "bg-cream border-line", p4: "bg-sage-light border-sage" } as const;
export type PriorityKey = keyof typeof PRIO;
export function PriorityBadge({ priority, label }: { priority: PriorityKey; label: string }) {
  return <span className={`inline-flex items-center gap-1 rounded-xl border px-3 py-0.5 text-sm font-semibold ${PRIO[priority]}`}>{priority === "p1" && <TriangleAlert size={14} aria-hidden />}{label}</span>;
}

export function Alert({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div role="status" className="layer-raised flex gap-3 rounded-lg border-l-4 border-warning p-4">
      <TriangleAlert className="mt-0.5 shrink-0 text-warning" aria-hidden />
      <div><p className="font-semibold">{title}</p><p className="text-sm text-muted">{children}</p></div>
    </div>
  );
}

export function Progress({ value, label }: { value: number; label: string }) {
  return (
    <div>
      <div className="mb-1 flex justify-between text-sm"><span>{label}</span><span>{value}%</span></div>
      <div role="progressbar" aria-label={label} aria-valuenow={value} aria-valuemin={0} aria-valuemax={100} className="layer-inset h-3 overflow-hidden rounded-xl">
        <div className="h-full rounded-xl bg-primary" style={{ width: `${value}%` }} />
      </div>
    </div>
  );
}

export function EmptyState({ title, body, action }: { title: string; body: string; action: string }) {
  return (
    <div className="layer-raised flex flex-col items-center gap-2 rounded-xl p-8 text-center">
      <Search size={40} className="text-primary" aria-hidden />
      <h3 className="text-lg font-semibold">{title}</h3>
      <p className="text-sm text-muted">{body}</p>
      <Button>{action}</Button>
    </div>
  );
}

export function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-h`} className="mt-10">
      <h2 id={`${id}-h`} className="mb-4 border-b-2 border-line pb-1 uppercase tracking-wide">{title}</h2>
      {children}
    </section>
  );
}

/* ---------- P-01: kontrol formulir umum ---------- */

export function TextField({ label, value, onChange, type = "text", error, hint, autoComplete, required, disabled, inputMode, maxLength, name, list }: {
  label: string; value: string; onChange: (v: string) => void; type?: string; error?: string; hint?: string;
  autoComplete?: string; required?: boolean; disabled?: boolean; inputMode?: "numeric" | "text" | "email"; maxLength?: number; name?: string; list?: string;
}) {
  const id = useId();
  const border = error ? "border-danger" : "border-line";
  const describedBy = error ? `${id}-err` : hint ? `${id}-hint` : undefined;
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}{required && <span aria-hidden className="text-danger"> *</span>}</label>
      <input id={id} name={name} type={type} value={value} onChange={(e) => onChange(e.target.value)} autoComplete={autoComplete}
        required={required} disabled={disabled} inputMode={inputMode} maxLength={maxLength} list={list}
        aria-invalid={!!error} aria-describedby={describedBy}
        className={`layer-inset w-full rounded-md border-2 px-3 py-2 disabled:opacity-60 ${border}`} />
      {error ? (
        <p id={`${id}-err`} role="alert" className="mt-1 flex items-center gap-1 text-sm text-danger"><CircleAlert size={16} aria-hidden />{error}</p>
      ) : hint ? (
        <p id={`${id}-hint`} className="mt-1 text-sm text-muted">{hint}</p>
      ) : null}
    </div>
  );
}

export function SelectField({ label, value, onChange, options, error, disabled }: {
  label: string; value: string; onChange: (v: string) => void; options: { value: string; label: string }[]; error?: string; disabled?: boolean;
}) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}</label>
      <select id={id} value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled} aria-invalid={!!error}
        className={`layer-inset w-full rounded-md border-2 px-3 py-2 ${error ? "border-danger" : "border-line"}`}>
        {options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
      </select>
      {error && <p role="alert" className="mt-1 flex items-center gap-1 text-sm text-danger"><CircleAlert size={16} aria-hidden />{error}</p>}
    </div>
  );
}

export function Notice({ kind = "error", children }: { kind?: "error" | "success" | "info"; children: ReactNode }) {
  const cls = kind === "error" ? "border-danger" : kind === "success" ? "border-success" : "border-warning";
  const Icon = kind === "success" ? Check : kind === "error" ? CircleAlert : TriangleAlert;
  const color = kind === "error" ? "text-danger" : kind === "success" ? "text-success" : "text-warning";
  return (
    <div role={kind === "error" ? "alert" : "status"} className={`layer-raised flex items-start gap-2 rounded-lg border-l-4 p-3 text-sm ${cls}`}>
      <Icon size={18} className={`mt-0.5 shrink-0 ${color}`} aria-hidden /><div>{children}</div>
    </div>
  );
}

export function Card({ title, children, actions }: { title?: string; children: ReactNode; actions?: ReactNode }) {
  return (
    <section className="layer-raised rounded-xl p-5">
      {(title || actions) && (
        <div className="mb-4 flex items-center justify-between gap-3">
          {title && <h2 className="text-xl font-semibold">{title}</h2>}
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}

export function Spinner({ label }: { label: string }) {
  return <p role="status" className="skeleton inline-block px-4 py-2 text-sm text-fg">{label}</p>;
}

/* ---------- P-01: dialog, paginasi, tabel, checkbox ---------- */

/** Dialog modal native (fokus terkurung, Esc menutup). Isi hanya dirender saat terbuka sehingga state form selalu segar. */
export function Modal({ open, title, onClose, children, wide }: { open: boolean; title: string; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);
  return (
    <dialog ref={ref} aria-labelledby={`${id}-t`} onClose={onClose}
      className={`layer-popover m-auto max-h-[92dvh] ${wide ? "w-[min(94vw,56rem)]" : "w-[min(94vw,34rem)]"} overflow-auto rounded-xl border border-line p-0 text-fg backdrop:bg-black/50`}>
      {open && (
        <div className="p-5">
          <h2 id={`${id}-t`} className="mb-4 text-xl font-semibold">{title}</h2>
          {children}
        </div>
      )}
    </dialog>
  );
}

export function ConfirmDialog({ open, title, body, confirmLabel, cancelLabel, busy, onConfirm, onCancel, danger = true }: {
  open: boolean; title: string; body: string; confirmLabel: string; cancelLabel: string; busy?: boolean;
  onConfirm: () => void; onCancel: () => void; danger?: boolean;
}) {
  return (
    <Modal open={open} title={title} onClose={onCancel}>
      <p className="mb-5 text-sm">{body}</p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="secondary" type="button" onClick={onCancel} disabled={busy}>{cancelLabel}</Button>
        <Button variant={danger ? "danger" : "primary"} type="button" onClick={onConfirm} disabled={busy}>{confirmLabel}</Button>
      </div>
    </Modal>
  );
}

export function Checkbox({ label, checked, onChange, hint, disabled }: { label: string; checked: boolean; onChange: (v: boolean) => void; hint?: string; disabled?: boolean }) {
  const id = useId();
  return (
    <div className="flex items-start gap-2">
      <input id={id} type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)}
        aria-describedby={hint ? `${id}-h` : undefined} className="mt-1 size-5 accent-[var(--primary)]" />
      <label htmlFor={id} className="text-sm">
        <span className="font-medium">{label}</span>
        {hint && <span id={`${id}-h`} className="block text-muted">{hint}</span>}
      </label>
    </div>
  );
}

export function Pagination({ page, perPage, total, onPage, labels }: {
  page: number; perPage: number; total: number; onPage: (p: number) => void;
  labels: { prev: string; next: string; status: string; total: string };
}) {
  const pages = Math.max(1, Math.ceil(total / perPage));
  return (
    <nav aria-label={labels.status} className="mt-4 flex flex-wrap items-center justify-between gap-3 text-sm">
      <span className="text-muted">{labels.total}</span>
      <div className="flex items-center gap-2">
        <Button variant="secondary" type="button" className="px-3! py-1.5!" disabled={page <= 1} onClick={() => onPage(page - 1)}>{labels.prev}</Button>
        <span aria-live="polite">{labels.status}</span>
        <Button variant="secondary" type="button" className="px-3! py-1.5!" disabled={page >= pages} onClick={() => onPage(page + 1)}>{labels.next}</Button>
      </div>
    </nav>
  );
}

/** Pembungkus tabel responsif: gulir horizontal di layar sempit, caption untuk pembaca layar. */
export function DataTable({ caption, children }: { caption: string; children: ReactNode }) {
  return (
    <div className="layer-raised overflow-x-auto rounded-xl">
      <table className="w-full min-w-[40rem] border-collapse text-left text-sm">
        <caption className="sr-only">{caption}</caption>
        {children}
      </table>
    </div>
  );
}
export const th = "border-b-2 border-line px-3 py-2 font-semibold whitespace-nowrap";
export const td = "border-b border-line/40 px-3 py-2 align-top";

export function Tag({ children, tone = "neutral" }: { children: ReactNode; tone?: "neutral" | "ok" | "warn" | "bad" }) {
  const cls = tone === "ok" ? "bg-sage-light border-sage" : tone === "warn" ? "bg-peach border-line" : tone === "bad" ? "bg-pink border-danger" : "bg-inset border-line";
  return <span className={`inline-flex items-center rounded-xl border px-2 py-0.5 text-xs font-semibold ${cls}`}>{children}</span>;
}

export function PageTitle({ title, lead, actions }: { title: string; lead?: string; actions?: ReactNode }) {
  return (
    <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
      <div><h1>{title}</h1>{lead && <p className="mt-1 text-muted">{lead}</p>}</div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  );
}
