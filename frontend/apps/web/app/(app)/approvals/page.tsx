import type { Metadata } from "next";

import { Approvals } from "@/features/governance/approvals";

export const metadata: Metadata = { title: "Approvals" };

export default function Page() {
  return <Approvals />;
}
