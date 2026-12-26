import { IncidentDetails } from "@/features/gate/incidents";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Incident");

export default async function Page({ params }: PageProps<"/incidents/[incidentId]">) {
  return <IncidentDetails id={(await params).incidentId} />;
}
