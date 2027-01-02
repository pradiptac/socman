import { Handovers } from "@/features/governance/handovers";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Handing over");

export default function Page() {
  return <Handovers />;
}
