import type { Metadata } from "next";

import { IncidentDetails } from "@/features/gate/incidents";

export const metadata: Metadata = { title: "Incident" };

export default async function Page({ params }: PageProps<"/incidents/[incidentId]">) {
  return <IncidentDetails id={(await params).incidentId} />;
}
