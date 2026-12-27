import { ReportedPost } from "@/features/market/reported-posts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported messages");

export default async function Page({ params }: PageProps<"/reported-posts/[reportedPostId]">) {
  return <ReportedPost id={(await params).reportedPostId} />;
}
