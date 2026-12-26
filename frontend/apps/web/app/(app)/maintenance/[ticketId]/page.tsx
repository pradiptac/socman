import { TicketDetails } from "@/features/maintenance/ticket-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Maintenance request");

export default async function Page({ params }: PageProps<"/maintenance/[ticketId]">) {
  const { ticketId } = await params;
  return <TicketDetails key={ticketId} id={ticketId} />;
}
