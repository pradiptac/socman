import { Gates } from "@/features/gate/gates";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Gates");

export default function Page() {
  return <Gates />;
}
