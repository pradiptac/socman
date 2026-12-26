import type { Metadata } from "next";

import { VendorOrder } from "@/features/purchasing/portal";

export const metadata: Metadata = { title: "Order" };

export default async function Page({ params }: PageProps<"/vendor/orders/[orderId]">) {
  return <VendorOrder id={(await params).orderId} />;
}
