import { Billing } from "@/features/finance/billing";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Monthly bills");

export default function Page() {
  return <Billing />;
}
