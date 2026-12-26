import { Delivery } from "@/features/messages/office";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Delivery of messages");

export default function Page() {
  return <Delivery />;
}
