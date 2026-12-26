import { MessageChannels } from "@/features/messages/office";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("SMS and WhatsApp");

export default function Page() {
  return <MessageChannels />;
}
