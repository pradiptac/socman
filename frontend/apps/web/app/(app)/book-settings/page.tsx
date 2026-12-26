import { BookSettings } from "@/features/finance/settings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Settings of the accounts");

export default function Page() {
  return <BookSettings />;
}
