import { PatrolRouteDetails } from "@/features/patrols/route";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Patrol");

export default async function Page({ params }: PageProps<"/patrols/[patrolRouteId]">) {
  return <PatrolRouteDetails id={(await params).patrolRouteId} />;
}
