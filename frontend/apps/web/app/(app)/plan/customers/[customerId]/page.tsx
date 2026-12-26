import { CustomerPlan } from "@/features/subscription/plan";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Plan of a customer");

export default async function Page({ params }: PageProps<"/plan/customers/[customerId]">) {
  return <CustomerPlan id={(await params).customerId} />;
}
