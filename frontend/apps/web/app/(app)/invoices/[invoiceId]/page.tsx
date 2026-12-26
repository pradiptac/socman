import { InvoiceDetails } from "@/features/subscription/invoice";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Invoice");

export default async function Page({ params }: PageProps<"/invoices/[invoiceId]">) {
  return <InvoiceDetails id={(await params).invoiceId} staff />;
}
