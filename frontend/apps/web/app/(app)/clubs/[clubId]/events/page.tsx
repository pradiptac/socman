import type { Metadata } from "next";

import { Events } from "@/features/clubs/events";

export const metadata: Metadata = { title: "Events and classes" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/events">) {
  return <Events id={(await params).clubId} />;
}
