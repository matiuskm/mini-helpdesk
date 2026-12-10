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
