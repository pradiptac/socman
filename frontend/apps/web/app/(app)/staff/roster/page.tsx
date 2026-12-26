import { Roster } from "@/features/staff/roster";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Roster");

export default function Page() {
  return <Roster />;
}
