import { BudgetScreen } from "@/features/finance/budget";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Budget");

export default function Page() {
  return <BudgetScreen />;
}
