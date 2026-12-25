import type { Metadata } from "next";

import { ClubCards } from "@/features/clubs/check";

export const metadata: Metadata = { title: "Club cards" };

export default function Page() {
  return <ClubCards />;
}
