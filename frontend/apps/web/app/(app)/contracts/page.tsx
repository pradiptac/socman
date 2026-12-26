import { Contracts } from "@/features/maintenance/contracts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Contracts");

export default function Page() {
  return <Contracts />;
}
