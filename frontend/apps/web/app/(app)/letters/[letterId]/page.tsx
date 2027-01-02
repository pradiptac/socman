import { LetterDetails } from "@/features/letters/letter";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Letter");

export default async function Page({ params }: PageProps<"/letters/[letterId]">) {
  return <LetterDetails id={(await params).letterId} />;
}
