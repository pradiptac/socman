import { Letters } from "@/features/letters/letters";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Letters");

export default function Page() {
  return <Letters />;
}
