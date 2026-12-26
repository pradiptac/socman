import type { Metadata } from "next";

import { BudgetScreen } from "@/features/finance/budget";

export const metadata: Metadata = { title: "Budget" };

export default function Page() {
  return <BudgetScreen />;
}
