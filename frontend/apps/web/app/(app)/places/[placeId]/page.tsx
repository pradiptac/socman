import { PlaceDetails } from "@/features/places/place";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Shared place");

export default async function Page({ params }: PageProps<"/places/[placeId]">) {
  const { placeId } = await params;
  return <PlaceDetails id={placeId} />;
}
