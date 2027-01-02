import { CheckLetter } from "@/features/letters/check";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Is this letter genuine?");

export default function Page() {
  return <CheckLetter />;
}
