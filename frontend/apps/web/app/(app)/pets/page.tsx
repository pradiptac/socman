import { Pets } from "@/features/pets/pets";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Pets");

export default function Page() {
  return <Pets />;
}
