"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";

import { Button, FormError, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { deviceName, formatDateTime } from "@/lib/format";

import { TwoStep } from "./two-step";

export function SignInSecurity() {
  return (
    <>
      <PageHeader title="Your sign-in" />
      <div className="space-y-10">
        <TwoStep />
        <Devices />
        <section aria-labelledby="password">
          <h2 id="password" className="mb-3">
            Password
          </h2>
          <p>
            To change it, <PasswordLink />. Saving a new password signs you out on every device.
          </p>
        </section>
      </div>
    </>
  );
}

function PasswordLink() {
  return (
    <Link href="/forgot-password" className="link">
      email yourself a link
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
        Where you are signed in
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
                          <span className="font-normal text-muted-foreground"> (this device)</span>
                        )}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        Signed in {formatDateTime(session.created_at)}
                        {session.ip_address && ` from ${session.ip_address}`}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        Last used {formatDateTime(session.last_seen_at)}
                      </p>
                    </div>
                    {!session.current && (
                      <Button
                        variant="quiet"
                        busy={revoke.isPending && revoke.variables === session.id}
                        onClick={() => revoke.mutate(session.id)}
                      >
                        Sign out<span className="sr-only"> {deviceName(session.user_agent)}</span>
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
