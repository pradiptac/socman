import { Wording } from "@/features/messages/office";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Wording of messages");

export default function Page() {
  return <Wording />;
}
