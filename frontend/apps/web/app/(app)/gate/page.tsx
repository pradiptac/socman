import type { Metadata } from "next";

import { GateScreen } from "@/features/gate/gate";

export const metadata: Metadata = { title: "Gate" };

export default function Page() {
  return <GateScreen />;
}
