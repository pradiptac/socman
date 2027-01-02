import { OwnBills } from "@/features/finance/own-bills";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your bills");

export default function Page() {
  return <OwnBills />;
}
