import { Clubs } from "@/features/clubs/clubs";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Clubs");

export default function Page() {
  return <Clubs />;
}
