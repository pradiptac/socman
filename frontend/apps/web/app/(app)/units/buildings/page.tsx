import { Buildings } from "@/features/property/buildings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Buildings");

export default function Page() {
  return <Buildings />;
}
