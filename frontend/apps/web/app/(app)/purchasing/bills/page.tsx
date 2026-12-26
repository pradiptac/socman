import { Bills } from "@/features/purchasing/bills";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bills of vendors");

export default function Page() {
  return <Bills />;
}
