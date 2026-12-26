import { Companies } from "@/features/management/companies";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Companies");

export default function Page() {
  return <Companies />;
}
