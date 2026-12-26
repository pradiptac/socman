import type { Metadata } from "next";

import { SupportRequests } from "@/features/support/support";

export const metadata: Metadata = { title: "Support access" };

export default function Page() {
  return <SupportRequests />;
}
