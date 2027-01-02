"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";

import { Button, FormError, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { deviceName, formatDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";

import { MyData } from "./my-data";
import { TwoStep } from "./two-step";

export function SignInSecurity() {
  return (
    <>
      <PageHeader title={t("Your sign-in")} />
      <div className="space-y-10">
        <TwoStep />
        <Devices />
        <section aria-labelledby="password">
          <h2 id="password" className="mb-3">
            {t("Password")}
          </h2>
          <p>
            {tx(
              "To change it, <1>email yourself a link</1>. Saving a new password signs you out on every device.",
              {},
              { 1: (inner) => <PasswordLink>{inner}</PasswordLink> },
            )}
          </p>
        </section>
        <section aria-labelledby="your-data">
          <h2 id="your-data" className="mb-3">
            {t("Your data")}
          </h2>
          <ul className="space-y-2">
            <li>
              <Link href="/privacy" className="link">
                {t("What we keep about you, and why")}
              </Link>
            </li>
            <li>
              <Link href="/delete-my-account" className="link">
                {t("Delete your account")}
              </Link>
            </li>
          </ul>
          <MyData />
        </section>
      </div>
    </>
  );
}

function PasswordLink({ children }: { children: ReactNode }) {
  return (
    <Link href="/forgot-password" className="link">
      {children}
    </Link>
  );
}

function Devices() {
  const client = useQueryClient();
  const sessions = useQuery({
    queryKey: ["sessions"],
    queryFn: async () => (await call(api.GET("/auth/sessions"))).data,
  });
  const revoke = useMutation({
    mutationFn: (sessionId: string) =>
      call(api.DELETE("/auth/sessions/{sessionId}", { params: { path: { sessionId } } })),
    onSuccess: () => client.invalidateQueries({ queryKey: ["sessions"] }),
  });
  return (
    <section aria-labelledby="devices">
      <h2 id="devices" className="mb-3">
        {t("Where you are signed in")}
      </h2>
      <div className="space-y-3">
        {revoke.error && <FormError message={errorMessage(revoke.error)} />}
        <Loaded query={sessions}>
          {(list) => (
            <Panel>
              <ul className="divide-y divide-border">
                {list.map((session) => (
                  <li
                    key={session.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
                  >
                    <div>
                      <p className="font-semibold">
                        {deviceName(session.user_agent)}
                        {session.current && (
                          <span className="font-normal text-muted-foreground">
                            {" "}
                            {t("(this device)")}
                          </span>
                        )}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {t("Signed in {created_at}{ip_address}", {
                          created_at: formatDateTime(session.created_at),
                          ip_address:
                            session.ip_address &&
                            " " + t("from {ip_address}", { ip_address: session.ip_address }),
                        })}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {t("Last used {last_seen_at}", {
                          last_seen_at: formatDateTime(session.last_seen_at),
                        })}
                      </p>
                    </div>
                    {!session.current && (
                      <Button
                        variant="quiet"
                        busy={revoke.isPending && revoke.variables === session.id}
                        onClick={() => revoke.mutate(session.id)}
                      >
                        {t("Sign out")}
                        <span className="sr-only"> {deviceName(session.user_agent)}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            </Panel>
          )}
        </Loaded>
      </div>
    </section>
  );
}
