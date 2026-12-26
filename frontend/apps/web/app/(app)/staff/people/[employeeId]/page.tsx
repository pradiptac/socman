import { EmployeeDetails } from "@/features/staff/employee";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Staff");

export default async function Page({ params }: PageProps<"/staff/people/[employeeId]">) {
  return <EmployeeDetails id={(await params).employeeId} />;
}
