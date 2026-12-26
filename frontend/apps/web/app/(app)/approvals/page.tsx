import { Approvals } from "@/features/governance/approvals";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Approvals");

export default function Page() {
  return <Approvals />;
}
