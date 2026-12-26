import { EventDetails } from "@/features/clubs/event";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Event or class");

export default async function Page({ params }: PageProps<"/club-events/[eventId]">) {
  return <EventDetails id={(await params).eventId} />;
}
