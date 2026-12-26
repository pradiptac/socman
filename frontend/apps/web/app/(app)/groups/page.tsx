import { Groups } from "@/features/groups/groups";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Groups");

export default function Page() {
  return <Groups />;
}
