import type { Metadata } from "next";

import { AccountLedger } from "@/features/finance/statements";

export const metadata: Metadata = { title: "Account" };

export default async function Page({ params }: PageProps<"/statements/[accountId]">) {
  return <AccountLedger id={(await params).accountId} />;
}
