import type { Metadata } from "next";

import { BringIn } from "@/features/intake/bring-in";

export const metadata: Metadata = { title: "Bring in lists" };

export default function Page() {
  return <BringIn />;
}
