import { PaymentReports } from "@/features/finance/claims";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported payments");

export default function Page() {
  return <PaymentReports />;
}
