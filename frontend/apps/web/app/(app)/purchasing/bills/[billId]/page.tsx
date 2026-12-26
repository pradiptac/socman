import type { Metadata } from "next";

import { BillDetails } from "@/features/purchasing/bills";

export const metadata: Metadata = { title: "Bill of a vendor" };

export default async function Page({ params }: PageProps<"/purchasing/bills/[billId]">) {
  return <BillDetails id={(await params).billId} />;
}
