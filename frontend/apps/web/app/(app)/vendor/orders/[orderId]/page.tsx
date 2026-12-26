import { VendorOrder } from "@/features/purchasing/portal";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Order");

export default async function Page({ params }: PageProps<"/vendor/orders/[orderId]">) {
  return <VendorOrder id={(await params).orderId} />;
}
