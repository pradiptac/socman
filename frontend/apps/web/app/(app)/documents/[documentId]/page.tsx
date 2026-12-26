import { DocumentDetails } from "@/features/documents/documents";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Document");

export default async function Page({ params }: PageProps<"/documents/[documentId]">) {
  return <DocumentDetails id={(await params).documentId} />;
}
