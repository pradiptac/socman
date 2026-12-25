import type { Metadata } from "next";

import { Meetings } from "@/features/governance/meetings";

export const metadata: Metadata = { title: "Meetings" };

export default function Page() {
  return <Meetings />;
}
