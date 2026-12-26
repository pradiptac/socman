import { Book } from "@/features/clubs/book";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Book a place");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/book">) {
  return <Book id={(await params).clubId} />;
}
