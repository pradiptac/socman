import type { Metadata } from "next";

import { CustomerPlan } from "@/features/subscription/plan";

export const metadata: Metadata = { title: "Plan of a customer" };

export default async function Page({ params }: PageProps<"/plan/customers/[customerId]">) {
  return <CustomerPlan id={(await params).customerId} />;
}
