import type { Metadata } from "next";

import { Roster } from "@/features/staff/roster";

export const metadata: Metadata = { title: "Roster" };

export default function Page() {
  return <Roster />;
}
