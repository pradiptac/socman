import { Incidents } from "@/features/gate/incidents";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Incidents");

export default function Page() {
  return <Incidents />;
}
