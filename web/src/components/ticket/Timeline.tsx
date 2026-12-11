"use client";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { History, Lock, MessageSquare, Pencil } from "lucide-react";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDateTime, messageFor } from "@/lib/format";
import { editSecondsLeft, formatCountdown, eventKey, mergeTimeline, type Comment, type TimelineEvent } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { AttachmentItems } from "../AttachmentList";
import type { Attachment } from "@/lib/attachApi";
import { MarkdownEditor } from "../MarkdownEditor";
import { SafeHtml } from "../SafeHtml";
import { Button, Modal, Notice, Tag, TextField } from "../ui";

function Countdown({ createdAt, minutes, onExpire }: { createdAt: string; minutes: number; onExpire: () => void }) {
  const [left, setLeft] = useState(() => editSecondsLeft(createdAt, minutes));
  useEffect(() => {
    const h = setInterval(() => { const s = editSecondsLeft(createdAt, minutes); setLeft(s); if (s <= 0) { clearInterval(h); onExpire(); } }, 1000);
    return () => clearInterval(h);
  }, [createdAt, minutes, onExpire]);
  const t = useTranslations("ticketDetail");
  return <span className="text-xs text-muted" role="timer" aria-label={t("editLeft", { time: formatCountdown(left) })}>{t("editLeft", { time: formatCountdown(left) })}</span>;
}

function EditModal({ c, open, onClose, onSaved }: { c: Comment; open: boolean; onClose: () => void; onSaved: () => void }) {
  const t = useTranslations("ticketDetail");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const [body, setBody] = useState(c.body);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => { if (open) { setBody(c.body); setErr(""); } }, [open, c.body]);
  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setErr("");
    try { await api(`/api/comments/${c.id}`, { method: "PATCH", body: { body } }); onSaved(); onClose(); }
    catch (x) { setErr(messageFor(x, te)); } finally { setBusy(false); }
  }
  return (
    <Modal open={open} title={t("editComment")} onClose={onClose} wide>
      <form onSubmit={save} className="space-y-4">
        <MarkdownEditor label={t("reply")} value={body} onChange={setBody} />
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={onClose}>{tc("cancel")}</Button><Button type="submit" disabled={busy || !body.trim()}>{tc("save")}</Button></div>
      </form>
    </Modal>
  );
}

function RevisionsModal({ id, open, onClose }: { id: string; open: boolean; onClose: () => void }) {
  const t = useTranslations("ticketDetail");
  const te = useTranslations("errors");
  const tc = useTranslations("common");
  const { locale } = useParams<{ locale: string }>();
  const { data, error } = useApi<{ data: { revision: number; body: string; body_html: string; created_at: string; edited_by?: { name: string } | string }[] }>(open ? `/api/comments/${id}/revisions` : null);
  return (
    <Modal open={open} title={t("revisions")} onClose={onClose} wide>
      {error !== undefined && <Notice kind="error">{messageFor(error, te)}</Notice>}
      <ol className="space-y-3">{data?.data.map((r) => (
        <li key={r.revision} className="rounded-md border border-line p-3">
          <p className="mb-1 text-xs text-muted">#{r.revision} · {formatDateTime(r.created_at, locale)}</p>
          <SafeHtml html={r.body_html} />
        </li>
      ))}</ol>
      <div className="mt-4 flex justify-end"><Button type="button" onClick={onClose}>{tc("close")}</Button></div>
    </Modal>
  );
}

function RetractModal({ c, open, onClose, onDone }: { c: Comment; open: boolean; onClose: () => void; onDone: () => void }) {
  const t = useTranslations("ticketDetail");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  async function go(e: FormEvent) {
    e.preventDefault(); setErr("");
    try { await api(`/api/comments/${c.id}/retract`, { method: "POST", body: { reason: reason.trim() } }); onDone(); onClose(); } catch (x) { setErr(messageFor(x, te)); }
  }
  return (
    <Modal open={open} title={t("retract")} onClose={onClose}>
      <form onSubmit={go} className="space-y-4"><p className="text-sm">{t("retractHelp")}</p>
        <TextField label={t("reason")} value={reason} onChange={setReason} required />
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={onClose}>{tc("cancel")}</Button><Button variant="danger" type="submit" disabled={!reason.trim()}>{t("retract")}</Button></div></form>
    </Modal>
  );
}

