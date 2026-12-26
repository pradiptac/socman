import { PlanAndInvoices } from "@/features/subscription/plan";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Plan and invoices");

export default function Page() {
  return <PlanAndInvoices />;
}
