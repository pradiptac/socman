"use client";

import { Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { actor, describe, facts } from "./describe";

export function AuditTrail() {
  const { me } = useCurrent();
  const path = me.context.kind === "platform" ? "/platform/audit/events" : "/audit/events";
  const events = usePages(["audit"], (cursor) =>
    call(api.GET(path, { params: { query: { cursor } } })),
  );
  return (
    <>
      <PageHeader
        title={t("Audit trail")}
        intro={t(
          "Who changed what, and what was refused. Nobody can edit or delete these entries.",
        )}
      />
      <Loaded query={events}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nothing has happened here yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("When")}</th>
                    <th scope="col">{t("Who")}</th>
                    <th scope="col">{t("What")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((event) => (
                    <tr key={event.id}>
                      <td className="whitespace-nowrap">
                        <time dateTime={event.occurred_at}>
                          {formatDateTime(event.occurred_at)}
                        </time>
                      </td>
                      <td data-label={t("Who")}>{actor(event)}</td>
                      <td>
                        <p
                          className={`font-medium ${event.outcome === "success" ? "" : "text-destructive"}`}
                        >
                          {describe(event)}
                          {event.target_name && `: ${event.target_name}`}
                        </p>
                        {facts(event.metadata).map(([label, value]) => (
                          <p key={label} className="text-sm break-words text-muted-foreground">
                            {label}: {value}
                          </p>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={events} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
