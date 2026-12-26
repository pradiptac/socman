import { Bank } from "@/features/finance/bank";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bank and cash");

export default function Page() {
  return <Bank />;
}
