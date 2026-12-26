import { Deposits } from "@/features/finance/deposits";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Deposits");

export default function Page() {
  return <Deposits />;
}
