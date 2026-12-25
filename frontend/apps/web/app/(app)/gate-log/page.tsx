import type { Metadata } from "next";

import { GateLog } from "@/features/gate/gate-log";

export const metadata: Metadata = { title: "Gate log" };

export default function Page() {
  return <GateLog />;
}
