import type { Metadata } from "next";

import { People } from "@/features/staff/people";

export const metadata: Metadata = { title: "Staff" };

export default function Page() {
  return <People />;
}
