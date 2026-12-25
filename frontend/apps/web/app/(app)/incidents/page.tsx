import type { Metadata } from "next";

import { Incidents } from "@/features/gate/incidents";

export const metadata: Metadata = { title: "Incidents" };

export default function Page() {
  return <Incidents />;
}
