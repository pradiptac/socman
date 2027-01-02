import { ShopDetails } from "@/features/market/shop";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Small shop");

export default async function Page({ params }: PageProps<"/shops/[shopId]">) {
  return <ShopDetails id={(await params).shopId} />;
}
