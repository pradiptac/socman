import type { Metadata } from "next";

import { Members } from "@/features/clubs/members";

export const metadata: Metadata = { title: "Members" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/members">) {
  return <Members id={(await params).clubId} />;
}
