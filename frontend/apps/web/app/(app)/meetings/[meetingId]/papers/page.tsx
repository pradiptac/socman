import { Papers } from "@/features/governance/papers";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Papers for the meeting");

export default async function Page({ params }: PageProps<"/meetings/[meetingId]/papers">) {
  return <Papers id={(await params).meetingId} />;
}
