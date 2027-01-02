import { OrderDetails } from "@/features/market/order";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Order");

export default async function Page({ params }: PageProps<"/shop-orders/[shopOrderId]">) {
  return <OrderDetails id={(await params).shopOrderId} />;
}
