"use client";

import Link from "next/link";

import { Notice } from "@/components/ui";
import { DeletionWords } from "@/features/account/deletion-words";
import { buttonLook } from "@/components/ui";
import { t, tx } from "@/lib/language";

/** The page that the app stores link to. It says the same as the screen in the app, and leads there. */
export function DeleteAccountPage({ done, contact }: { done: boolean; contact?: string }) {
  if (done)
    return (
      <div className="space-y-4">
        <h1>{t("Your account is deleted")}</h1>
        <Notice tone="done">
          {t("You are signed out everywhere. We sent a last email to your address.")}
        </Notice>
        <p>{t("If you live in a society with CommunityOS, its office can invite you again.")}</p>
      </div>
    );
  return (
    <div className="space-y-6">
      <h1>{t("Delete your account")}</h1>
      <p>
        {t(
          "This is for your account with CommunityOS, on the web and in the apps for residents and for the gate.",
        )}
      </p>
      <ol className="list-decimal space-y-2 pl-5">
        <li>{t("Sign in.")}</li>
        <li>{t("Read what happens, and choose “Delete your account”.")}</li>
        <li>{t("Enter your password. The account ends at once.")}</li>
      </ol>
      <p>
        <Link href="/delete-my-account" className={buttonLook("primary")}>
          {t("Sign in and delete it")}
        </Link>
      </p>
      <p>
        {tx(
          "If you forgot your password, <1>choose a new one</1> first.",
          {},
          {
            1: (inner) => (
              <Link href="/forgot-password" className="link">
                {inner}
              </Link>
            ),
          },
        )}
      </p>
      <DeletionWords />
      <p>
        {contact
          ? t("If you cannot sign in, write to {contact}.", { contact })
          : t("If you cannot sign in, ask the office of your society.")}
      </p>
    </div>
  );
}
