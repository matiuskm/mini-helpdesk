"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import type { Team, TeamMember } from "@/lib/types";
import { UserPicker, type PickedUser } from "@/components/UserPicker";
import { Button, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, SelectField, Spinner, Tag, TextField, td, th } from "@/components/ui";

const MODES = ["manual", "round_robin", "load"] as const;
const AVAIL = ["available", "busy", "away"] as const;
const isStaff = (u: { role: string }) => u.role !== "employee";

function TeamForm({ open, team, leadName, onClose, onSaved }: { open: boolean; team: Team | null; leadName: PickedUser | null; onClose: () => void; onSaved: () => void }) {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const [name, setName] = useState("");
  const [mode, setMode] = useState<string>("manual");
  const [lead, setLead] = useState<PickedUser | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!open) return;
    setName(team?.name ?? ""); setMode(team?.routing_mode ?? "manual"); setLead(leadName); setFields({}); setErr("");
  }, [open, team, leadName]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true); setErr(""); setFields({});
    const body = { name, routing_mode: mode, lead_id: lead?.id ?? "" };
    try {
      if (team) await api(`/api/admin/teams/${team.id}`, { method: "PATCH", body });
      else await api("/api/admin/teams", { method: "POST", body });
      onSaved();
    } catch (e) { setFields(fieldMessages(e, tf)); setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  const modeLabel: Record<string, string> = { manual: t("routingManual"), round_robin: t("routingRound"), load: t("routingLoad") };
  return (
    <Modal open={open} title={team ? t("editTeam") : t("newTeam")} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4" noValidate>
        <TextField label={t("teamName")} value={name} onChange={setName} required error={fields.name} maxLength={100} />
        <SelectField label={t("routing")} value={mode} onChange={setMode} error={fields.routing_mode} options={MODES.map((m) => ({ value: m, label: modeLabel[m] }))} />
        <UserPicker label={t("lead")} value={lead} onPick={setLead} filter={isStaff} placeholder={t("selectStaff")} />
        {fields.lead_id && <p role="alert" className="text-sm text-danger">{fields.lead_id}</p>}
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex justify-end gap-2">
          <Button variant="secondary" type="button" onClick={onClose}>{tc("cancel")}</Button>
          <Button type="submit" disabled={busy || !name}>{tc("save")}</Button>
        </div>
      </form>
    </Modal>
  );
}

