import type { Metadata } from "next";

import { AccountDetails } from "@/features/accounts/account-details";

export const metadata: Metadata = { title: "Customer account" };

export default async function Page({ params }: PageProps<"/accounts/[accountId]">) {
  return <AccountDetails id={(await params).accountId} />;
}
