"use client";

import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";

import { ApiError } from "@/lib/api/client";
import { speak, t, type Language } from "@/lib/language";
import { followOtherTabs, meKey } from "@/lib/session";

/** These answers mean that the profile on screen is out of date, so the shell must look again. */
const profileChanged = new Set([
  "UNAUTHENTICATED",
  "MFA_REQUIRED",
  "ACCOUNT_SUSPENDED",
  "NOT_IN_PLAN",
  "SUPPORT_READ_ONLY",
  "FORBIDDEN",
]);

function createQueryClient(): QueryClient {
  const onError = (error: Error) => {
    if (error instanceof ApiError && profileChanged.has(error.code)) {
      void client.invalidateQueries({ queryKey: meKey });
    }
  };
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // Only an unreachable or failing server is worth asking again.
        retry: (count, error) =>
          count < 2 && error instanceof ApiError && (error.status === 0 || error.status >= 500),
      },
    },
  });
  return client;
}

/** Stands above every screen of a trial (docs/runbooks/trial.md). */
function TrialStrip() {
  return (
    <aside
      aria-label={t("Trial")}
      className="bg-sun-soft px-4 py-1.5 text-center text-sm font-medium text-sun print:hidden"
    >
      {t("This is a trial. Everything in it is invented. Do not enter real people or real money.")}
    </aside>
  );
}

export function Providers(props: { language: Language; trial: boolean; children: ReactNode }) {
  const { language, trial, children } = props;
  // The words come before the screens, which then never show in one language and jump to another.
  const [ready, setReady] = useState(language === "en");
  useEffect(() => {
    if (language === "en") return;
    // Without the words the screens still work, in English.
    void speak(language)
      .catch(() => {})
      .then(() => setReady(true));
  }, [language]);
  const [client] = useState(createQueryClient);
  useEffect(followOtherTabs, []);
  useEffect(() => {
    // In development it would get in the way of reloading. Without it only the offline page is missing.
    if (process.env.NODE_ENV === "production") {
      navigator.serviceWorker?.register("/sw.js").catch(() => {});
    }
  }, []);
  return (
    <QueryClientProvider client={client}>
      {ready && trial && <TrialStrip />}
      {ready && children}
    </QueryClientProvider>
  );
}
