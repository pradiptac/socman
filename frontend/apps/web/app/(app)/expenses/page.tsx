import { Expenses } from "@/features/finance/expenses";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Expenses");

export default function Page() {
  return <Expenses />;
}