function CommentCard({ c, attachments, editMinutes, isAdmin, onChanged }: { c: Comment; attachments: Attachment[]; editMinutes: number; isAdmin: boolean; onChanged: () => void }) {
  const t = useTranslations("ticketDetail");
  const { locale } = useParams<{ locale: string }>();
  const { user } = useAuth();
  const [edit, setEdit] = useState(false);
  const [rev, setRev] = useState(false);
  const [retract, setRetract] = useState(false);
  const [expired, setExpired] = useState(false);
  const internal = c.kind === "internal";
  const canEdit = c.can_edit && !expired && !c.retracted && editSecondsLeft(c.created_at, editMinutes) > 0;
  const staffViewer = user?.role !== "employee";
  return (
    <li id={`c-${c.id}`} className={`rounded-xl border-2 p-4 ${internal ? "border-warning bg-peach" : "border-line bg-surface"}`}>
      <div className="mb-2 flex flex-wrap items-center gap-2 text-sm">
        {internal ? <Tag tone="warn"><Lock size={12} className="mr-1" aria-hidden />{t("internalNote")}</Tag> : <Tag><MessageSquare size={12} className="mr-1" aria-hidden />{t("publicReply")}</Tag>}
        <span className="font-semibold">{c.author.name}</span>{c.author.is_staff && <Tag tone="ok">{t("staff")}</Tag>}
        <time dateTime={c.created_at} className="text-muted">{formatDateTime(c.created_at, locale)}</time>
        {c.edited_at && <span className="text-xs text-muted">({t("edited")})</span>}
      </div>
      {c.retracted ? (
        <p className="text-sm italic text-muted">{t("retracted")}{c.retract_reason ? `: ${c.retract_reason}` : ""}</p>
      ) : <SafeHtml html={c.body_html} />}
      {!c.retracted && <AttachmentItems items={attachments.filter((a) => a.comment_id === c.id)} />}
      <div className="mt-2 flex flex-wrap items-center gap-2">
        {canEdit && <><Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setEdit(true)}><Pencil size={12} className="mr-1 inline" aria-hidden />{t("edit")}</Button>
          <Countdown createdAt={c.created_at} minutes={editMinutes} onExpire={() => setExpired(true)} /></>}
        {(c.edited_at && (staffViewer || c.author.id === user?.id)) && <button type="button" className="inline-flex items-center gap-1 text-xs font-medium text-primary underline" onClick={() => setRev(true)}><History size={12} aria-hidden />{t("revisions")}</button>}
        {isAdmin && !c.retracted && <button type="button" className="text-xs font-medium text-danger underline" onClick={() => setRetract(true)}>{t("retract")}</button>}
      </div>
      <EditModal c={c} open={edit} onClose={() => setEdit(false)} onSaved={onChanged} />
      <RevisionsModal id={c.id} open={rev} onClose={() => setRev(false)} />
      <RetractModal c={c} open={retract} onClose={() => setRetract(false)} onDone={onChanged} />
    </li>
  );
}

function EventLine({ e }: { e: TimelineEvent }) {
  const tev = useTranslations("timeline");
  const { locale } = useParams<{ locale: string }>();
  const v = (x: unknown) => (x === null || x === undefined || x === "" ? "—" : typeof x === "object" ? JSON.stringify(x) : String(x));
  let label: string;
  try { label = tev(eventKey(e.type)); } catch { label = e.type.replace(/[._]/g, " "); }
  return (
    <li className="flex flex-wrap items-baseline gap-x-2 border-l-4 border-line pl-3 text-sm text-muted">
      <span className="font-medium text-fg">{label}</span>
      {(e.old_value != null || e.new_value != null) && <span>{v(e.old_value)} → {v(e.new_value)}</span>}
      {e.actor && <span>· {e.actor.name}</span>}<time dateTime={e.created_at}>· {formatDateTime(e.created_at, locale)}</time>
    </li>
  );
}

export function Timeline({ attachments, comments, events, editMinutes, isAdmin, onChanged }: { attachments: Attachment[]; comments: Comment[]; events: TimelineEvent[]; editMinutes: number; isAdmin: boolean; onChanged: () => void }) {
  const items = useMemo(() => mergeTimeline(comments, events), [comments, events]);
  return (
    <ol className="space-y-3">{items.map((i) => i.kind === "comment"
      ? <CommentCard key={`c${i.c.id}`} c={i.c} attachments={attachments} editMinutes={editMinutes} isAdmin={isAdmin} onChanged={onChanged} />
      : <EventLine key={`e${i.e.id}`} e={i.e} />)}</ol>
  );
}
