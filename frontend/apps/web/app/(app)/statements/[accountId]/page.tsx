import { AccountLedger } from "@/features/finance/statements";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Account");

export default async function Page({ params }: PageProps<"/statements/[accountId]">) {
  return <AccountLedger id={(await params).accountId} />;
}
