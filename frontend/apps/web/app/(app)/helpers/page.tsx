import type { Metadata } from "next";

import { Helpers } from "@/features/visitors/helpers";

export const metadata: Metadata = { title: "Household help" };

export default function Page() {
  return <Helpers />;
}
