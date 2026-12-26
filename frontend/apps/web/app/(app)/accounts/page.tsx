import { Accounts } from "@/features/accounts/accounts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Customer accounts");

export default function Page() {
  return <Accounts />;
}
