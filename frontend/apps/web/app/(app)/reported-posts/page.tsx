import { ReportedPosts } from "@/features/market/reported-posts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported messages");

export default function Page() {
  return <ReportedPosts />;
}
