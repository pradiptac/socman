import { VendorHome } from "@/features/purchasing/portal";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Orders and bills");

export default function Page() {
  return <VendorHome />;
}
