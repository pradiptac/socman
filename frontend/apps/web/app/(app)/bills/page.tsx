import { Bills } from "@/features/finance/bill";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bills");

export default function Page() {
  return <Bills />;
}
