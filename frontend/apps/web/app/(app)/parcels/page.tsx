import { Parcels } from "@/features/gate/parcels";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Parcels");

export default function Page() {
  return <Parcels />;
}
