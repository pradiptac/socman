import type { Metadata } from "next";

import { Work } from "@/features/maintenance/work";

export const metadata: Metadata = { title: "Work" };

export default function Page() {
  return <Work />;
}
