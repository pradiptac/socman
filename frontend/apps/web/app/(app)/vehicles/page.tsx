import type { Metadata } from "next";

import { Vehicles } from "@/features/residents/vehicles";

export const metadata: Metadata = { title: "Vehicles" };

export default function Page() {
  return <Vehicles />;
}
