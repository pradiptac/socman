import { MoneyAccountDetails } from "@/features/finance/bank";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bank and cash");

export default async function Page({ params }: PageProps<"/bank/[accountId]">) {
  return <MoneyAccountDetails id={(await params).accountId} />;
}
