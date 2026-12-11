"use client";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Link } from "@/i18n/navigation";
import type { Page } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDateTime, messageFor } from "@/lib/format";
import { isStaff, type TicketSummary } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { Card, Notice, PageTitle, Spinner } from "../ui";
import { PriorityTag, StatusTag } from "./shared";

const ACTIVE = "status=new,open,pending&sort=updated_at&dir=desc&per_page=5";

function Block({ title, path, href, empty }: { title: string; path: string; href: string; empty: string }) {
  const t = useTranslations("home");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { locale } = useParams<{ locale: string }>();
  const { data, loading, error, reload } = useApi<Page<TicketSummary>>(path);
  return (
    <Card title={`${title}${data ? ` (${data.meta.total})` : ""}`} actions={<Link href={href} className="text-sm font-medium text-primary underline">{t("viewAll")}</Link>}>
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {data && data.data.length === 0 && <p className="text-sm text-muted">{empty}</p>}
      <ul className="space-y-2">{data?.data.map((x) => (
        <li key={x.id} className="flex flex-wrap items-center gap-2 border-b border-line/30 pb-2 text-sm last:border-0">
          <span className="font-mono text-xs text-muted">{x.number}</span>
          <Link href={`/tickets/${x.id}`} className="min-w-0 flex-1 font-medium text-primary underline">{x.title}</Link>
          <StatusTag status={x.status} /><PriorityTag priority={x.priority} /><span className="text-xs text-muted">{formatDateTime(x.updated_at, locale)}</span>
        </li>))}</ul>
    </Card>
  );
}

export function HomeDashboard() {
  const t = useTranslations("home");
  const tr = useTranslations("roles");
  const { user } = useAuth();
  if (!user) return null;
  const staff = isStaff(user.role);
  return (
    <>
      <PageTitle title={t("welcome", { name: user.name })} lead={t("role", { role: tr(user.role) })}
        actions={<Link href="/tickets/new" className="rounded-md border-2 border-primary bg-primary px-5 py-2.5 font-semibold text-on-primary">{t("createTicket")}</Link>} />
      <div className="grid gap-6 lg:grid-cols-2">
        {staff ? <>
          <Block title={t("assignedToMe")} path={`/api/tickets?assignee_id=me&${ACTIVE}`} href="/tickets?assignee_id=me&status=new,open,pending" empty={t("emptyAssigned")} />
          <Block title={t("unassigned")} path={`/api/tickets?assignee_id=none&${ACTIVE}`} href="/tickets?assignee_id=none&status=new,open,pending" empty={t("emptyUnassigned")} />
          <Block title={t("myRequests")} path={`/api/tickets?mine=1&${ACTIVE}`} href="/tickets?mine=1" empty={t("emptyMine")} />
        </> : <>
          <Block title={t("myTickets")} path={`/api/tickets?mine=1&${ACTIVE}`} href="/tickets?mine=1&status=new,open,pending" empty={t("emptyMine")} />
          <Block title={t("waitingForMe")} path="/api/tickets?mine=1&status=pending&per_page=5" href="/tickets?mine=1&status=pending" empty={t("emptyWaiting")} />
        </>}
      </div>
    </>
  );
}
