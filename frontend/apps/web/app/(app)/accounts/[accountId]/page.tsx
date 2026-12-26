import { AccountDetails } from "@/features/accounts/account-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Customer account");

export default async function Page({ params }: PageProps<"/accounts/[accountId]">) {
  return <AccountDetails id={(await params).accountId} />;
}
