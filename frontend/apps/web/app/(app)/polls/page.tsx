import { Polls } from "@/features/polls/polls";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Polls");

export default function Page() {
  return <Polls />;
}
