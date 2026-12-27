import { Privacy } from "@/features/legal/privacy";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Privacy");

export default function Page() {
  return <Privacy contact={process.env.CONTACT_EMAIL} />;
}
