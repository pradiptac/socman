import type { Metadata } from "next";

import { StaffAttendance } from "@/features/staff/attendance";

export const metadata: Metadata = { title: "Attendance" };

export default function Page() {
  return <StaffAttendance />;
}
