import { Messages } from "@/features/messages/messages";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Messages");

export default function Page() {
  return <Messages />;
}
