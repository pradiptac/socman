import { Equipment } from "@/features/maintenance/equipment";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Equipment");

export default function Page() {
  return <Equipment />;
}
