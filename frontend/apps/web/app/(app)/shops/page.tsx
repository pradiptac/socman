import { Shops } from "@/features/market/shops";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Small shops");

export default function Page() {
  return <Shops />;
}
