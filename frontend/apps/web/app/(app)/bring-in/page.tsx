import { BringIn } from "@/features/intake/bring-in";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bring in lists");

export default function Page() {
  return <BringIn />;
}
