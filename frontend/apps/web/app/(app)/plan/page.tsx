import type { Metadata } from "next";

import { PlanAndInvoices } from "@/features/subscription/plan";

export const metadata: Metadata = { title: "Plan and invoices" };

export default function Page() {
  return <PlanAndInvoices />;
}
