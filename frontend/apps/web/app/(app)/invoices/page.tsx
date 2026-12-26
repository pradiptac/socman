import type { Metadata } from "next";

import { AllInvoices } from "@/features/subscription/invoice";

export const metadata: Metadata = { title: "Invoices" };

export default function Page() {
  return <AllInvoices />;
}
