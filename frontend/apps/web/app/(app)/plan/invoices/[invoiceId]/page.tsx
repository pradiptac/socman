import { InvoiceDetails } from "@/features/subscription/invoice";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Invoice");

export default async function Page({ params }: PageProps<"/plan/invoices/[invoiceId]">) {
  return <InvoiceDetails id={(await params).invoiceId} />;
}
