import { Adverts } from "@/features/market/adverts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Buy and sell");

export default function Page() {
  return <Adverts list="things" />;
}
