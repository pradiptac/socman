import { Installations } from "@/features/installations/installations";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Installations");

export default function Page() {
  return <Installations />;
}
