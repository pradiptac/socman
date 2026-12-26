import type { Metadata } from "next";

import { OrderDetails } from "@/features/purchasing/orders";

export const metadata: Metadata = { title: "Order" };

export default async function Page({ params }: PageProps<"/purchasing/orders/[orderId]">) {
  return <OrderDetails id={(await params).orderId} />;
}
