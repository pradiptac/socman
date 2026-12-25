import type { Metadata } from "next";

import { Desk } from "@/features/clubs/desk";

export const metadata: Metadata = { title: "Reception" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/desk">) {
  return <Desk id={(await params).clubId} />;
}
