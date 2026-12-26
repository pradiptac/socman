import type { Metadata } from "next";

import { Parking } from "@/features/property/parking";

export const metadata: Metadata = { title: "Parking" };

export default function Page() {
  return <Parking />;
}
