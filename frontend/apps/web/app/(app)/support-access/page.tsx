import { SupportDecisions } from "@/features/support/support";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Support access");

export default function Page() {
  return <SupportDecisions />;
}
