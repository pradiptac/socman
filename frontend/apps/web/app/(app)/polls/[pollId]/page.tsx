import { PollDetails } from "@/features/polls/poll";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Poll");

export default async function Page({ params }: PageProps<"/polls/[pollId]">) {
  return <PollDetails id={(await params).pollId} />;
}
