import type { Metadata } from "next";

import { StaffLeave } from "@/features/staff/leave";

export const metadata: Metadata = { title: "Leave" };

export default function Page() {
  return <StaffLeave />;
}
