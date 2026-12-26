import { Dues } from "@/features/finance/dues";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Dues");

export default function Page() {
  return <Dues />;
}
