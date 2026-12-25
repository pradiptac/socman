import type { Metadata } from "next";

import { Committees } from "@/features/governance/committees";

export const metadata: Metadata = { title: "Committees" };

export default function Page() {
  return <Committees />;
}
