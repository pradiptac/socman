import { Units } from "@/features/property/units";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Units");

export default function Page() {
  return <Units />;
}
