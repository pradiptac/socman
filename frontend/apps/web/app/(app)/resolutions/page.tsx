import type { Metadata } from "next";

import { Resolutions } from "@/features/governance/resolutions";

export const metadata: Metadata = { title: "Resolutions" };

export default function Page() {
  return <Resolutions />;
}
