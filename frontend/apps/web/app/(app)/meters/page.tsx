import { Meters } from "@/features/finance/meters";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Meters");

export default function Page() {
  return <Meters />;
}
