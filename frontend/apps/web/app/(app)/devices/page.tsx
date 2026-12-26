import { Devices } from "@/features/devices/devices";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Devices");

export default function Page() {
  return <Devices />;
}
