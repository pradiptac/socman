import { EntryDetails } from "@/features/finance/entries";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Entry");

export default async function Page({ params }: PageProps<"/entries/[entryId]">) {
  return <EntryDetails id={(await params).entryId} />;
}
