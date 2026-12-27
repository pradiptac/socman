import { DeleteAccount } from "@/features/account/delete-account";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Delete your account");

export default function Page() {
  return <DeleteAccount />;
}
