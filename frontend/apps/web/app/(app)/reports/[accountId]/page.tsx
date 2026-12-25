import type { Metadata } from "next";

import { AccountLedger } from "@/features/finance/reports";

export const metadata: Metadata = { title: "Account" };

export default async function Page({ params }: PageProps<"/reports/[accountId]">) {
  return <AccountLedger id={(await params).accountId} />;
}
