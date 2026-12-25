import type { Metadata } from "next";

import { Book } from "@/features/clubs/book";

export const metadata: Metadata = { title: "Book a place" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/book">) {
  return <Book id={(await params).clubId} />;
}
