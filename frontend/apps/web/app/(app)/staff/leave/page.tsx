import { StaffLeave } from "@/features/staff/leave";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Leave");

export default function Page() {
  return <StaffLeave />;
}
