import type { Metadata } from "next";

import { BillDetails } from "@/features/finance/bill";

export const metadata: Metadata = { title: "Bill" };

export default async function Page({ params }: PageProps<"/bills/[billId]">) {
  return <BillDetails id={(await params).billId} />;
}
