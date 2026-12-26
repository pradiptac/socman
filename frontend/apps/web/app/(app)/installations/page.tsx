import type { Metadata } from "next";

import { Installations } from "@/features/installations/installations";

export const metadata: Metadata = { title: "Installations" };

export default function Page() {
  return <Installations />;
}
