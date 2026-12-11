"use client";
import { useMemo } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { useApi } from "@/lib/useApi";
import { flattenCategories, type CategoryNode, type TicketConfig, type TicketStatus, type Priority } from "@/lib/tickets";
import { PriorityBadge, StatusBadge } from "../ui";

export function StatusTag({ status }: { status: TicketStatus }) {
  const t = useTranslations("data.status");
  return <StatusBadge status={status} label={t(status)} />;
}
export function PriorityTag({ priority }: { priority: Priority }) {
  const t = useTranslations("data.priority");
  const key = `p${priority}` as "p1" | "p2" | "p3" | "p4";
  return <PriorityBadge priority={key} label={t(key)} />;
}

export function useTicketConfig() { return useApi<TicketConfig>("/api/ticket-config"); }

export function useCategoryOptions() {
  const { locale } = useParams<{ locale: string }>();
  const { data, loading, error } = useApi<{ data: CategoryNode[] }>("/api/categories");
  const tree = data?.data ?? [];
  const options = useMemo(() => flattenCategories(tree, locale), [tree, locale]);
  return { tree, options, loading, error };
}

import { useCallback, useState } from "react";
import { messageFor } from "@/lib/format";

/** Pembungkus mutasi: busy + pesan galat (i18n) + callback sukses. */
export function useAction() {
  const te = useTranslations("errors");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const run = useCallback(async (fn: () => Promise<unknown>, onOk?: () => void) => {
    setBusy(true); setErr("");
    try { await fn(); onOk?.(); return true; } catch (e) { setErr(messageFor(e, te)); return false; } finally { setBusy(false); }
  }, [te]);
  return { busy, err, run, setErr };
}
