import { Payroll } from "@/features/staff/payroll";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Pay");

export default function Page() {
  return <Payroll />;
}
