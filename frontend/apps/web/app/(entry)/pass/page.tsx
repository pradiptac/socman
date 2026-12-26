import { PassPage } from "@/features/visitors/pass-page";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your gate pass");

export default function Page() {
  return <PassPage />;
}
