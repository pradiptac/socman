import type { Metadata } from "next";

import { Parcels } from "@/features/gate/parcels";

export const metadata: Metadata = { title: "Parcels" };

export default function Page() {
  return <Parcels />;
}
