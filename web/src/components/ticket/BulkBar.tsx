"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import type { Role } from "@/lib/api";
import { TICKET_STATUSES } from "@/lib/tickets";
import { Button, DataTable, Modal, Notice, SelectField, TextField, td, th } from "../ui";

type Action = "assign" | "status" | "priority" | "add_tag";
type Result = { results: { id: string; ok: boolean; error?: string | { code?: string } }[]; succeeded: number; failed: number };

export function BulkBar({ ids, onClear, onDone, role, meId }: { ids: string[]; onClear: () => void; onDone: () => void; role: Role; meId: string }) {
  const t = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tst = useTranslations("data.status");
  const tp = useTranslations("data.priority");
  const [action, setAction] = useState<Action>("status");
  const [assignee, setAssignee] = useState("me");
  const [status, setStatus] = useState("open");
  const [pendingReason, setPendingReason] = useState("requester");
  const [priority, setPriority] = useState("3");
  const [reason, setReason] = useState("");
  const [tag, setTag] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [res, setRes] = useState<Result | null>(null);
  const tooMany = ids.length > 100;
  const leadPlus = role === "team_lead" || role === "admin";
  const staffDir = useApi<{ data: { id: string; name: string }[] }>(leadPlus ? "/api/directory/staff" : null);

  function body() {
    if (action === "assign") return { action, assignee_id: assignee === "me" ? meId : assignee === "none" ? null : assignee };
    if (action === "status") return { action, status, ...(status === "pending" ? { pending_reason: pendingReason } : {}) };
    if (action === "priority") return { action, priority: Number(priority), reason };
    return { action, tag: tag.trim() };
  }
  const valid = action === "assign" || action === "status" || (action === "priority" ? reason.trim() !== "" : tag.trim() !== "");
  async function run() {
    setBusy(true); setErr("");
    try { const r = await api<Result>("/api/tickets/bulk", { method: "POST", body: { ticket_ids: ids, ...body() } }); setRes(r); onDone(); }
    catch (e) { setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  const errText = (e: Result["results"][number]["error"]) => { const c = typeof e === "string" ? e : e?.code; try { return te(c ?? "unknown"); } catch { return c ?? te("unknown"); } };

  return (
    <div className="layer-raised mb-3 rounded-xl p-4" role="region" aria-label={t("bulk")}>
      <p className="mb-3 font-semibold" aria-live="polite">{t("bulkSelected", { count: ids.length })}</p>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <SelectField label={t("bulkAction")} value={action} onChange={(v) => setAction(v as Action)}
          options={[{ value: "status", label: t("bulkStatus") }, { value: "assign", label: t("bulkAssign") }, { value: "priority", label: t("bulkPriority") }, { value: "add_tag", label: t("bulkTag") }]} />
        {action === "assign" && <SelectField label={t("fAssignee")} value={assignee} onChange={setAssignee} options={[{ value: "me", label: t("assigneeMe") }, { value: "none", label: t("assigneeNone") }, ...(staffDir.data?.data ?? []).filter((x) => x.id !== meId).map((x) => ({ value: x.id, label: x.name }))]} />}
        {action === "status" && <SelectField label={t("fStatus")} value={status} onChange={setStatus} options={TICKET_STATUSES.filter((s) => s !== "new" && s !== "cancelled").map((s) => ({ value: s, label: tst(s) }))} />}
        {action === "status" && status === "pending" && <SelectField label={t("pendingReason")} value={pendingReason} onChange={setPendingReason} options={[{ value: "requester", label: t("pr_requester") }, { value: "third_party", label: t("pr_third_party") }]} />}
        {action === "priority" && <SelectField label={t("fPriority")} value={priority} onChange={setPriority} options={["1", "2", "3", "4"].map((p) => ({ value: p, label: tp(`p${p}`) }))} />}
        {action === "priority" && <TextField label={t("reason")} value={reason} onChange={setReason} required />}
        {action === "add_tag" && <TextField label={t("fTag")} value={tag} onChange={setTag} required maxLength={50} />}
      </div>
      {role === "agent" && action === "assign" && <p className="mt-2 text-sm text-muted">{t("bulkAssignAgentNote")}</p>}
      <div aria-live="assertive" className="mt-3">{err && <Notice kind="error">{err}</Notice>}{tooMany && <Notice kind="error">{te("bulk.too_many")}</Notice>}</div>
      <div className="mt-3 flex gap-2"><Button type="button" disabled={busy || !valid || tooMany} onClick={run}>{t("bulkRun")}</Button><Button type="button" variant="secondary" onClick={onClear}>{tc("cancel")}</Button></div>
      <Modal open={!!res} title={t("bulkReport")} onClose={() => { setRes(null); onClear(); }} wide>
        {res && <>
          <p className="mb-3" role="status">{t("bulkResult", { ok: res.succeeded, failed: res.failed })}</p>
          {res.failed > 0 && <DataTable caption={t("bulkReport")}><thead><tr><th className={th}>{t("colNumber")}</th><th className={th}>{t("bulkProblem")}</th></tr></thead>
            <tbody>{res.results.filter((r) => !r.ok).map((r) => <tr key={r.id}><td className={`${td} font-mono text-xs`}>{r.id}</td><td className={td}>{errText(r.error)}</td></tr>)}</tbody></DataTable>}
          <div className="mt-4 flex justify-end"><Button type="button" onClick={() => { setRes(null); onClear(); }}>{tc("close")}</Button></div>
        </>}
      </Modal>
    </div>
  );
}
