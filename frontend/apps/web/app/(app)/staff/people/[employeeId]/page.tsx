import type { Metadata } from "next";

import { EmployeeDetails } from "@/features/staff/employee";

export const metadata: Metadata = { title: "Staff" };

export default async function Page({ params }: PageProps<"/staff/people/[employeeId]">) {
  return <EmployeeDetails id={(await params).employeeId} />;
}
