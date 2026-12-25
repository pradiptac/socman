import type { Metadata } from "next";

import { Messages } from "@/features/messages/messages";

export const metadata: Metadata = { title: "Messages" };

export default function Page() {
  return <Messages />;
}
