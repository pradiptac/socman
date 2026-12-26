import { ChooseLanguage } from "@/features/account/language";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Language");

export default function Page() {
  return <ChooseLanguage />;
}
