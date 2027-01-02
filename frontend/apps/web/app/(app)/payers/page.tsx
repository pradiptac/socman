import { Payers } from "@/features/finance/payers";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Shops and others");

export default function Page() {
  return <Payers />;
}
