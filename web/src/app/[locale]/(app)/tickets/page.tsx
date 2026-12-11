import { Suspense } from "react";
import { TicketList } from "@/components/ticket/TicketList";

export default function TicketsPage() {
  return <Suspense fallback={null}><TicketList /></Suspense>;
}
