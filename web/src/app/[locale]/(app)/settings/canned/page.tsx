"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { fieldMessages, messageFor } from "@/lib/format";
import { isStaff, type Canned } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { Button, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, SelectField, Spinner, Tag, TextField, td, th } from "@/components/ui";
import { MarkdownEditor } from "@/components/MarkdownEditor";

export default function CannedPage() {
  const t = useTranslations("canned");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { user } = useAuth();
  const { data, loading, error, reload } = useApi<{ data: Canned[] }>(isStaff(user?.role) ? "/api/canned-responses" : null);
  const teams = useApi<{ data: { id: string; name: string; lead_id: string | null }[] }>(isStaff(user?.role) ? "/api/directory/teams" : null);
  const teamChoices = (teams.data?.data ?? []).filter((x) => user?.role === "admin" || x.lead_id === user?.id);
  const [form, setForm] = useState<{ open: boolean; c: Canned | null }>({ open: false, c: null });
  const [title, setTitle] = useState(""); const [bid, setBid] = useState(""); const [ben, setBen] = useState(""); const [team, setTeam] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({}); const [err, setErr] = useState(""); const [busy, setBusy] = useState(false);
  const [del, setDel] = useState<Canned | null>(null);

  if (!isStaff(user?.role)) return <Notice kind="error">{te("auth.forbidden")}</Notice>;
  const open = (c: Canned | null) => { setTitle(c?.title ?? ""); setBid(c?.body_id ?? ""); setBen(c?.body_en ?? ""); setTeam(c?.team_id ?? ""); setFields({}); setErr(""); setForm({ open: true, c }); };
  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setErr(""); setFields({});
    const body = { title: title.trim(), body_id: bid, body_en: ben, team_id: team || null };
    try {
      if (form.c) await api(`/api/canned-responses/${form.c.id}`, { method: "PATCH", body }); else await api("/api/canned-responses", { method: "POST", body });
      setForm({ open: false, c: null }); reload();
    } catch (x) { setFields(fieldMessages(x, tf)); setErr(messageFor(x, te)); } finally { setBusy(false); }
  }
  async function remove() { if (!del) return; setBusy(true); try { await api(`/api/canned-responses/${del.id}`, { method: "DELETE" }); reload(); } catch (x) { setErr(messageFor(x, te)); } finally { setBusy(false); setDel(null); } }

  return (
    <>
      <PageTitle title={t("title")} lead={t("lead")} actions={<Button type="button" onClick={() => open(null)}>{t("new")}</Button>} />
      <Notice kind="info">{t("vars")}: <code>{"{{requester.name}} {{requester.email}} {{ticket.number}} {{ticket.title}} {{ticket.status}} {{ticket.priority}} {{agent.name}}"}</code></Notice>
      <div className="mt-4">
        {loading && !data && <Spinner label={tc("loading")} />}
        {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
        {err && !form.open && <Notice kind="error">{err}</Notice>}
        {data && data.data.length === 0 && <EmptyState title={t("empty")} body={t("emptyBody")} action={t("new")} />}
        {data && data.data.length > 0 && <DataTable caption={t("title")}><thead><tr><th className={th}>{t("name")}</th><th className={th}>{t("scope")}</th><th className={th}>{tc("actions")}</th></tr></thead>
          <tbody>{data.data.map((c) => <tr key={c.id}><td className={td}>{c.title}</td><td className={td}><Tag tone={c.team_id ? "ok" : "neutral"}>{c.team_id ? t("team") : t("personal")}</Tag></td>
            <td className={td}><div className="flex gap-1"><Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => open(c)}>{tc("edit")}</Button>
              <Button variant="danger" type="button" className="px-3! py-1! text-xs" onClick={() => setDel(c)}>{tc("delete")}</Button></div></td></tr>)}</tbody></DataTable>}
      </div>
      <Modal open={form.open} title={form.c ? tc("edit") : t("new")} onClose={() => setForm({ open: false, c: null })} wide>
        <form onSubmit={save} className="space-y-4" noValidate>
          <TextField label={t("name")} value={title} onChange={setTitle} required error={fields.title} maxLength={150} />
          <MarkdownEditor label={t("bodyId")} value={bid} onChange={setBid} error={fields.body_id} rows={5} />
          <MarkdownEditor label={t("bodyEn")} value={ben} onChange={setBen} error={fields.body_en} rows={5} />
          {teamChoices.length > 0 && <SelectField label={t("scope")} value={team} onChange={setTeam} options={[{ value: "", label: t("personal") }, ...teamChoices.map((x) => ({ value: x.id, label: `${t("team")}: ${x.name}` }))]} />}
          <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
          <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={() => setForm({ open: false, c: null })}>{tc("cancel")}</Button><Button type="submit" disabled={busy || !title.trim()}>{tc("save")}</Button></div>
        </form>
      </Modal>
      <ConfirmDialog open={!!del} title={tc("delete")} body={`${del?.title ?? ""}. ${t("confirmDelete")}`} confirmLabel={tc("delete")} cancelLabel={tc("cancel")} busy={busy} onConfirm={remove} onCancel={() => setDel(null)} />
    </>
  );
}
