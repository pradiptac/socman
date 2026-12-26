import type { Metadata } from "next";

import { SupportDecisions } from "@/features/support/support";

export const metadata: Metadata = { title: "Support access" };

export default function Page() {
  return <SupportDecisions />;
}
