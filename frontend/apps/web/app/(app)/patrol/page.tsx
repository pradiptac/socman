import type { Metadata } from "next";

import { PatrolWalk } from "@/features/patrols/walk";

export const metadata: Metadata = { title: "Patrol" };

export default function Page() {
  return <PatrolWalk />;
}
