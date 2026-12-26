"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Button, FormError, Loaded, Panel, Section } from "@/components/ui";
import { atTime } from "@/features/gate/words";
import {
  api,
  call,
  errorMessage,
  type BarrierOpening,
  type GateBarrier,
  type GateSight,
} from "@/lib/api/client";
import { t } from "@/lib/language";

import { openingOf, outcomeOf, stateOf } from "./words";

export const openBarrier = (deviceId: string, key: string) =>
  call(
    api.POST("/connected-devices/{deviceId}/open", {
      params: { path: { deviceId }, header: { "Idempotency-Key": key } },
      body: {},
    }),
  );

/** The barriers and readers around a guard. A gate without any shows nothing, and works as before. */
export function GateDevices({ gateId }: { gateId: string }) {
  const query = useQuery({
    queryKey: ["at-gate", gateId],
    queryFn: async () =>
      (await call(api.GET("/gates/{gateId}/connected-devices", { params: { path: { gateId } } })))
        .data,
    staleTime: 0,
    refetchInterval: ({ state }) =>
      state.data?.barriers.some((barrier) => barrier.last?.status === "waiting") ? 700 : 4_000,
  });
  return (
    <Loaded query={query}>
      {({ barriers, seen }) => (
        <>
          {barriers.length > 0 && (
            <Section title={barriers.length === 1 ? t("Barrier") : t("Barriers")}>
              <Panel>
                <ul className="divide-y divide-border">
                  {barriers.map((barrier) => (
                    <BarrierRow key={barrier.id} barrier={barrier} gateId={gateId} />
                  ))}
                </ul>
              </Panel>
            </Section>
          )}
          {seen.length > 0 && (
            <Section title={t("At the readers just now")}>
              <Panel>
                <ul className="divide-y divide-border">
                  {seen.map((sight) => (
                    <Sight key={sight.id} sight={sight} />
                  ))}
                </ul>
              </Panel>
            </Section>
          )}
        </>
      )}
    </Loaded>
  );
}

function BarrierRow({ barrier, gateId }: { barrier: GateBarrier; gateId: string }) {
  const client = useQueryClient();
  // The same press sent twice opens once. The next press is another one.
  const [key, setKey] = useState(() => crypto.randomUUID());
  const open = useMutation({
    mutationFn: () => openBarrier(barrier.id, key),
    onSuccess: () => {
      setKey(crypto.randomUUID());
      return client.invalidateQueries({ queryKey: ["at-gate", gateId] });
    },
  });
  const answers = barrier.status === "working" || barrier.status === "faulty";
  const state = stateOf(barrier);
  return (
    <li className="space-y-3 px-4 py-4">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
        <div>
          <p className="text-lg font-semibold">{barrier.name}</p>
          <p role="status" className={state.attention ? "font-medium text-destructive" : ""}>
            {!answers || state.attention
              ? `${state.words}. ${barrier.fault === "opened" && answers ? t("Look at it.") : t("Open it by hand.")}`
              : barrier.last
                ? lately(barrier.last)
                : t("Closes by itself.")}
          </p>
        </div>
        {answers && (
          <Button
            variant="primary"
            className="min-h-14 text-lg"
            busy={open.isPending || barrier.last?.status === "waiting"}
            onClick={() => open.mutate()}
          >
            {t("Open {name}", { name: barrier.name })}
          </Button>
        )}
      </div>
      <FormError message={open.error ? errorMessage(open.error) : undefined} />
    </li>
  );
}

function lately(last: BarrierOpening): string {
  if (last.status === "done")
    return t("Opened {value}. Closes by itself.", { value: atTime(last.asked_at) });
  if (last.status === "waiting") return openingOf(last);
  return t("{value}: {value2} Open it by hand.", {
    value: atTime(last.asked_at),
    value2: openingOf(last),
  });
}

function Sight({ sight }: { sight: GateSight }) {
  const needsYou = sight.outcome === "ask_guard";
  return (
    <li className={`border-l-4 px-4 py-3 ${needsYou ? "border-warning" : "border-transparent"}`}>
      <p className="text-lg font-semibold">
        {sight.about ?? t("Not recognised")}
        {sight.unit && <span className="font-normal">, {sight.unit}</span>}
      </p>
      <p>{outcomeOf(sight)}</p>
      <p className="text-sm text-muted-foreground">
        {sight.device_name}, {atTime(sight.at)}
      </p>
    </li>
  );
}
