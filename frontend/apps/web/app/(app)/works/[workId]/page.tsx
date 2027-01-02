import { WorkDetails } from "@/features/works/work";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Renovation work");

export default async function Page({ params }: PageProps<"/works/[workId]">) {
  return <WorkDetails id={(await params).workId} />;
}
