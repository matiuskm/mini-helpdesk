"use client";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import dynamic from "next/dynamic";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Clock } from "lucide-react";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import type { Attachment } from "@/lib/attachApi";
import { useAuth } from "@/lib/auth";
import { fieldMessages, formatDateTime, messageFor } from "@/lib/format";
import { categoryName, isStaff, type Comment, type PersonRef, type Ticket, type TicketPermissions, type TimelineEvent } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { AttachmentItems } from "../AttachmentList";
import { AttachmentPicker, batchHasProblem } from "../AttachmentPicker";
import { UploadRunner } from "../UploadRunner";
import { MarkdownEditor } from "../MarkdownEditor";
import { SafeHtml } from "../SafeHtml";
import { Button, Card, Modal, Notice, PageTitle, Spinner, TextField } from "../ui";
import { PriorityTag, StatusTag, useTicketConfig } from "./shared";
import { Timeline } from "./Timeline";
import { ReplyBox } from "./ReplyBox";
import { ActionsPanel } from "./ActionsPanel";

const WatchersPanel = dynamic(() => import("./SidePanels").then((m) => m.WatchersPanel));
const LinksPanel = dynamic(() => import("./SidePanels").then((m) => m.LinksPanel));
const TimePanel = dynamic(() => import("./SidePanels").then((m) => m.TimePanel));

function EditTicket({ ticket, open, onClose, onSaved }: { ticket: Ticket; open: boolean; onClose: () => void; onSaved: () => void }) {
  const t = useTranslations("ticketDetail");
  const tf = useTranslations("fieldErrors");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const [title, setTitle] = useState(ticket.title);
  const [desc, setDesc] = useState(ticket.description);
  const [loc, setLoc] = useState(ticket.location ?? "");
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  useEffect(() => { if (open) { setTitle(ticket.title); setDesc(ticket.description); setLoc(ticket.location ?? ""); setErr(""); setFields({}); } }, [open, ticket]);
  async function save(e: FormEvent) {
    e.preventDefault(); setErr(""); setFields({});
    try { await api(`/api/tickets/${ticket.id}`, { method: "PATCH", body: { title: title.trim(), description: desc, location: loc.trim() } }); onSaved(); onClose(); }
    catch (x) { setFields(fieldMessages(x, tf)); setErr(messageFor(x, te)); }
  }
  return (
    <Modal open={open} title={t("editTicket")} onClose={onClose} wide>
      <form onSubmit={save} className="space-y-4">
        <TextField label={t("subject")} value={title} onChange={setTitle} maxLength={150} required error={fields.title} />
        <MarkdownEditor label={t("description")} value={desc} onChange={setDesc} rows={8} error={fields.description} />
        <TextField label={t("location")} value={loc} onChange={setLoc} error={fields.location} />
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={onClose}>{tc("cancel")}</Button><Button type="submit" disabled={!title.trim()}>{tc("save")}</Button></div>
      </form>
    </Modal>
  );
}

