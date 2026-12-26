import { AllInvoices } from "@/features/subscription/invoice";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Invoices");

export default function Page() {
  return <AllInvoices />;
}
