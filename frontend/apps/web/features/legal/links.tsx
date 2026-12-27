"use client";

import Link from "next/link";

import { t } from "@/lib/language";

/** For people who are not signed in. The app stores ask that both can be reached without an account. */
export function LegalLinks() {
  return (
    <p className="mt-4 flex flex-wrap gap-x-6 gap-y-2 text-sm">
      <Link href="/privacy" className="link">
        {t("Privacy")}
      </Link>
      <Link href="/delete-account" className="link">
        {t("Delete your account")}
      </Link>
    </p>
  );
}
