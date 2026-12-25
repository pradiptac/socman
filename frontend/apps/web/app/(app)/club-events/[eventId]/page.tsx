import type { Metadata } from "next";

import { EventDetails } from "@/features/clubs/event";

export const metadata: Metadata = { title: "Event or class" };

export default async function Page({ params }: PageProps<"/club-events/[eventId]">) {
  return <EventDetails id={(await params).eventId} />;
}
