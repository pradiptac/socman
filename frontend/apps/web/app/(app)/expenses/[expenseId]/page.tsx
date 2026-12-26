import { ExpenseDetails } from "@/features/finance/expenses";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Expense");

export default async function Page({ params }: PageProps<"/expenses/[expenseId]">) {
  return <ExpenseDetails id={(await params).expenseId} />;
}
