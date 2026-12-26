import { Orders } from "@/features/clubs/orders";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Orders");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/orders">) {
  return <Orders id={(await params).clubId} />;
}
