"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { allowedStatusTargets, reopenDaysLeft, type Ticket, type TicketPermissions } from "@/lib/tickets";
import { Button, Card, ConfirmDialog, Modal, Notice, SelectField, TextField } from "../ui";
import { UserPicker, type PickedUser } from "../UserPicker";
import { useAction } from "./shared";

export function ActionsPanel({ ticket, perms, staff, onChanged }: { ticket: Ticket; perms: TicketPermissions; staff: boolean; onChanged: () => void }) {
  const t = useTranslations("ticketDetail");
  const tt = useTranslations("tickets");
  const tc = useTranslations("common");
  const tst = useTranslations("data.status");
  const tp = useTranslations("data.priority");
  const { user } = useAuth();
  const a = useAction();
  const targets = allowedStatusTargets(ticket.status, staff);
  const [status, setStatus] = useState("");
  const [pr, setPr] = useState("requester");
  const [note, setNote] = useState("");
  const [prio, setPrio] = useState(String(ticket.priority));
  const [prioReason, setPrioReason] = useState("");
  const [assignee, setAssignee] = useState<PickedUser | null>(null);
  const [confirm, setConfirm] = useState<"cancel" | "reopen" | null>(null);
  const [cancelReason, setCancelReason] = useState("");
  const [tags, setTags] = useState((ticket.tags ?? []).join(", "));
  const leadPlus = user?.role === "team_lead" || user?.role === "admin";
  const post = (path: string, body: unknown = {}) => a.run(() => api(`/api/tickets/${ticket.id}/${path}`, { method: "POST", body }), onChanged);
  const days = reopenDaysLeft(ticket.can_reopen_until);

  return (
    <Card title={t("actions")}>
      <div className="space-y-5" aria-live="polite">
        {a.err && <Notice kind="error">{a.err}</Notice>}
        {perms.can_change_status && targets.length > 0 && (
          <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); void post("status", { status, ...(status === "pending" ? { pending_reason: pr } : {}), ...(note.trim() ? { note: note.trim() } : {}) }).then(() => { setStatus(""); setNote(""); }); }}>
            <SelectField label={t("changeStatus")} value={status} onChange={setStatus} options={[{ value: "", label: t("chooseStatus") }, ...targets.map((s) => ({ value: s, label: tst(s) }))]} />
            {status === "pending" && <SelectField label={tt("pendingReason")} value={pr} onChange={setPr} options={[{ value: "requester", label: tt("pr_requester") }, { value: "third_party", label: tt("pr_third_party") }]} />}
            {status && <TextField label={t("note")} value={note} onChange={setNote} />}
            <Button type="submit" disabled={a.busy || !status}>{tc("save")}</Button>
          </form>
        )}
        {perms.can_assign && (
          <div className="space-y-2 border-t border-line/40 pt-4">
            <p className="text-sm font-medium">{t("assignee")}: {ticket.assignee?.name ?? tt("unassigned")}</p>
            <div className="flex flex-wrap gap-2">
              {ticket.assignee?.id !== user?.id && <Button variant="secondary" type="button" disabled={a.busy} onClick={() => post("assign", { assignee_id: user?.id })}>{t("takeIt")}</Button>}
              {ticket.assignee && (leadPlus || ticket.assignee.id === user?.id) && <Button variant="secondary" type="button" disabled={a.busy} onClick={() => post("assign", { assignee_id: null })}>{t("release")}</Button>}
            </div>
            {leadPlus && <><UserPicker label={t("assignTo")} value={assignee} onPick={setAssignee} source="staff" placeholder={tt("search")} />
              <Button type="button" disabled={a.busy || !assignee} onClick={() => post("assign", { assignee_id: assignee!.id }).then(() => setAssignee(null))}>{t("assign")}</Button></>}
          </div>
        )}
        {staff && perms.can_edit && (
          <form className="space-y-2 border-t border-line/40 pt-4" onSubmit={(e) => { e.preventDefault(); void a.run(() => api(`/api/tickets/${ticket.id}`, { method: "PATCH", body: { priority: Number(prio), priority_reason: prioReason.trim() } }), () => { setPrioReason(""); onChanged(); }); }}>
            <SelectField label={t("overridePriority")} value={prio} onChange={setPrio} options={["1", "2", "3", "4"].map((p) => ({ value: p, label: tp(`p${p}`) }))} />
            <TextField label={t("reason")} value={prioReason} onChange={setPrioReason} required hint={ticket.priority_overridden ? `${t("overridden")}: ${ticket.priority_reason ?? ""}` : undefined} />
            <Button type="submit" variant="secondary" disabled={a.busy || !prioReason.trim() || Number(prio) === ticket.priority}>{t("override")}</Button>
          </form>
        )}
        {staff && perms.can_edit && (
          <form className="space-y-2 border-t border-line/40 pt-4" onSubmit={(e) => { e.preventDefault(); void a.run(() => api(`/api/tickets/${ticket.id}`, { method: "PATCH", body: { tags: tags.split(",").map((x) => x.trim()).filter(Boolean) } }), onChanged); }}>
            <TextField label={tt("fTag")} value={tags} onChange={setTags} hint={t("tagsHint")} />
            <Button type="submit" variant="secondary" disabled={a.busy}>{tc("save")}</Button>
          </form>
        )}
        <div className="flex flex-wrap gap-2 border-t border-line/40 pt-4">
          {perms.can_cancel && <Button variant="danger" type="button" onClick={() => setConfirm("cancel")}>{t("cancel")}</Button>}
          {perms.can_reopen && <Button variant="secondary" type="button" onClick={() => setConfirm("reopen")}>{t("reopen")}</Button>}
        </div>
        {!perms.can_reopen && (ticket.status === "resolved" || ticket.status === "closed") && days === 0 && <Notice kind="info">{t("reopenExpired")}</Notice>}
        {perms.can_reopen && days !== null && days > 0 && <p className="text-xs text-muted">{t("reopenLeft", { days })}</p>}
      </div>
      <Modal open={confirm === "cancel"} title={t("cancel")} onClose={() => setConfirm(null)}>
        <p className="mb-3 text-sm">{t("cancelConfirm")}</p><TextField label={t("reason")} value={cancelReason} onChange={setCancelReason} />
        <div className="mt-4 flex justify-end gap-2"><Button variant="secondary" type="button" onClick={() => setConfirm(null)}>{tc("cancel")}</Button>
          <Button variant="danger" type="button" disabled={a.busy} onClick={() => post("cancel", { reason: cancelReason.trim() }).then(() => setConfirm(null))}>{t("cancel")}</Button></div>
      </Modal>
      <ConfirmDialog open={confirm === "reopen"} title={t("reopen")} body={t("reopenConfirm")} confirmLabel={t("reopen")} cancelLabel={tc("cancel")} danger={false} busy={a.busy}
        onCancel={() => setConfirm(null)} onConfirm={() => post("reopen").then(() => setConfirm(null))} />
    </Card>
  );
}
