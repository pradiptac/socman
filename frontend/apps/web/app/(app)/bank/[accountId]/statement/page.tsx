import { BankStatementLines } from "@/features/finance/bank-lines";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Statement of the bank");

export default async function Page({ params }: PageProps<"/bank/[accountId]/statement">) {
  return <BankStatementLines id={(await params).accountId} />;
}
