import type { Metadata } from "next";

import { ExpenseDetails } from "@/features/finance/expenses";

export const metadata: Metadata = { title: "Expense" };

export default async function Page({ params }: PageProps<"/expenses/[expenseId]">) {
  return <ExpenseDetails id={(await params).expenseId} />;
}
