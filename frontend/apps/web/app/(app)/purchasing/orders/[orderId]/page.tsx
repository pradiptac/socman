import { OrderDetails } from "@/features/purchasing/orders";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Order");

export default async function Page({ params }: PageProps<"/purchasing/orders/[orderId]">) {
  return <OrderDetails id={(await params).orderId} />;
}
