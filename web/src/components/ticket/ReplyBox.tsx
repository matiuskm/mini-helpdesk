"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Lock } from "lucide-react";
import { api } from "@/lib/api";
import { messageFor } from "@/lib/format";
import type { Canned, Comment, PersonRef } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { AttachmentPicker, batchHasProblem } from "../AttachmentPicker";
import { UploadRunner } from "../UploadRunner";
import { MarkdownEditor } from "../MarkdownEditor";
import { Button, Notice, SelectField } from "../ui";

export function ReplyBox({ ticketId, staff, canInternal, mentionCandidates, onPosted }: {
  ticketId: string; staff: boolean; canInternal: boolean; mentionCandidates: PersonRef[]; onPosted: () => void;
}) {
  const t = useTranslations("ticketDetail");
  const te = useTranslations("errors");
  const { locale } = useParams<{ locale: string }>();
  const [kind, setKind] = useState<"public" | "internal">("public");
  const [body, setBody] = useState("");
  const [mentions, setMentions] = useState<PersonRef[]>([]);
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [warn] = useState("");
  const [up, setUp] = useState<{ commentId: string; files: File[] } | null>(null);
  const canned = useApi<{ data: Canned[] }>(staff ? "/api/canned-responses" : null);

  async function useCanned(id: string) {
    if (!id) return;
    try {
      const r = await api<{ body: string }>(`/api/canned-responses/${id}/render`, { method: "POST", body: { ticket_id: ticketId, locale } });
      setBody((b) => (b.trim() ? `${b}\n\n${r.body}` : r.body));
    } catch (e) { setErr(messageFor(e, te)); }
  }
  function mention(id: string) {
    const p = mentionCandidates.find((x) => x.id === id);
    if (!p || mentions.some((m) => m.id === id)) return;
    setMentions([...mentions, p]); setBody((b) => `${b}${b && !b.endsWith(" ") ? " " : ""}@${p.name} `);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (batchHasProblem(files)) { setErr(t("fixFiles")); return; }
    setBusy(true); setErr("");
    try {
      const r = await api<{ comment: Comment }>(`/api/tickets/${ticketId}/comments`, { method: "POST", body: { kind, body, ...(kind === "internal" && mentions.length ? { mentions: mentions.map((m) => m.id) } : {}) } });
      setBody(""); setMentions([]);
      if (files.length > 0) setUp({ commentId: r.comment.id, files }); else onPosted();
      setFiles([]);
    } catch (x) { setErr(messageFor(x, te)); } finally { setBusy(false); }
  }
  const internal = kind === "internal";
  if (up) return <div className="rounded-xl border-2 border-line bg-surface p-4"><p className="mb-2 text-sm font-medium">{t("sentUploading")}</p>
    <UploadRunner ticketId={ticketId} commentId={up.commentId} files={up.files} onDone={() => { setUp(null); onPosted(); }} onSkip={() => { setUp(null); onPosted(); }} /></div>;
  return (
    <form onSubmit={submit} className={`space-y-3 rounded-xl border-2 p-4 ${internal ? "border-warning bg-peach" : "border-line bg-surface"}`} aria-label={t("reply")}>
      {canInternal && (
        <fieldset className="flex flex-wrap items-center gap-4 text-sm"><legend className="sr-only">{t("replyType")}</legend>
          <label className="flex items-center gap-1"><input type="radio" name="kind" className="accent-[var(--primary)]" checked={!internal} onChange={() => setKind("public")} />{t("publicReply")}</label>
          <label className="flex items-center gap-1 font-semibold"><input type="radio" name="kind" className="accent-[var(--primary)]" checked={internal} onChange={() => setKind("internal")} /><Lock size={14} aria-hidden />{t("internalNote")}</label>
        </fieldset>
      )}
      {internal && <p className="text-sm font-medium" role="note">{t("internalWarn")}</p>}
      {staff && (canned.data?.data.length ?? 0) > 0 && <SelectField label={t("canned")} value="" onChange={(v) => void useCanned(v)} options={[{ value: "", label: t("chooseCanned") }, ...canned.data!.data.map((c) => ({ value: c.id, label: c.title }))]} />}
      {internal && mentionCandidates.length > 0 && <SelectField label={t("mention")} value="" onChange={mention} options={[{ value: "", label: t("chooseMention") }, ...mentionCandidates.map((m) => ({ value: m.id, label: m.name }))]} />}
      {mentions.length > 0 && <p className="text-sm">{t("mentioned")}: {mentions.map((m) => m.name).join(", ")}</p>}
      <MarkdownEditor label={internal ? t("internalNote") : t("reply")} value={body} onChange={setBody} rows={5} />
      <AttachmentPicker files={files} onChange={setFiles} disabled={busy} />
      <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}{warn && <Notice kind="info">{warn}</Notice>}</div>
      <Button type="submit" disabled={busy || !body.trim()}>{internal ? t("addNote") : t("send")}</Button>
    </form>
  );
}
