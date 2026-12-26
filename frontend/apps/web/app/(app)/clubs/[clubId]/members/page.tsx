import { Members } from "@/features/clubs/members";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Members");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/members">) {
  return <Members id={(await params).clubId} />;
}
