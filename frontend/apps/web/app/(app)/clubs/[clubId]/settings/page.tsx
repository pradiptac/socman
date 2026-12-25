import type { Metadata } from "next";

import { ClubSettings } from "@/features/clubs/settings";

export const metadata: Metadata = { title: "Club settings" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/settings">) {
  return <ClubSettings id={(await params).clubId} />;
}
