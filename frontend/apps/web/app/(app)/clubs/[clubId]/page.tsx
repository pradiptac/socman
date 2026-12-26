import { ClubHome } from "@/features/clubs/club";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Club");

export default async function Page({ params }: PageProps<"/clubs/[clubId]">) {
  return <ClubHome id={(await params).clubId} />;
}
