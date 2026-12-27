import { AdvertDetails } from "@/features/market/advert";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Advert");

export default async function Page({ params }: PageProps<"/adverts/[advertId]">) {
  return <AdvertDetails id={(await params).advertId} />;
}
