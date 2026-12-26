import { Notices } from "@/features/governance/notices";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Notices");

export default function Page() {
  return <Notices />;
}
