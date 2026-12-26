import type { Metadata } from "next";

import { StaffSettings } from "@/features/staff/settings";

export const metadata: Metadata = { title: "Staff settings" };

export default function Page() {
  return <StaffSettings />;
}
