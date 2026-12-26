import type { Metadata } from "next";

import { PayrollDetails } from "@/features/staff/payroll";

export const metadata: Metadata = { title: "Pay" };

export default async function Page({ params }: PageProps<"/staff/payroll/[payrollRunId]">) {
  return <PayrollDetails id={(await params).payrollRunId} />;
}
