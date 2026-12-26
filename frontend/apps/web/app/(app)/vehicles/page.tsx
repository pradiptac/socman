import { Vehicles } from "@/features/residents/vehicles";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Vehicles");

export default function Page() {
  return <Vehicles />;
}
