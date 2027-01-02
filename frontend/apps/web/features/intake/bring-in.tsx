"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleCheck, Download } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useRef, useState } from "react";

import { Button, Field, FormError, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { useMoneyAccounts } from "@/features/finance/data";
import { useMeters } from "@/features/finance/meters";
import { api, call, errorMessage, type UploadReport } from "@/lib/api/client";
import { app } from "@/lib/app";
import { useIdempotencyKey } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

import { InviteAll } from "./invite-all";
import { brings, emptyTable, tables, type Kind } from "./words";

export function BringIn() {
  const { can, may } = useCurrent();
  const kinds: Kind[] = [
    ...(can("property.unit.manage") ? (["units"] as const) : []),
    ...(can("resident.profile.manage") &&
    can("property.unit.manage") &&
    can("property.ownership.verify")
      ? (["people"] as const)
      : []),
    ...(can("property.unit.manage") && can("resident.vehicle.manage")
      ? (["vehicles"] as const)
      : []),
    ...(can("finance.invoice.create") && seesDues(can) ? (["dues", "bills"] as const) : []),
    ...(can("finance.payment.record") && seesDues(can) ? (["payments"] as const) : []),
    ...(can("finance.meter.record") ? (["readings"] as const) : []),
  ];
  const asked = useSearchParams().get("list");
  const [kind, setKind] = useState(kinds.find((k) => k === asked) ?? kinds[0]);
  return (
    <>
      <PageHeader
        title={t("Bring in lists")}
        intro={t(
          "Start with what you have in Excel. Every row is checked first, and nothing is saved until the whole file is right.",
        )}
      />
      {kind && (
        <div className="space-y-10">
          <fieldset>
            <legend className="mb-2 font-medium">{t("What do you bring in?")}</legend>
            <div className="flex flex-wrap gap-3">
              {kinds.map((k) => (
                <label
                  key={k}
                  className="flex min-h-12 cursor-pointer items-center gap-2 rounded-lg border border-border bg-card px-4 has-checked:border-primary has-checked:bg-accent"
                >
                  <input
                    type="radio"
                    name="kind"
                    className="size-5 accent-primary"
                    checked={k === kind}
                    onChange={() => setKind(k)}
                  />
                  {tables[k].title}
                </label>
              ))}
            </div>
          </fieldset>
          <Upload key={kind} kind={kind} />
          {kind === "people" && may("resident.profile.manage") && <InviteAll />}
        </div>
      )}
    </>
  );
}

function save(kind: Kind) {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(new Blob([emptyTable(kind)], { type: "text/csv" }));
  link.download = `${tables[kind].title.toLowerCase().replaceAll(" ", "-")}.csv`;
  link.click();
  URL.revokeObjectURL(link.href);
}

function Upload({ kind }: { kind: Kind }) {
  const { societyId, may } = useCurrent();
  const client = useQueryClient();
  const ofMoney = kind === "dues" || kind === "bills" || kind === "payments" || kind === "readings";
  const books = useQuery({
    queryKey: ["books", societyId, "own"],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/books", { params: { path: { societyId } } })))
        .data,
    enabled: ofMoney,
  });
  const book = books.data?.[0];
  const accounts = useMoneyAccounts(book?.id ?? "", kind === "payments" && !!book);
  const [account, setAccount] = useState("");
  const meters = useMeters(book?.id ?? "", kind === "readings" && !!book);
  const [meter, setMeter] = useState(useSearchParams().get("meter") ?? "");
  const [readOn, setReadOn] = useState(today());
  const key = useIdempotencyKey();
  const input = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState<string>();
  const [checked, setChecked] = useState(false);
  const [issueOn, setIssueOn] = useState(today());
  const [month, setMonth] = useState(today().slice(0, 7));
  const [dueOn, setDueOn] = useState("");
  const table = tables[kind];

  const send = useMutation({
    mutationFn: async ({ file, save }: { file: File; save: boolean }) => {
      const form = new FormData();
      form.append("file", file);
      const content = [
        kind,
        issueOn,
        month,
        dueOn,
        account,
        meter,
        readOn,
        file.name,
        file.size,
        file.lastModified,
      ];
      const header = save ? { "Idempotency-Key": key(content) } : undefined;
      const rest = { body: { file: "" }, bodySerializer: () => form }; // The form is what is sent.
      const path = { societyId };
      const sent: Promise<{ data?: { data: UploadReport }; error?: unknown; response: Response }> =
        kind === "units"
          ? api.POST("/societies/{societyId}/uploads/units", {
              params: { path, query: { save }, header },
              ...rest,
            })
          : kind === "people"
            ? api.POST("/societies/{societyId}/uploads/people", {
                params: { path, query: { save, owners_checked: checked }, header },
                ...rest,
              })
            : kind === "vehicles"
              ? api.POST("/societies/{societyId}/uploads/vehicles", {
                  params: { path, query: { save }, header },
                  ...rest,
                })
              : kind === "readings"
                ? api.POST("/meters/{meterId}/uploads/readings", {
                    params: { path: { meterId: meter }, query: { save, read_on: readOn } },
                    ...rest,
                  })
                : kind === "payments"
                  ? api.POST("/books/{bookId}/uploads/payments", {
                      params: {
                        path: { bookId: book?.id ?? "" },
                        query: { save, money_account_id: account },
                        header,
                      },
                      ...rest,
                    })
                  : kind === "bills"
                    ? api.POST("/books/{bookId}/uploads/bills", {
                        params: {
                          path: { bookId: book?.id ?? "" },
                          query: {
                            save,
                            month: `${month}-01`,
                            issue_on: issueOn,
                            due_on: dueOn || undefined,
                          },
                          header,
                        },
                        ...rest,
                      })
                    : api.POST("/books/{bookId}/uploads/dues", {
                        params: {
                          path: { bookId: book?.id ?? "" },
                          query: { save, issue_on: issueOn },
                          header,
                        },
                        ...rest,
                      });
      return { file, report: (await call(sent)).data };
    },
    onSuccess: ({ report }) => {
      if (report.saved) void client.invalidateQueries();
      if (input.current) input.current.value = "";
    },
  });
  const result = send.data;
  const report = result?.report;
  const right = report && report.problem_count === 0 && !report.saved;
  const money = (minor: number) => formatMoney(minor, book?.currency ?? "INR");

  if (ofMoney && books.data && !book) {
    return (
      <Notice>
        {tx(
          "The society has no books yet. <1>Open them first</1>{value}",
          {
            value:
              kind === "dues"
                ? t(", and then bring in what is unpaid.")
                : kind === "bills"
                  ? t(", and then bring in the bills.")
                  : kind === "readings"
                    ? t(", and then bring in the readings.")
                    : t(", and then bring in the payments."),
          },
          {
            1: (inner) => (
              <Link href="/book-settings" className="link">
                {inner}
              </Link>
            ),
          },
        )}
      </Notice>
    );
  }
  return (
    <div className="space-y-8">
      <Section
        title={t("1. Fill in the table")}
        // The app from a store keeps no files.
        action={
          !app() && (
            <Button onClick={() => save(kind)}>
              <Download aria-hidden />
              {t("Get the empty table")}
            </Button>
          )
        }
      >
        <p className="mb-3 max-w-prose text-muted-foreground">
          {t(
            "{intro} Replace the rows that show how it is meant. Your own Excel file works too if its first row has these headings, in any order.",
            { intro: table.intro },
          )}
        </p>
        <Panel>
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t("Heading")}</th>
                <th scope="col">{t("What goes there")}</th>
              </tr>
            </thead>
            <tbody>
              {table.columns.map(([name, about, required]) => (
                <tr key={name}>
                  <td lang="en" className="font-semibold whitespace-nowrap">
                    {name}
                  </td>
                  <td>
                    {about}
                    {required && <span className="text-muted-foreground"> {t("Required.")}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      </Section>
      <Section title={t("2. Check your file")}>
        <Panel className="space-y-4 p-6">
          {kind === "dues" && (
            <Field
              label={t("Date of the bills")}
              hint={t("The day on which your books here begin.")}
            >
              {(props) => (
                <input
                  type="date"
                  {...props}
                  className="control max-w-xs"
                  value={issueOn}
                  onChange={(event) => {
                    setIssueOn(event.target.value);
                    send.reset();
                  }}
                />
              )}
            </Field>
          )}
          {kind === "bills" && (
            <>
              <div className="grid items-end gap-4 sm:grid-cols-3">
                {(
                  [
                    [t("Month"), "month", month, setMonth],
                    [t("Date of the bills"), "date", issueOn, setIssueOn],
                    [t("Pay by (optional)"), "date", dueOn, setDueOn],
                  ] as const
                ).map(([label, type, value, set]) => (
                  <Field key={label} label={label}>
                    {(props) => (
                      <input
                        type={type}
                        {...props}
                        className="control"
                        value={value}
                        onChange={(event) => {
                          set(event.target.value);
                          send.reset();
                        }}
                      />
                    )}
                  </Field>
                ))}
              </div>
              <p className="text-sm text-muted-foreground">
                {t(
                  "A month has either these bills or those that CommunityOS prepares. Bookings of shared places and readings of meters are not in your file. They go on the next bills that are prepared here.",
                )}
              </p>
            </>
          )}
          {kind === "payments" && (
            <Field
              label={t("Where the money arrived")}
              hint={t("Use one file for each bank account or cash box.")}
            >
              {(props) => (
                <select
                  {...props}
                  className="control max-w-xs"
                  value={account}
                  onChange={(event) => {
                    setAccount(event.target.value);
                    send.reset();
                  }}
                >
                  <option value="">{t("Choose one")}</option>
                  {(accounts.data ?? [])
                    .filter((row) => row.status === "active")
                    .map((row) => (
                      <option key={row.id} value={row.id}>
                        {row.name}
                      </option>
                    ))}
                </select>
              )}
            </Field>
          )}
          {kind === "readings" && (
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Field label={t("Meter")}>
                {(props) => (
                  <select
                    {...props}
                    className="control"
                    value={meters.data ? meter : ""}
                    onChange={(event) => {
                      setMeter(event.target.value);
                      send.reset();
                    }}
                  >
                    <option value="">{t("Choose one")}</option>
                    {(meters.data ?? []).map((row) => (
                      <option key={row.id} value={row.id}>
                        {t("{name}, in {measure}", { name: row.name, measure: row.measure })}
                      </option>
                    ))}
                  </select>
                )}
              </Field>
              <Field label={t("Read on")}>
                {(props) => (
                  <input
                    type="date"
                    {...props}
                    className="control"
                    value={readOn}
                    onChange={(event) => {
                      setReadOn(event.target.value);
                      send.reset();
                    }}
                  />
                )}
              </Field>
            </div>
          )}
          <Field
            label={t("Your file")}
            hint={t(
              "Excel (.xlsx) or CSV, up to 5 MB and {value} rows. The file itself is not kept.",
              { value: kind === "payments" ? "1,000" : "3,000" },
            )}
            error={problem}
          >
            {(props) => (
              <input
                ref={input}
                type="file"
                accept=".xlsx,.csv"
                {...props}
                disabled={
                  send.isPending ||
                  (kind === "payments" && !account) ||
                  (kind === "readings" && !(meter && readOn)) ||
                  (kind === "bills" && !(month && issueOn)) ||
                  !may(
                    kind === "dues" || kind === "bills"
                      ? "finance.invoice.create"
                      : kind === "payments"
                        ? "finance.payment.record"
                        : kind === "readings"
                          ? "finance.meter.record"
                          : "property.unit.manage",
                  )
                }
                onChange={(event) => {
                  const file = event.target.files?.[0];
                  setProblem(undefined);
                  send.reset();
                  if (!file) return;
                  if (file.size > 5 * 1024 * 1024) setProblem(t("Choose a file of at most 5 MB."));
                  else if (!/\.(xlsx|csv)$/i.test(file.name))
                    setProblem(t("Choose an Excel workbook (.xlsx) or a CSV file."));
                  else send.mutate({ file, save: false });
                }}
              />
            )}
          </Field>
          {send.isPending && !send.variables.save && (
            <p role="status">{t("Checking every row…")}</p>
          )}
          <FormError message={send.error ? errorMessage(send.error) : undefined} />
          {report && report.problem_count > 0 && (
            <Problems report={report} name={result.file.name} />
          )}
          {report?.saved && (
            <Notice tone="done">
              {t("Saved: {value}.", { value: brings(report, money) })}{" "}
              {report.run_id && (
                <>
                  {tx(
                    "The bills count once someone else approved them. <1>Look at the bills</1>",
                    {},
                    {
                      1: (inner) => (
                        <Link href={`/billing/${report.run_id}`} className="link">
                          {inner}
                        </Link>
                      ),
                    },
                  )}
                </>
              )}
              {kind === "readings" && (
                <Link href={`/meters/${meter}`} className="link">
                  {t("Look at the readings")}
                </Link>
              )}
              {kind === "payments" && (
                <Link href="/payments" className="link">
                  {t("Look at the payments")}
                </Link>
              )}
            </Notice>
          )}
          {right && (
            <div className="space-y-4">
              <p className="flex items-start gap-3">
                <CircleCheck aria-hidden className="mt-0.5 size-5 shrink-0 text-success" />
                <span>
                  {tx(
                    "<1>{name} is right.</1> It brings {value}.",
                    { name: result.file.name, value: brings(report, money) },
                    { 1: (inner) => <strong>{inner}</strong> },
                  )}
                </span>
              </p>
              {report.brings.owners > 0 && (
                <label className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    className="mt-0.5 size-5 shrink-0 accent-primary"
                    checked={checked}
                    onChange={(event) => setChecked(event.target.checked)}
                  />
                  <span>
                    {t(
                      "We compared these owners with their papers. They can then sign in and see their unit without another check.",
                    )}
                  </span>
                </label>
              )}
              <Button
                variant="primary"
                disabled={report.brings.owners > 0 && !checked}
                onClick={() => send.mutate({ file: result.file, save: true })}
              >
                {t("Save all of it")}
              </Button>
            </div>
          )}
          {send.isPending && send.variables.save && <p role="status">{t("Saving…")}</p>}
        </Panel>
      </Section>
    </div>
  );
}

function Problems({ report, name }: { report: UploadReport; name: string }) {
  const count = report.problem_count;
  return (
    <div className="space-y-3">
      <Notice tone="warning">
        {t("{name} has {value}, so nothing was saved. Correct your file and choose it again.", {
          name,
          value: count === 1 ? t("1 mistake") : t("{count} mistakes", { count }),
        })}
      </Notice>
      <table className="table">
        <caption className="sr-only">{t("Mistakes in {name}", { name })}</caption>
        <thead>
          <tr>
            <th scope="col">{t("Row")}</th>
            <th scope="col">{t("Column")}</th>
            <th scope="col">{t("What to correct")}</th>
          </tr>
        </thead>
        <tbody>
          {report.problems.map((problem, i) => (
            <tr key={i}>
              <td data-label={t("Row")} className="tabular-nums">
                {problem.row}
              </td>
              <td data-label={t("Column")}>{problem.column}</td>
              <td>{problem.message}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {count > report.problems.length && (
        <p className="text-muted-foreground">
          {t("These are the first {count}. The rest shows after they are corrected.", {
            count: report.problems.length,
          })}
        </p>
      )}
    </div>
  );
}
