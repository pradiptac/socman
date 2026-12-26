import { Work } from "@/features/maintenance/work";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Work");

export default function Page() {
  return <Work />;
}
