import { Blocklist } from "@/features/gate/blocklist";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Not let in");

export default function Page() {
  return <Blocklist />;
}
