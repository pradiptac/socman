import type { Metadata } from "next";

import { Receipt } from "@/features/finance/payments";

export const metadata: Metadata = { title: "Receipt" };

export default async function Page({ params }: PageProps<"/payments/[paymentId]">) {
  return <Receipt id={(await params).paymentId} />;
}
