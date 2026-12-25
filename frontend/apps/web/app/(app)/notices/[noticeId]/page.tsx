import type { Metadata } from "next";

import { NoticeDetails } from "@/features/governance/notices";

export const metadata: Metadata = { title: "Notice" };

export default async function Page({ params }: PageProps<"/notices/[noticeId]">) {
  return <NoticeDetails id={(await params).noticeId} />;
}
