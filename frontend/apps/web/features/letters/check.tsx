"use client";

import { CircleCheck, CircleX } from "lucide-react";
import { useQuery } from "@tanstack/react-query";

import { Facts, Loaded, Notice } from "@/components/ui";
import { isToken, useFragment } from "@/features/visitors/fragment";
import { api, call } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";

/** What somebody sees who scans the code on a letter. It says nothing about the person or the home. */
export function CheckLetter() {
  const code = useFragment();
  if (code === null) return null;
  return (
    <div className="space-y-6">
      <h1>{t("Is this letter genuine?")}</h1>
      {isToken(code) ? (
        <Answer key={code} code={code} />
      ) : (
        <Notice tone="error">{t("This address is not complete. Scan the code again.")}</Notice>
      )}
    </div>
  );
}

function Answer({ code }: { code: string }) {
  const query = useQuery({
    queryKey: ["letter-check", code],
    retry: false,
    queryFn: async () => (await call(api.POST("/letter-checks", { body: { code } }))).data,
  });
  return (
    <Loaded query={query}>
      {(letter) => {
        const valid = letter.state === "valid";
        const Icon = valid ? CircleCheck : CircleX;
        return (
          <div className="space-y-6">
            <p
              role="status"
              className={`flex items-center gap-3 rounded-lg border p-4 text-lg font-semibold ${valid ? "border-primary/25 bg-primary-soft" : "border-warning bg-warning-soft"}`}
            >
              <Icon aria-hidden className="size-7 shrink-0" />
              {
                {
                  valid: t("This letter was issued by {society}, and it is valid.", {
                    society: letter.society,
                  }),
                  expired: t("This letter was issued by {society}, but its time is over.", {
                    society: letter.society,
                  }),
                  cancelled: t("This letter was issued by {society}, but it no longer counts.", {
                    society: letter.society,
                  }),
                }[letter.state]
              }
            </p>
            <Facts
              items={[
                [t("Letter"), letter.title],
                [t("Number"), letter.number],
                [t("Date"), formatDay(letter.issued_on)],
                [
                  t("Valid until"),
                  letter.valid_until ? formatDay(letter.valid_until) : t("No end given"),
                ],
              ]}
            />
            <p>
              {t(
                "Compare the number, the date and the title with the paper. What the letter says is not shown here, to protect the people in it.",
              )}
            </p>
          </div>
        );
      }}
    </Loaded>
  );
}
