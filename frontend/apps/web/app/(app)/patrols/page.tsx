import { Patrols } from "@/features/patrols/patrols";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Patrols");

export default function Page() {
  return <Patrols />;
}
