import { ManagedSocieties } from "@/features/management/managed-societies";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Societies of other accounts");

export default function Page() {
  return <ManagedSocieties />;
}
