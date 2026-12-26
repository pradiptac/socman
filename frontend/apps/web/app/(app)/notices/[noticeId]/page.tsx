import { NoticeDetails } from "@/features/governance/notices";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Notice");

export default async function Page({ params }: PageProps<"/notices/[noticeId]">) {
  return <NoticeDetails id={(await params).noticeId} />;
}
