import type { Metadata } from "next";

import { OfflineGate } from "@/features/gate/offline/offline-gate";

export const metadata: Metadata = { title: "Gate without a connection" };

/** Outside the signed-in screens: without a connection nobody can ask who is signed in. */
export default function Page() {
  return <OfflineGate />;
}
