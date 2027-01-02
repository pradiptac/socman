"use client";

import { useQuery } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";

import { Loaded, Notice } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { dates, t } from "@/lib/language";

import { spaced } from "./code";
import { isToken, useFragment } from "./fragment";

/** What a visitor opens whose pass has a new code each day. The link stays the same. */
export function DayPass() {
  const token = useFragment();
  if (token === null) return null;
  if (!isToken(token)) {
    return <Notice tone="error">{t("This link is not complete. Ask for it again.")}</Notice>;
  }
  return <Today key={token} token={token} />;
}

function Today({ token }: { token: string }) {
  const pass = useQuery({
    queryKey: ["day-pass", token],
    retry: false,
    staleTime: 0,
    // Somebody may leave the page open overnight.
    refetchInterval: (query) => {
      const changes = query.state.data?.changes_at;
      return changes
        ? Math.min(3_600_000, Math.max(5_000, Date.parse(changes) - Date.now() + 2_000))
        : false;
    },
    queryFn: async () => (await call(api.POST("/day-codes/look", { body: { token } }))).data,
  });
  return (
    <Loaded query={pass}>
      {({ society_name, visitor_name, inside, code, from, until, timezone }) => {
        const { format } = dates({
          weekday: "long",
          day: "numeric",
          month: "long",
          hour: "numeric",
          minute: "2-digit",
          timeZone: timezone,
        });
        return (
          <div className="space-y-4 text-center">
            <h1>
              {inside
                ? t("Show this when you leave")
                : code
                  ? t("Show this at the gate")
                  : t("There is no code for today")}
            </h1>
            <p>
              {visitor_name}, {society_name}
            </p>
            {code ? (
              <>
                <QRCodeSVG
                  value={code.token}
                  size={260}
                  marginSize={2}
                  title={t("QR code for the gate")}
                  className="mx-auto h-auto max-w-full"
                />
                <p>
                  <span className="block text-sm text-muted-foreground">{t("Or the digits")}</span>
                  <span className="text-4xl font-bold tracking-wide">{spaced(code.digits)}</span>
                </p>
                {!inside && (
                  <p>
                    {t("It works until {time}.", { time: format(new Date(until)) })}{" "}
                    {t("Tomorrow there is a new one. Open this link again then.")}
                  </p>
                )}
              </>
            ) : (
              <p>
                {t("You are expected next from {time}. Open this link again on that day.", {
                  time: format(new Date(from)),
                })}
              </p>
            )}
            <p className="text-muted-foreground">
              {t("Whoever has this link can come in as you. Do not pass it on.")}
            </p>
          </div>
        );
      }}
    </Loaded>
  );
}
