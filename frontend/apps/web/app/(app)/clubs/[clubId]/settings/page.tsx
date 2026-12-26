import { ClubSettings } from "@/features/clubs/settings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Club settings");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/settings">) {
  return <ClubSettings id={(await params).clubId} />;
}
