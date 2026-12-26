import { MeetingDetails } from "@/features/governance/meetings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Meeting");

export default async function Page({ params }: PageProps<"/meetings/[meetingId]">) {
  return <MeetingDetails id={(await params).meetingId} />;
}
