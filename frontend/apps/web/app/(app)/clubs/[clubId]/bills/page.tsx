import type { Metadata } from "next";

import { ClubBills } from "@/features/clubs/bills";

export const metadata: Metadata = { title: "Club bills" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/bills">) {
  return <ClubBills id={(await params).clubId} />;
}
