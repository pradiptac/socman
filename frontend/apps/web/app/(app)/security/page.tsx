import type { Metadata } from "next";

import { SignInSecurity } from "@/features/account/sign-in-security";

export const metadata: Metadata = { title: "Your sign-in" };

export default function Page() {
  return <SignInSecurity />;
}
