"use client";

import Link from "next/link";
import { t } from "@/lib/language";

export default function NotFound() {
  return (
    <main className="mx-auto max-w-xl space-y-3 px-6 py-24">
      <h1>{t("There is no page here")}</h1>
      <p>{t("The address may be mistyped, or the page may have moved.")}</p>
      <Link href="/" className="link">
        {t("Go to your workspace")}
      </Link>
    </main>
  );
}
