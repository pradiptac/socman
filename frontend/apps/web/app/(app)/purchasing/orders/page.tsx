import { Orders } from "@/features/purchasing/orders";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Orders");

export default function Page() {
  return <Orders />;
}
