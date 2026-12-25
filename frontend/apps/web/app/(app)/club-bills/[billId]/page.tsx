import type { Metadata } from "next";

import { ClubBillDetails } from "@/features/clubs/bill";

export const metadata: Metadata = { title: "Bill" };

export default async function Page({ params }: PageProps<"/club-bills/[billId]">) {
  return <ClubBillDetails id={(await params).billId} />;
}
