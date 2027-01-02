import { AskPage } from "@/features/visitors/ask-page";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Ask to come in");

export default function Page() {
  return <AskPage />;
}
