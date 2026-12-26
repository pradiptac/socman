import { MyBills } from "@/features/finance/dues";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your bills");

export default function Page() {
  return <MyBills />;
}
