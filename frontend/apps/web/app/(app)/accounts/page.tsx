import type { Metadata } from "next";

import { Accounts } from "@/features/accounts/accounts";

export const metadata: Metadata = { title: "Customer accounts" };

export default function Page() {
  return <Accounts />;
}
