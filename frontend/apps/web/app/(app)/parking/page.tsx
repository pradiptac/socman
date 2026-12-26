import { Parking } from "@/features/property/parking";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Parking");

export default function Page() {
  return <Parking />;
}
