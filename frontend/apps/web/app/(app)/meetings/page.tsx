import { Meetings } from "@/features/governance/meetings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Meetings");

export default function Page() {
  return <Meetings />;
}
