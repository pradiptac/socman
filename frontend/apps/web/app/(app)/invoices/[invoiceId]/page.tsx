import type { Metadata } from "next";

import { InvoiceDetails } from "@/features/subscription/invoice";

export const metadata: Metadata = { title: "Invoice" };

export default async function Page({ params }: PageProps<"/invoices/[invoiceId]">) {
  return <InvoiceDetails id={(await params).invoiceId} staff />;
}
