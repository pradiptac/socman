import type { Metadata } from "next";

import { Payroll } from "@/features/staff/payroll";

export const metadata: Metadata = { title: "Pay" };

export default function Page() {
  return <Payroll />;
}
