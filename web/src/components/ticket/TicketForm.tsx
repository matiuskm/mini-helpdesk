"use client";
import { useMemo, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Link, useRouter } from "@/i18n/navigation";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { fieldMessages, messageFor } from "@/lib/format";
import { TICKET_TYPES, categoryName, computePriority, isStaff, type Level, type Ticket } from "@/lib/tickets";
import { AttachmentPicker, batchHasProblem } from "../AttachmentPicker";
import { UploadRunner } from "../UploadRunner";
import { MarkdownEditor } from "../MarkdownEditor";
import { UserPicker, type PickedUser } from "../UserPicker";
import { Button, Card, Checkbox, Notice, PageTitle, SelectField, Spinner, TextField } from "../ui";
import { PriorityTag, useCategoryOptions, useTicketConfig } from "./shared";

export function TicketForm() {
  const t = useTranslations("ticketForm");
  const tt = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const tp = useTranslations("data.priority");
  const router = useRouter();
  const { locale } = useParams<{ locale: string }>();
  const { user } = useAuth();
  const staff = isStaff(user?.role);
  const cfg = useTicketConfig();
  const { tree } = useCategoryOptions();

  const [type, setType] = useState("incident");
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [parent, setParent] = useState("");
  const [child, setChild] = useState("");
  const [impact, setImpact] = useState<Level>(2);
  const [urgency, setUrgency] = useState<Level>(2);
  const [location, setLocation] = useState(user?.location ?? "");
  const [tags, setTags] = useState("");
  const [watchers, setWatchers] = useState("");
  const [requester, setRequester] = useState<PickedUser | null>(null);
  const [override, setOverride] = useState(false);
  const [prio, setPrio] = useState("3");
  const [prioReason, setPrioReason] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [after, setAfter] = useState<{ id: string; problems: string[]; uploading: boolean } | null>(null);
  const [sent, setSent] = useState<File[]>([]);

  const computed = useMemo(() => computePriority(cfg.data?.priority_matrix, impact, urgency), [cfg.data, impact, urgency]);
  const children = tree.find((c) => c.id === parent)?.children ?? [];
  const lv = (n: string) => [1, 2, 3].map((v) => ({ value: String(v), label: t(`${n}_${v}`) }));
  const categoryId = child || parent;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setFields({});
    if (batchHasProblem(files)) { setErr(t("fixFiles")); return; }
    setBusy(true);
    const body: Record<string, unknown> = { type, title: title.trim(), description: desc, category_id: categoryId || undefined, impact, urgency, location: location.trim() || undefined };
    if (staff) {
      if (requester) body.requester_id = requester.id;
      if (tags.trim()) body.tags = tags.split(",").map((x) => x.trim()).filter(Boolean);
      if (override) { body.priority = Number(prio); body.priority_reason = prioReason.trim(); }
    }
    try {
      const r = await api<{ ticket: Ticket }>("/api/tickets", { method: "POST", body });
      const id = r.ticket.id, problems: string[] = [];
      for (const w of watchers.split(/[,\s;]+/).filter(Boolean)) {
        try { await api(`/api/tickets/${id}/watchers`, { method: "POST", body: { email: w } }); } catch (x) { problems.push(`${t("watcherFailed")}: ${w} (${messageFor(x, te)})`); }
      }
      if (files.length > 0) { setSent(files); setAfter({ id, problems, uploading: true }); }
      else if (problems.length === 0) router.replace(`/tickets/${id}`); else setAfter({ id, problems, uploading: false });
    } catch (x) {
      setFields(fieldMessages(x, tf));
      setErr(x instanceof ApiError && x.status === 422 ? te("validation") : messageFor(x, te));
    } finally { setBusy(false); }
  }

  if (after?.uploading) {
    const finish = () => (after.problems.length === 0 ? router.replace(`/tickets/${after.id}`) : setAfter({ ...after, uploading: false }));
    return <Card title={t("uploadingTitle")}><p className="mb-3 text-sm">{t("created")}</p><UploadRunner ticketId={after.id} files={sent} onDone={finish} onSkip={finish} /></Card>;
  }
  if (after) {
    return (
      <Card title={t("createdWithProblems")}>
        <Notice kind="info"><ul className="list-disc pl-5">{after.problems.map((p, i) => <li key={i}>{p}</li>)}</ul></Notice>
        <p className="mt-4"><Link href={`/tickets/${after.id}`} className="font-semibold text-primary underline">{t("openTicket")}</Link></p>
      </Card>
    );
  }
  if (cfg.loading && !cfg.data) return <Spinner label={tc("loading")} />;

  return (
    <>
      <PageTitle title={t("title")} lead={t("lead")} />
      <form onSubmit={submit} className="space-y-5" noValidate>
        <Card>
          <div className="grid gap-4 sm:grid-cols-2">
            <SelectField label={t("type")} value={type} onChange={setType} options={TICKET_TYPES.map((x) => ({ value: x, label: tt(`type_${x}`) }))} error={fields.type} />
            <div className="sm:col-span-2"><TextField label={t("subject")} value={title} onChange={setTitle} required maxLength={150} error={fields.title} hint={t("subjectHint", { count: title.length })} /></div>
            <div className="sm:col-span-2"><MarkdownEditor label={t("description")} value={desc} onChange={setDesc} required error={fields.description} rows={8} /></div>
            <SelectField label={t("category")} value={parent} onChange={(v) => { setParent(v); setChild(""); }} error={fields.category_id}
              options={[{ value: "", label: t("chooseCategory") }, ...tree.map((c) => ({ value: c.id, label: categoryName(c, locale) }))]} />
            <SelectField label={t("subcategory")} value={child} onChange={setChild} disabled={children.length === 0}
              options={[{ value: "", label: t("chooseSub") }, ...children.map((c) => ({ value: c.id, label: categoryName(c, locale) }))]} />
          </div>
        </Card>
        <Card title={t("priorityTitle")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <div><SelectField label={t("impact")} value={String(impact)} onChange={(v) => setImpact(Number(v) as Level)} options={lv("impact")} error={fields.impact} /><p className="mt-1 text-sm text-muted">{t("impactHelp")}</p></div>
            <div><SelectField label={t("urgency")} value={String(urgency)} onChange={(v) => setUrgency(Number(v) as Level)} options={lv("urgency")} error={fields.urgency} /><p className="mt-1 text-sm text-muted">{t("urgencyHelp")}</p></div>
          </div>
          <p className="mt-4 flex flex-wrap items-center gap-2 text-sm" role="status" aria-live="polite">
            <span className="font-medium">{t("resultPriority")}:</span>{computed ? <PriorityTag priority={computed} /> : <span className="text-muted">—</span>}
            {computed && <span className="text-muted">({tp(`p${computed}`)})</span>}
          </p>
          {staff && (
            <div className="mt-4 space-y-3 border-t border-line/40 pt-4">
              <Checkbox label={t("override")} hint={t("overrideHint")} checked={override} onChange={setOverride} />
              {override && <div className="grid gap-3 sm:grid-cols-2">
                <SelectField label={t("overridePriority")} value={prio} onChange={setPrio} options={["1", "2", "3", "4"].map((p) => ({ value: p, label: tp(`p${p}`) }))} />
                <TextField label={t("overrideReason")} value={prioReason} onChange={setPrioReason} required error={fields.priority_reason} />
              </div>}
            </div>
          )}
        </Card>
        <Card>
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField label={t("location")} value={location} onChange={setLocation} maxLength={100} error={fields.location} />
            {staff && <TextField label={t("tags")} value={tags} onChange={setTags} hint={t("tagsHint")} error={fields.tags} />}
            <div className="sm:col-span-2"><TextField label={t("watchers")} value={watchers} onChange={setWatchers} hint={t("watchersHint")} inputMode="email" /></div>
            {staff && <div className="sm:col-span-2"><UserPicker label={t("onBehalf")} value={requester} onPick={setRequester} source="users" placeholder={tt("search")} /><p className="mt-1 text-sm text-muted">{t("onBehalfHint")}</p>{fields.requester_id && <p role="alert" className="text-sm text-danger">{fields.requester_id}</p>}</div>}
            <div className="sm:col-span-2"><AttachmentPicker files={files} onChange={setFiles} disabled={busy} /></div>
          </div>
        </Card>
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex gap-2"><Button type="submit" disabled={busy || !title.trim() || !desc.trim()}>{busy ? t("submitting") : t("submit")}</Button>
          <Link href="/tickets" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{tc("cancel")}</Link></div>
      </form>
    </>
  );
}
