import type { Metadata } from "next";

import { Plans } from "@/features/maintenance/plans";

export const metadata: Metadata = { title: "Regular work" };

export default function Page() {
  return <Plans />;
}
