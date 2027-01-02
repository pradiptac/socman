import { SocietiesInUse } from "@/features/support/in-use";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Societies in use");

export default function Page() {
  return <SocietiesInUse />;
}