function MembersModal({ team, onClose, onChanged }: { team: Team | null; onClose: () => void; onChanged: () => void }) {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { data, loading, reload } = useApi<{ team: Team; members: TeamMember[] }>(team ? `/api/admin/teams/${team.id}` : null);
  const [pick, setPick] = useState<PickedUser | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const availLabel: Record<string, string> = { available: t("available"), busy: t("busy"), away: t("away") };

  async function call(fn: () => Promise<unknown>) {
    setBusy(true); setErr("");
    try { await fn(); reload(); onChanged(); } catch (e) { setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  const setMember = (user_id: string, availability: string) => call(() => api(`/api/admin/teams/${team!.id}/members`, { method: "POST", body: { user_id, availability } }));

  return (
    <Modal open={!!team} title={team ? `${t("members")}: ${team.name}` : ""} onClose={onClose} wide>
      <div aria-live="assertive">{err && <div className="mb-3"><Notice kind="error">{err}</Notice></div>}</div>
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && (
        <>
          <DataTable caption={t("members")}>
            <thead><tr><th className={th}>{tc("name")}</th><th className={th}>{tc("role")}</th><th className={th}>{t("availability")}</th><th className={th}><span className="sr-only">{tc("actions")}</span></th></tr></thead>
            <tbody>
              {data.members.length === 0 && <tr><td className={td} colSpan={4}>{t("noMembers")}</td></tr>}
              {data.members.map((m) => (
                <tr key={m.user_id}>
                  <td className={td}>{m.name} <span className="text-muted">({m.email})</span> {data.team.lead_id === m.user_id && <Tag tone="ok">{t("lead")}</Tag>}</td>
                  <td className={td}>{m.role}</td>
                  <td className={td}>
                    <select aria-label={`${t("availability")}: ${m.name}`} value={m.availability} disabled={busy} onChange={(e) => void setMember(m.user_id, e.target.value)} className="layer-inset rounded-md border-2 border-line px-2 py-1">
                      {AVAIL.map((a) => <option key={a} value={a}>{availLabel[a]}</option>)}
                    </select>
                  </td>
                  <td className={td}><Button variant="danger" type="button" className="px-3! py-1! text-xs" disabled={busy}
                    onClick={() => void call(() => api(`/api/admin/teams/${team!.id}/members/${m.user_id}`, { method: "DELETE" }))}>{t("remove")}</Button></td>
                </tr>
              ))}
            </tbody>
          </DataTable>
          <div className="mt-4 flex flex-wrap items-end gap-3">
            <div className="min-w-60 flex-1"><UserPicker label={t("addMember")} value={pick} onPick={setPick} filter={isStaff} placeholder={t("selectStaff")} /></div>
            <Button type="button" disabled={!pick || busy} onClick={() => { const id = pick!.id; setPick(null); void setMember(id, "available"); }}>{tc("create")}</Button>
          </div>
        </>
      )}
      <div className="mt-5 flex justify-end"><Button variant="secondary" type="button" onClick={onClose}>{tc("close")}</Button></div>
    </Modal>
  );
}

export default function TeamsPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { data, loading, error, reload } = useApi<{ data: Team[] }>("/api/admin/teams");
  const [form, setForm] = useState<{ open: boolean; team: Team | null }>({ open: false, team: null });
  const [leadPick, setLeadPick] = useState<PickedUser | null>(null);
  const [members, setMembers] = useState<Team | null>(null);
  const [del, setDel] = useState<Team | null>(null);
  const [busy, setBusy] = useState(false);
  const [flash, setFlash] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  const modeLabel: Record<string, string> = { manual: t("routingManual"), round_robin: t("routingRound"), load: t("routingLoad") };

  async function openForm(team: Team | null) {
    setLeadPick(null);
    if (team?.lead_id) {
      try { const r = await api<{ user: PickedUser }>(`/api/admin/users/${team.lead_id}`); setLeadPick({ id: r.user.id, name: r.user.name, email: r.user.email }); } catch { /* lead tidak terbaca: biarkan kosong */ }
    }
    setForm({ open: true, team });
  }
  async function remove() {
    if (!del) return;
    setBusy(true);
    try { await api(`/api/admin/teams/${del.id}`, { method: "DELETE" }); setFlash({ kind: "success", text: tc("saved") }); reload(); }
    catch (e) { setFlash({ kind: "error", text: messageFor(e, te) }); } finally { setBusy(false); setDel(null); }
  }

  return (
    <>
      <PageTitle title={t("teamsTitle")} actions={<Button type="button" onClick={() => void openForm(null)}>{t("newTeam")}</Button>} />
      <div aria-live="polite" className="mb-3">{flash && <Notice kind={flash.kind}>{flash.text}</Notice>}</div>
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && data.data.length === 0 && <EmptyState title={t("teamsEmpty")} body={t("teamsEmptyBody")} action={t("newTeam")} />}
      {data && data.data.length > 0 && (
        <DataTable caption={t("teamsTitle")}>
          <thead><tr><th className={th}>{t("teamName")}</th><th className={th}>{t("routing")}</th><th className={th}>{t("members")}</th><th className={th}>{tc("actions")}</th></tr></thead>
          <tbody>{data.data.map((x) => (
            <tr key={x.id}>
              <td className={td}>{x.name}</td><td className={td}>{modeLabel[x.routing_mode] ?? x.routing_mode}</td><td className={td}>{t("memberCount", { count: x.member_count })}</td>
              <td className={td}><div className="flex flex-wrap gap-1">
                <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setMembers(x)}>{t("members")}</Button>
                <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => void openForm(x)}>{tc("edit")}</Button>
                <Button variant="danger" type="button" className="px-3! py-1! text-xs" onClick={() => setDel(x)}>{tc("delete")}</Button>
              </div></td>
            </tr>
          ))}</tbody>
        </DataTable>
      )}
      <TeamForm open={form.open} team={form.team} leadName={leadPick} onClose={() => setForm({ open: false, team: null })}
        onSaved={() => { setForm({ open: false, team: null }); setFlash({ kind: "success", text: tc("saved") }); reload(); }} />
      <MembersModal team={members} onClose={() => setMembers(null)} onChanged={reload} />
      <ConfirmDialog open={!!del} title={tc("delete")} body={`${del?.name ?? ""}. ${t("confirmDeleteTeam")}`} confirmLabel={tc("delete")} cancelLabel={tc("cancel")} busy={busy} onConfirm={remove} onCancel={() => setDel(null)} />
    </>
  );
}
