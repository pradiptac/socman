import { OrderDetails } from "@/features/clubs/orders";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Order");

export default async function Page({ params }: PageProps<"/orders/[orderId]">) {
  return <OrderDetails id={(await params).orderId} />;
}
