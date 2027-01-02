import { Wording } from "@/features/letters/wording";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Wording of letters");

export default function Page() {
  return <Wording />;
}
