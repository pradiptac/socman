import { Committees } from "@/features/governance/committees";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Committees");

export default function Page() {
  return <Committees />;
}
