import type { Metadata } from "next";

import { MeetingDetails } from "@/features/governance/meetings";

export const metadata: Metadata = { title: "Meeting" };

export default async function Page({ params }: PageProps<"/meetings/[meetingId]">) {
  return <MeetingDetails id={(await params).meetingId} />;
}
