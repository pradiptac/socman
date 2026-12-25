import type { Metadata } from "next";

import { Teams } from "@/features/maintenance/teams";

export const metadata: Metadata = { title: "Teams" };

export default function Page() {
  return <Teams />;
}
