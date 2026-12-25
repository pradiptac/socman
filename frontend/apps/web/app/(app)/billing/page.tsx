import type { Metadata } from "next";

import { Billing } from "@/features/finance/billing";

export const metadata: Metadata = { title: "Monthly bills" };

export default function Page() {
  return <Billing />;
}
