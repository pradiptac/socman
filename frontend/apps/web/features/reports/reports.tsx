"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Days } from "@/components/days";
import { OpenFile } from "@/components/open-file";
import { Toggle } from "@/components/toggle";
import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { PrintButton } from "@/features/finance/sheet";
import {
  api,
  call,
  errorMessage,
  type Report,
  type ReportExport,
  type ReportOffer,
} from "@/lib/api/client";
import { useIdempotencyKey } from "@/lib/forms";
import { formatDate, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { fileStates, isNumber, shown } from "./words";

function useOffers() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["reports", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/reports", { params: { path: { societyId } } })))
        .data.items,
  });
}

/** The files that the reader asked for. It looks again while one of them is being written. */
function useFiles() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["report-files", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/report-exports", { params: { path: { societyId } } }),
        )
      ).data.items,
    refetchInterval: ({ state }) =>
      state.data?.some((file) => file.status === "waiting") ? 2000 : false,
  });
}

const address = (offer: Pick<ReportOffer, "report" | "club_id">) =>
  `/reports/${offer.report}${offer.club_id ? `?club_id=${offer.club_id}` : ""}`;

export function Reports() {
  const { me } = useCurrent();
  const offers = useOffers();
  const files = useFiles();
  return (
    <>
      <PageHeader
        title={t("Reports")}
        intro={t(
          "Worked out from the records each time you look. You can take them along for Excel, or hear each month that they are there.",
        )}
      />
      <Loaded query={offers}>
        {(items) => {
          const places = [...new Set(items.map((offer) => offer.club ?? ""))];
          return (
            <div className="space-y-8">
              {places.length === 0 && (
                <Panel>
                  <Empty>{t("There are no reports for your role.")}</Empty>
                </Panel>
              )}
              {places.map((place) => (
                <Section key={place} title={place || (me.context.society_name ?? "")}>
                  <Panel>
                    <ul className="divide-y divide-border">
                      {items
                        .filter((offer) => (offer.club ?? "") === place)
                        .map((offer) => (
                          <li key={offer.report} className="px-4 py-3">
                            <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                              <Link href={address(offer)} className="link">
                                {offer.name}
                              </Link>
                              {offer.monthly && <Badge>{t("Each month")}</Badge>}
                            </p>
                            <p className="text-sm text-muted-foreground">{offer.about}</p>
                          </li>
                        ))}
                    </ul>
                  </Panel>
                </Section>
              ))}
              <Files
                query={files}
                clubs={new Map(items.map((offer) => [offer.club_id, offer.club]))}
              />
            </div>
          );
        }}
      </Loaded>
    </>
  );
}

const span = ({ from, until }: Pick<Report, "from" | "until">) =>
  from === until
    ? formatDay(until)
    : t("{from} to {until}", { from: formatDay(from), until: formatDay(until) });

