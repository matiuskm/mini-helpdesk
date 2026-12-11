"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import type { CategoryNode } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import type { Team } from "@/lib/types";
import { Button, Card, Modal, Notice, PageTitle, SelectField, Spinner, Tag, TextField } from "@/components/ui";

export default function CategoriesPage() {
  const t = useTranslations("categories");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { data, loading, error, reload } = useApi<{ data: CategoryNode[] }>("/api/categories?all=1");
  const teams = useApi<{ data: Team[] }>("/api/admin/teams");
  const [form, setForm] = useState<{ open: boolean; node: CategoryNode | null; parent: string | null }>({ open: false, node: null, parent: null });
  const [nid, setNid] = useState(""); const [nen, setNen] = useState(""); const [team, setTeam] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({}); const [err, setErr] = useState(""); const [busy, setBusy] = useState(false);

  const open = (node: CategoryNode | null, parent: string | null) => { setNid(node?.name_id ?? ""); setNen(node?.name_en ?? ""); setTeam(node?.default_team_id ?? ""); setFields({}); setErr(""); setForm({ open: true, node, parent }); };
  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setErr(""); setFields({});
    const body = { name_id: nid.trim(), name_en: nen.trim(), default_team_id: team || null, ...(form.node ? {} : { parent_id: form.parent }) };
    try {
      if (form.node) await api(`/api/admin/categories/${form.node.id}`, { method: "PATCH", body }); else await api("/api/admin/categories", { method: "POST", body });
      setForm({ open: false, node: null, parent: null }); reload();
    } catch (x) { setFields(fieldMessages(x, tf)); setErr(messageFor(x, te)); } finally { setBusy(false); }
  }
  async function toggle(n: CategoryNode) { setErr(""); try { await api(`/api/admin/categories/${n.id}`, { method: "PATCH", body: { is_active: !n.is_active } }); reload(); } catch (x) { setErr(messageFor(x, te)); } }
  const row = (n: CategoryNode, child: boolean) => (
    <li key={n.id} className={child ? "ml-6 border-l-2 border-line pl-3" : ""}>
      <div className="flex flex-wrap items-center gap-2 py-1.5"><span className="font-medium">{n.name_id}</span><span className="text-muted">/ {n.name_en}</span>
        <Tag tone={n.is_active ? "ok" : "bad"}>{n.is_active ? tc("active") : tc("inactive")}</Tag>
        <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => open(n, n.parent_id)}>{tc("edit")}</Button>
        <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => void toggle(n)}>{n.is_active ? t("deactivate") : t("activate")}</Button>
        {!child && <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => open(null, n.id)}>{t("addChild")}</Button>}</div>
      {n.children && n.children.length > 0 && <ul>{n.children.map((c) => row(c, true))}</ul>}
    </li>
  );
  return (
    <>
      <PageTitle title={t("title")} lead={t("lead")} actions={<><Link href="/admin/settings/priority" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{t("matrixTitle")}</Link><Button type="button" onClick={() => open(null, null)}>{t("new")}</Button></>} />
      <div aria-live="assertive">{err && !form.open && <Notice kind="error">{err}</Notice>}</div>
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
      {data && <Card>{data.data.length === 0 ? <p className="text-sm text-muted">{t("empty")}</p> : <ul>{data.data.map((n) => row(n, false))}</ul>}</Card>}
      <Modal open={form.open} title={form.node ? tc("edit") : form.parent ? t("addChild") : t("new")} onClose={() => setForm({ open: false, node: null, parent: null })}>
        <form onSubmit={save} className="space-y-4" noValidate>
          <TextField label={t("nameId")} value={nid} onChange={setNid} required error={fields.name_id} maxLength={100} />
          <TextField label={t("nameEn")} value={nen} onChange={setNen} required error={fields.name_en} maxLength={100} />
          <SelectField label={t("defaultTeam")} value={team} onChange={setTeam} options={[{ value: "", label: t("noTeam") }, ...(teams.data?.data ?? []).map((x) => ({ value: x.id, label: x.name }))]} />
          <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
          <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={() => setForm({ open: false, node: null, parent: null })}>{tc("cancel")}</Button><Button type="submit" disabled={busy || !nid.trim() || !nen.trim()}>{tc("save")}</Button></div>
        </form>
      </Modal>
    </>
  );
}
