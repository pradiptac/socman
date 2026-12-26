import { Payments } from "@/features/finance/payments";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Payments");

export default function Page() {
  return <Payments />;
}
