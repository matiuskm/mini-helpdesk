"use client";
import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import { Button, Card, Notice, PageTitle, SelectField, Spinner } from "@/components/ui";

export default function PriorityMatrixPage() {
  const t = useTranslations("categories");
  const tt = useTranslations("ticketForm");
  const tp = useTranslations("data.priority");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { data, loading, error, reload } = useApi<{ matrix: number[][] }>("/api/admin/settings/priority-matrix");
  const [m, setM] = useState<string[][]>([]);
  const [busy, setBusy] = useState(false); const [msg, setMsg] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  useEffect(() => { if (data) setM(data.matrix.map((r) => r.map(String))); }, [data]);
  async function save() {
    setBusy(true); setMsg(null);
    try { await api("/api/admin/settings/priority-matrix", { method: "PUT", body: { matrix: m.map((r) => r.map(Number)) } }); setMsg({ kind: "success", text: tc("saved") }); reload(); }
    catch (x) { setMsg({ kind: "error", text: messageFor(x, te) }); } finally { setBusy(false); }
  }
  return (
    <>
      <PageTitle title={t("matrixTitle")} lead={t("matrixLead")} />
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
      {m.length === 3 && <Card>
        <div className="grid gap-3 sm:grid-cols-3">{m.map((row, i) => row.map((v, j) => (
          <SelectField key={`${i}${j}`} label={`${tt("impact")}: ${tt(`impact_${i + 1}`)} × ${tt("urgency")}: ${tt(`urgency_${j + 1}`)}`} value={v}
            onChange={(nv) => setM(m.map((r, a) => r.map((x, b) => (a === i && b === j ? nv : x))))} options={["1", "2", "3", "4"].map((p) => ({ value: p, label: tp(`p${p}`) }))} />)))}</div>
        <div className="mt-4" aria-live="polite">{msg && <Notice kind={msg.kind}>{msg.text}</Notice>}</div>
        <div className="mt-4"><Button type="button" disabled={busy} onClick={save}>{tc("save")}</Button></div>
      </Card>}
    </>
  );
}
