import type { Metadata } from "next";

import { TicketDetails } from "@/features/maintenance/ticket-details";

export const metadata: Metadata = { title: "Maintenance request" };

export default async function Page({ params }: PageProps<"/maintenance/[ticketId]">) {
  const { ticketId } = await params;
  return <TicketDetails key={ticketId} id={ticketId} />;
}
