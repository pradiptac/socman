import type { Metadata } from "next";

import { Parts } from "@/features/maintenance/parts";

export const metadata: Metadata = { title: "Spare parts" };

export default function Page() {
  return <Parts />;
}
