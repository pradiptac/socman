import { PayrollDetails } from "@/features/staff/payroll";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Pay");

export default async function Page({ params }: PageProps<"/staff/payroll/[payrollRunId]">) {
  return <PayrollDetails id={(await params).payrollRunId} />;
}
