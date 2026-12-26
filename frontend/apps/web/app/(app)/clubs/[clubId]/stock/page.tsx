import type { Metadata } from "next";

import { ClubStock } from "@/features/clubs/stock";

export const metadata: Metadata = { title: "Stock" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/stock">) {
  return <ClubStock id={(await params).clubId} />;
}
