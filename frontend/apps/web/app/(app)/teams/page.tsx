import { Teams } from "@/features/maintenance/teams";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Teams");

export default function Page() {
  return <Teams />;
}
