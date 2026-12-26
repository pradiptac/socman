import type { Metadata } from "next";

import { PatrolRouteDetails } from "@/features/patrols/route";

export const metadata: Metadata = { title: "Patrol" };

export default async function Page({ params }: PageProps<"/patrols/[patrolRouteId]">) {
  return <PatrolRouteDetails id={(await params).patrolRouteId} />;
}
