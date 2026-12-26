import { ClubStock } from "@/features/clubs/stock";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Stock");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/stock">) {
  return <ClubStock id={(await params).clubId} />;
}
