import type { Metadata } from "next";

import { MessageChoices } from "@/features/messages/choices";

export const metadata: Metadata = { title: "How messages reach you" };

export default function Page() {
  return <MessageChoices />;
}
