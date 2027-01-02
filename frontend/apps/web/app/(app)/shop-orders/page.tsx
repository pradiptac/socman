import { ShopOrders } from "@/features/market/orders";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Orders");

export default function Page() {
  return <ShopOrders />;
}
