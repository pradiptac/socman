import type { Metadata } from "next";

import { PatrolRoundDetails } from "@/features/patrols/round";

export const metadata: Metadata = { title: "Round" };

export default async function Page({ params }: PageProps<"/patrol-rounds/[patrolRoundId]">) {
  return <PatrolRoundDetails id={(await params).patrolRoundId} />;
}
