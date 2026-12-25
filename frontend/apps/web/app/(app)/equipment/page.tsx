import type { Metadata } from "next";

import { Equipment } from "@/features/maintenance/equipment";

export const metadata: Metadata = { title: "Equipment" };

export default function Page() {
  return <Equipment />;
}
