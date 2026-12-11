import { useId } from "react";
import type { ReactNode, ButtonHTMLAttributes } from "react";
import { Check, CircleAlert, Circle, PauseCircle, XCircle, CircleDot, ArrowRightCircle, TriangleAlert, Search } from "lucide-react";

export function Button({ variant = "primary", className = "", ...p }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" }) {
  const base = "rounded-md px-5 py-2.5 font-semibold transition disabled:cursor-not-allowed disabled:opacity-60 disabled:shadow-none";
  const v = variant === "primary"
    ? "bg-primary text-on-primary border-2 border-primary shadow-[var(--shadow-raised)] active:shadow-[var(--shadow-pressed)]"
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

export function TextField({ label, value, onChange, type = "text", error, hint, autoComplete, required, disabled, inputMode, maxLength, name }: {
  label: string; value: string; onChange: (v: string) => void; type?: string; error?: string; hint?: string;
  autoComplete?: string; required?: boolean; disabled?: boolean; inputMode?: "numeric" | "text" | "email"; maxLength?: number; name?: string;
}) {
  const id = useId();
  const border = error ? "border-danger" : "border-line";
  const describedBy = error ? `${id}-err` : hint ? `${id}-hint` : undefined;
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}{required && <span aria-hidden className="text-danger"> *</span>}</label>
      <input id={id} name={name} type={type} value={value} onChange={(e) => onChange(e.target.value)} autoComplete={autoComplete}
        required={required} disabled={disabled} inputMode={inputMode} maxLength={maxLength}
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
