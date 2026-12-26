import { PatrolRoundDetails } from "@/features/patrols/round";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Round");

export default async function Page({ params }: PageProps<"/patrol-rounds/[patrolRoundId]">) {
  return <PatrolRoundDetails id={(await params).patrolRoundId} />;
}
