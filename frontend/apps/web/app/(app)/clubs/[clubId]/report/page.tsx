import type { Metadata } from "next";

import { Report } from "@/features/clubs/report";

export const metadata: Metadata = { title: "Club report" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/report">) {
  return <Report id={(await params).clubId} />;
}
