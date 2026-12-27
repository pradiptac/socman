import { Talk } from "@/features/market/talk";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Conversation");

export default async function Page({ params }: PageProps<"/advert-talks/[advertTalkId]">) {
  return <Talk id={(await params).advertTalkId} />;
}
