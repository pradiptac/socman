import type { Metadata } from "next";

import { MoneyAccountDetails } from "@/features/finance/bank";

export const metadata: Metadata = { title: "Bank and cash" };

export default async function Page({ params }: PageProps<"/bank/[accountId]">) {
  return <MoneyAccountDetails id={(await params).accountId} />;
}
