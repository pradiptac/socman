import type { Metadata } from "next";

import { ClubHome } from "@/features/clubs/club";

export const metadata: Metadata = { title: "Club" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]">) {
  return <ClubHome id={(await params).clubId} />;
}
