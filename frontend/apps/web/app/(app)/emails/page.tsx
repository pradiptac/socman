import { MessageChoices } from "@/features/messages/choices";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("How messages reach you");

export default function Page() {
  return <MessageChoices />;
}
