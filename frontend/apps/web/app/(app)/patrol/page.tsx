import { PatrolWalk } from "@/features/patrols/walk";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Patrol");

export default function Page() {
  return <PatrolWalk />;
}
