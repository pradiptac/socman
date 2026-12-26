"use client";

import { useQuery } from "@tanstack/react-query";

import { Badge, Loaded, PageHeader, Panel, Prose } from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { api, call, type PatrolRound } from "@/lib/api/client";
import { t } from "@/lib/language";

import { pointsOf } from "./words";

export function RoundPoints({ points }: Pick<PatrolRound, "points">) {
  return (
    <Panel>
      <ol className="divide-y divide-border">
        {points.map((point) => (
          <li
            key={point.id}
            className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
          >
            <span className="text-lg font-medium">{point.name}</span>
            {point.scanned_at ? (
              <span>{t("Scanned, {value}", { value: atTime(point.scanned_at) })}</span>
            ) : (
              <Badge attention>{t("Not scanned")}</Badge>
            )}
          </li>
        ))}
      </ol>
    </Panel>
  );
}

export function PatrolRoundDetails({ id }: { id: string }) {
  const query = useQuery({
    queryKey: ["patrol-round", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/patrol-rounds/{patrolRoundId}", { params: { path: { patrolRoundId: id } } }),
        )
      ).data,
  });
  return (
    <Loaded query={query}>
      {(round) => (
        <>
          <PageHeader
            title={round.route_name}
            intro={t("{guard_name}, {gate_name}, from {value}{value2}. {value3}.", {
              guard_name: round.guard_name,
              gate_name: round.gate_name,
              value: atTime(round.started_at),
              value2: round.ended_at
                ? " " + t("to {value}", { value: atTime(round.ended_at) })
                : "",
              value3: pointsOf(
                round.points.filter((p) => p.scanned_at).length,
                round.points.length,
              ),
            })}
          />
          <div className="space-y-6">
            {round.note && <Prose>{round.note}</Prose>}
            <RoundPoints points={round.points} />
          </div>
        </>
      )}
    </Loaded>
  );
}
