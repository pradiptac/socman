import { StaffAttendance } from "@/features/staff/attendance";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Attendance");

export default function Page() {
  return <StaffAttendance />;
}