function Files({
  query,
  clubs,
}: {
  query: ReturnType<typeof useFiles>;
  clubs: Map<string | null, string | null>;
}) {
  if (query.data?.length === 0) return null;
  return (
    <Section title={t("Your files")}>
      <Loaded query={query}>
        {(files) => (
          <Panel>
            <ul className="divide-y divide-border">
              {files.map((file) => (
                <li
                  key={file.id}
                  className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                >
                  <div>
                    <p className="font-medium">
                      {[file.name, clubs.get(file.club_id)].filter(Boolean).join(", ")}
                    </p>
                    <p className="text-sm text-muted-foreground">{span(file)}</p>
                  </div>
                  <FileAction file={file} />
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function FileAction({ file }: { file: ReportExport }) {
  if (file.status !== "ready")
    return <p className="text-muted-foreground">{fileStates[file.status]}</p>;
  return (
    <div className="flex flex-wrap items-center gap-x-4">
      {file.expires_at && (
        <span className="text-sm text-muted-foreground">
          {t("Kept until {expires_at}", { expires_at: formatDate(file.expires_at) })}
        </span>
      )}
      <OpenFile
        words={t("Download")}
        about={`${file.name}, ${span(file)}`}
        read={() =>
          call(
            api.GET("/report-exports/{exportId}/download-url", {
              params: { path: { exportId: file.id } },
            }),
          )
        }
      />
    </div>
  );
}

export function ReportDetails({ report }: { report: string }) {
  const { societyId } = useCurrent();
  const router = useRouter();
  const path = usePathname();
  const asked = useSearchParams();
  const clubId = asked.get("club_id") ?? undefined;
  const from = asked.get("from") ?? undefined;
  const until = asked.get("until") ?? undefined;
  const query = useQuery({
    queryKey: ["report", societyId, report, clubId, from, until],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/reports/{report}", {
            params: { path: { societyId, report }, query: { club_id: clubId, from, until } },
          }),
        )
      ).data,
  });
  // The days stay in the address, so that a link shows the same and going back keeps them.
  const set = (change: { from?: string; until?: string }) => {
    const next = new URLSearchParams(asked);
    next.delete("society");
    for (const [name, value] of Object.entries(change)) next.set(name, value);
    router.replace(`${path}?${next}`, { scroll: false });
  };
  return (
    <>
      <p className="mb-3 print:hidden">
        <Link href="/reports" className="link">
          {t("All reports")}
        </Link>
      </p>
      {query.error && query.data && <FormError message={errorMessage(query.error)} />}
      <Loaded query={query}>
        {(shownReport) => <Sheet report={shownReport} clubId={clubId ?? null} set={set} />}
      </Loaded>
    </>
  );
}

function Sheet({
  report,
  clubId,
  set,
}: {
  report: Report;
  clubId: string | null;
  set: (change: { from?: string; until?: string }) => void;
}) {
  const { me, societyId } = useCurrent();
  const client = useQueryClient();
  const key = useIdempotencyKey();
  const offer = useOffers().data?.find(
    (item) => item.report === report.report && item.club_id === clubId,
  );
  const files = useFiles();
  const params = { path: { societyId } };
  const monthly = useMutation({
    mutationFn: (next: boolean) =>
      call(
        api.PUT("/societies/{societyId}/report-subscriptions", {
          params,
          body: { report: report.report, club_id: clubId, monthly: next },
        }),
      ),
    onSuccess: () => client.invalidateQueries({ queryKey: ["reports", societyId] }),
  });
  const take = useMutation({
    mutationFn: () => {
      const { from, until } = report;
      const body = { report: report.report, club_id: clubId, from, until };
      // Asking again later makes a new file, because the records may have changed.
      const again = files.dataUpdatedAt;
      return call(
        api.POST("/societies/{societyId}/report-exports", {
          params: { ...params, header: { "Idempotency-Key": key({ body, again }) } },
          body,
        }),
      );
    },
    onSuccess: () => client.invalidateQueries({ queryKey: ["report-files", societyId] }),
  });
  const mine = files.data?.find(
    (file) =>
      file.report === report.report &&
      file.club_id === clubId &&
      file.from === report.from &&
      file.until === report.until,
  );
  const cell = (value: Report["rows"][number][number] | undefined, at: number) =>
    shown(value, report.columns[at]!.kind, report.currency);
  const about = {
    now: t("As of {until}", { until: formatDay(report.until) }),
    span: span(report),
    year: t("The financial year that {until} is in", { until: formatDay(report.until) }),
  }[report.period];
  const amounts = report.columns.some((column) => column.kind === "money");
  return (
    <>
      <PageHeader
        title={report.name}
        intro={`${report.place}. ${about}${amounts ? t(", amounts in {currency}", { currency: report.currency }) : ""}.`}
        action={
          <div className="flex flex-wrap items-center gap-3 print:hidden">
            {offer?.can_export && !me.context.read_only && (
              <Button busy={take.isPending} onClick={() => take.mutate()}>
                {t("Make a file for Excel")}
              </Button>
            )}
            <PrintButton />
          </div>
        }
      />
      <div className="mb-6 space-y-4 print:hidden">
        <FormError
          message={
            take.error || monthly.error ? errorMessage(take.error ?? monthly.error) : undefined
          }
        />
        {take.isSuccess && mine && (
          <div
            role="status"
            className="flex flex-wrap items-center gap-x-4 rounded-lg border border-primary/25 bg-primary-soft px-4 py-2"
          >
            <p>{mine.status === "ready" ? t("Your file is ready.") : t("Your file")}</p>
            <FileAction file={mine} />
          </div>
        )}
        {report.period !== "now" && (
          <Days
            from={report.from}
            until={report.until}
            set={set}
            single={report.period === "year"}
          />
        )}
      </div>
      <Panel>
        {report.rows.length === 0 ? (
          <Empty>{t("Nothing was recorded in this time.")}</Empty>
        ) : (
          <div role="region" aria-label={report.name} tabIndex={0} className="overflow-x-auto">
            <table className="table">
              <thead>
                <tr>
                  {report.columns.map((column) => (
                    <th
                      key={column.name}
                      scope="col"
                      className={isNumber(column.kind) ? "text-right!" : undefined}
                    >
                      {column.name}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {report.rows.map((row, i) => (
                  <tr key={i}>
                    {report.columns.map((column, at) => (
                      <td
                        key={column.name}
                        data-label={at > 0 && cell(row[at], at) ? column.name : undefined}
                        className={isNumber(column.kind) ? "amount" : at === 0 ? "font-medium" : ""}
                      >
                        {/* The number of a unit stays in one piece. */}
                        <span className={at === 0 ? "sm:inline-block sm:min-w-max" : undefined}>
                          {cell(row[at], at)}
                        </span>
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
              {report.totals && (
                <tfoot>
                  <tr>
                    {report.columns.map((column, at) => (
                      <td
                        key={column.name}
                        data-label={
                          at > 0 && cell(report.totals?.[at], at) ? column.name : undefined
                        }
                        className={isNumber(column.kind) ? "amount" : ""}
                      >
                        {cell(report.totals?.[at], at)}
                      </td>
                    ))}
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}
      </Panel>
      {offer && (
        <Panel className="mt-6 max-w-prose print:hidden">
          <Toggle
            label={t("Tell me each month")}
            hint={t(
              "On the first of the month you get a message with a link to this report. It opens after signing in.",
            )}
            checked={(monthly.isPending ? monthly.variables : undefined) ?? offer.monthly}
            disabled={me.context.read_only}
            onChange={(next) => monthly.mutate(next)}
          />
        </Panel>
      )}
    </>
  );
}
