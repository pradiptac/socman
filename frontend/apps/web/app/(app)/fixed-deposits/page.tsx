import { FixedDeposits } from "@/features/finance/fixed-deposits";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Fixed deposits");

export default function Page() {
  return <FixedDeposits />;
}
