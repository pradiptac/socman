import type { Metadata } from "next";

import { DocumentDetails } from "@/features/documents/documents";

export const metadata: Metadata = { title: "Document" };

export default async function Page({ params }: PageProps<"/documents/[documentId]">) {
  return <DocumentDetails id={(await params).documentId} />;
}
