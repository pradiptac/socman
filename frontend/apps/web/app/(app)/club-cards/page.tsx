import { ClubCards } from "@/features/clubs/check";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Club cards");

export default function Page() {
  return <ClubCards />;
}
