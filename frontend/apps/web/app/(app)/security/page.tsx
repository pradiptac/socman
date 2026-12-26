import { SignInSecurity } from "@/features/account/sign-in-security";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your sign-in");

export default function Page() {
  return <SignInSecurity />;
}
