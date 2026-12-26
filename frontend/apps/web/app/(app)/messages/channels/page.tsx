import type { Metadata } from "next";

import { MessageChannels } from "@/features/messages/office";

export const metadata: Metadata = { title: "SMS and WhatsApp" };

export default function Page() {
  return <MessageChannels />;
}