export function TicketDetail({ id }: { id: string }) {
  const t = useTranslations("ticketDetail");
  const tt = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { locale } = useParams<{ locale: string }>();
  const { user } = useAuth();
  const staff = isStaff(user?.role);
  const cfg = useTicketConfig();
  const main = useApi<{ ticket: Ticket; permissions: TicketPermissions }>(`/api/tickets/${id}`);
  const comments = useApi<{ data: Comment[] }>(`/api/tickets/${id}/comments`);
  const events = useApi<{ data: TimelineEvent[] }>(`/api/tickets/${id}/timeline`);
  const atts = useApi<{ data: Attachment[] }>(`/api/tickets/${id}/attachments`);
  const [edit, setEdit] = useState(false);
  const [files, setFiles] = useState<File[]>([]);
  const [uploading, setUploading] = useState(false);

  const reloadAll = () => { main.reload(); comments.reload(); events.reload(); };
  // Status pemindaian berubah di server: polling ringan selama masih scanning/uploading.
  const pending = (atts.data?.data ?? []).some((a) => a.scan_status === "scanning" || a.scan_status === "uploading");
  useEffect(() => { if (!pending) return; const h = setInterval(atts.reload, 3000); return () => clearInterval(h); }, [pending, atts.reload]);

  const ticket = main.data?.ticket;
  const perms = main.data?.permissions;
  const staffDir = useApi<{ data: { id: string; name: string }[] }>(staff ? "/api/directory/staff" : null);
  const candidates = useMemo<PersonRef[]>(() => (staffDir.data?.data ?? []).filter((x) => x.id !== user?.id).map((x) => ({ id: x.id, name: x.name, is_staff: true })), [staffDir.data, user]);

  if (main.error !== undefined && !ticket) {
    return <Card><Notice kind="error">{messageFor(main.error, te)}</Notice><p className="mt-3"><Link href="/tickets" className="font-medium text-primary underline">{t("backToList")}</Link></p></Card>;
  }
  if (!ticket || !perms) return <Spinner label={tc("loading")} />;
  const ticketAtts = (atts.data?.data ?? []).filter((a) => !a.comment_id);

  return (
    <>
      <p className="mb-2 text-sm"><Link href="/tickets" className="font-medium text-primary underline">{t("backToList")}</Link></p>
      <PageTitle title={ticket.title} lead={ticket.number} actions={perms.can_edit ? <Button variant="secondary" type="button" onClick={() => setEdit(true)}>{t("editTicket")}</Button> : undefined} />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <StatusTag status={ticket.status} />{ticket.status === "pending" && ticket.pending_reason && <span className="text-sm text-muted">({tt(`pr_${ticket.pending_reason}`)})</span>}
        <PriorityTag priority={ticket.priority} />
        <span className="inline-flex items-center gap-1 rounded-xl border border-line bg-inset px-3 py-0.5 text-sm"><Clock size={14} aria-hidden />{ticket.resolution_due_at ? `${t("slaDue")}: ${formatDateTime(ticket.resolution_due_at, locale)}` : t("slaPlaceholder")}</span>
      </div>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="space-y-6">
          <Card>
            <dl className="mb-4 grid gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
              <div><dt className="text-muted">{t("requester")}</dt><dd className="font-medium">{ticket.requester.name}</dd></div>
              <div><dt className="text-muted">{t("assignee")}</dt><dd className="font-medium">{ticket.assignee?.name ?? tt("unassigned")}</dd></div>
              <div><dt className="text-muted">{t("category")}</dt><dd className="font-medium">{categoryName(ticket.category, locale)}</dd></div>
              <div><dt className="text-muted">{t("type")}</dt><dd className="font-medium">{tt(`type_${ticket.type}`)}</dd></div>
              <div><dt className="text-muted">{t("created")}</dt><dd>{formatDateTime(ticket.created_at, locale)}</dd></div>
              {ticket.location && <div><dt className="text-muted">{t("location")}</dt><dd>{ticket.location}</dd></div>}
              {staff && ticket.team && <div><dt className="text-muted">{t("team")}</dt><dd>{ticket.team.name}</dd></div>}
              {staff && (ticket.tags?.length ?? 0) > 0 && <div><dt className="text-muted">{t("tags")}</dt><dd>{ticket.tags!.join(", ")}</dd></div>}
            </dl>
            <SafeHtml html={ticket.description_html} />
            <AttachmentItems items={ticketAtts} />
            <details className="mt-3"><summary className="cursor-pointer text-sm font-medium text-primary">{t("addAttachments")}</summary>
              <div className="mt-2 space-y-2"><AttachmentPicker files={files} onChange={setFiles} existing={ticketAtts.length} disabled={uploading} />
                {uploading ? <UploadRunner ticketId={id} files={files} onDone={() => { setUploading(false); setFiles([]); atts.reload(); }} onSkip={() => setUploading(false)} />
                  : files.length > 0 && <Button type="button" onClick={() => setUploading(true)} disabled={batchHasProblem(files, ticketAtts.length)}>{t("upload")}</Button>}</div></details>
          </Card>
          <section aria-labelledby="tl-h"><h2 id="tl-h" className="mb-3 text-xl">{t("timeline")}</h2>
            <Timeline attachments={atts.data?.data ?? []} comments={comments.data?.data ?? []} events={events.data?.data ?? []} editMinutes={cfg.data?.comment_edit_minutes ?? 5} isAdmin={user?.role === "admin"} onChanged={() => { reloadAll(); atts.reload(); }} /></section>
          {ticket.status !== "cancelled" && <ReplyBox ticketId={id} staff={staff} canInternal={perms.can_comment_internal} mentionCandidates={candidates} onPosted={() => { reloadAll(); atts.reload(); }} />}
        </div>
        <aside className="space-y-6" aria-label={t("actions")}>
          <ActionsPanel ticket={ticket} perms={perms} staff={staff} onChanged={reloadAll} />
          <WatchersPanel ticketId={id} canManage={perms.can_manage_watchers} selfId={user?.id ?? ""} onChanged={main.reload} />
          {staff && <LinksPanel ticketId={id} canMerge={perms.can_merge} onChanged={reloadAll} />}
          {staff && <TimePanel ticketId={id} onChanged={main.reload} />}
        </aside>
      </div>
      <EditTicket ticket={ticket} open={edit} onClose={() => setEdit(false)} onSaved={reloadAll} />
    </>
  );
}
