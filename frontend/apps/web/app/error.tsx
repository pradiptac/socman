"use client";

import { Button } from "@/components/ui";
import { t } from "@/lib/language";

export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <main className="mx-auto max-w-xl space-y-4 px-6 py-24">
      <h1>{t("This page stopped working")}</h1>
      <p>{t("Nothing you saved is lost. Try again, or reload the page if it happens twice.")}</p>
      <Button variant="primary" onClick={reset}>
        {t("Try again")}
      </Button>
    </main>
  );
}
