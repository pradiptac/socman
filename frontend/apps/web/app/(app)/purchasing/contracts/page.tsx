import { VendorContracts } from "@/features/purchasing/contracts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Contracts");

export default function Page() {
  return <VendorContracts />;
}
