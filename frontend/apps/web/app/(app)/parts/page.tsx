import { Parts } from "@/features/maintenance/parts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Spare parts");

export default function Page() {
  return <Parts />;
}
