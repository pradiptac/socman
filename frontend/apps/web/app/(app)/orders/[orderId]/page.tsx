import type { Metadata } from "next";

import { OrderDetails } from "@/features/clubs/orders";

export const metadata: Metadata = { title: "Order" };

export default async function Page({ params }: PageProps<"/orders/[orderId]">) {
  return <OrderDetails id={(await params).orderId} />;
}
