"use client";

import { Plus } from "lucide-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input } from "@/components/forms";
import {
  Button,
  buttonLook,
  Empty,
  Field,
  FormError,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { ApiError, api, call, errorMessage, type Meter, type MeterReading } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { InBook } from "./frame";
import { readMilli, showMilli } from "./readings";

export function useMeters(bookId: string, enabled = true) {
  return useQuery({
    queryKey: ["meters", bookId],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/meters", { params: { path: { bookId } } }))).data,
  });
}

const back = (
  <p className="mb-4">
    <Link href="/billing" className="link">
      {t("Monthly bills")}
    </Link>
  </p>
);

/** What is counted for each unit, such as water or gas. */
export function Meters() {
  const { may } = useCurrent();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InBook title={t("Meters")}>
      {(book) => (
        <>
          {back}
          <PageHeader
            title={t("Meters")}
            intro={t(
              "What is counted for each unit, such as water, gas or power. Enter the readings before you prepare the bills of a month. The price is part of the charge.",
            )}
            action={
              may("finance.account.manage") && (
                <Button onClick={() => show({ name: "add" })}>
                  <Plus aria-hidden />
                  {t("Add what is counted")}
                </Button>
              )
            }
          />
          <MeterList bookId={book.id} />
          {open && (
            <FormDialog
              title={t("Add what is counted")}
              schema={z.object({ name: text(60), measure: text(20) })}
              defaults={{ name: "", measure: "" }}
              save={t("Add")}
              onClose={close}
              onSave={async (body) => {
                const { data } = await call(
                  api.POST("/books/{bookId}/meters", {
                    params: { path: { bookId: book.id } },
                    body,
                  }),
                );
                openNew(`/meters/${data.id}`);
              }}
            >
              {(form) => (
                <>
                  <Input form={form} name="name" label={t("Name")} hint={t("Such as: Water.")} />
                  <Input
                    form={form}
                    name="measure"
                    label={t("Counted in")}
                    hint={t("Such as kL, m³, kg or units, as the meters show it.")}
                  />
                </>
              )}
            </FormDialog>
          )}
        </>
      )}
    </InBook>
  );
}

function MeterList({ bookId }: { bookId: string }) {
  const meters = useMeters(bookId);
  return (
    <Loaded query={meters}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>
              {t(
                "Nothing is counted yet. Without meters, a charge is the same each month or goes by area.",
              )}
            </Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("Name")}</th>
                  <th scope="col">{t("Counted in")}</th>
                  <th scope="col">{t("Last read")}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((meter) => (
                  <tr key={meter.id}>
                    <td>
                      <Link href={`/meters/${meter.id}`} className="link">
                        {meter.name}
                      </Link>
                    </td>
                    <td data-label={t("Counted in")}>{meter.measure}</td>
                    <td data-label={t("Last read")}>
                      {meter.last_read_on ? formatDay(meter.last_read_on) : t("Not yet")}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Panel>
      )}
    </Loaded>
  );
}

/** The last reading of every unit, and a place to type the next. */
export function MeterReadings({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<
    { name: "enter" } | { name: "remove"; row: MeterReading }
  >();
  const readings = useQuery({
    queryKey: ["meter-readings", id],
    queryFn: async () =>
      (await call(api.GET("/meters/{meterId}/readings", { params: { path: { meterId: id } } })))
        .data,
  });
  const { may } = useCurrent();
  const records = may("finance.meter.record");
  return (
    <InBook title={t("Meters")}>
      {(book) => (
        <OneMeter bookId={book.id} id={id}>
          {(meter) => (
            <>
              <p className="mb-4">
                <Link href="/meters" className="link">
                  {t("All meters")}
                </Link>
              </p>
              <PageHeader
                title={t("{name}, in {measure}", { name: meter.name, measure: meter.measure })}
                intro={t(
                  "A bill charges what was used between the last two readings. The first reading of a unit only marks where it starts.",
                )}
                action={
                  records &&
                  open?.name !== "enter" && (
                    <div className="flex flex-wrap gap-3">
                      <Link
                        href={`/bring-in?list=readings&meter=${meter.id}`}
                        className={buttonLook("secondary")}
                      >
                        {t("Bring in from Excel")}
                      </Link>
                      <Button variant="primary" onClick={() => show({ name: "enter" })}>
                        {t("Enter readings")}
                      </Button>
                    </div>
                  )
                }
              />
              <Done message={done} />
              <Loaded query={readings}>
                {(rows) =>
                  open?.name === "enter" ? (
                    <EnterReadings meter={meter} rows={rows} onClose={close} onDone={finish} />
                  ) : (
                    <Readings
                      rows={rows}
                      measure={meter.measure}
                      onRemove={records ? (row) => show({ name: "remove", row }) : undefined}
                    />
                  )
                }
              </Loaded>
              {open?.name === "remove" && (
                <ActionDialog
                  title={t("Remove the last reading of {unit_code}?", {
                    unit_code: open.row.unit_code,
                  })}
                  confirm={t("Remove")}
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.DELETE("/meter-readings/{meterReadingId}", {
                        params: { path: { meterReadingId: open.row.reading_id! } },
                      }),
                    );
                    await finish(
                      t("The last reading of {unit_code} was removed.", {
                        unit_code: open.row.unit_code,
                      }),
                    );
                  }}
                >
                  <p>{t("The reading before it counts again, and you can enter the right one.")}</p>
                </ActionDialog>
              )}
            </>
          )}
        </OneMeter>
      )}
    </InBook>
  );
}

function OneMeter({
  bookId,
  id,
  children,
}: {
  bookId: string;
  id: string;
  children: (meter: Meter) => React.ReactNode;
}) {
  const meters = useMeters(bookId);
  return (
    <Loaded query={meters}>
      {(all) => {
        const meter = all.find((one) => one.id === id);
        return meter ? (
          children(meter)
        ) : (
          <PageHeader title={t("Meters")} intro={t("This does not exist or you cannot see it.")} />
        );
      }}
    </Loaded>
  );
}

function Readings({
  rows,
  measure,
  onRemove,
}: {
  rows: MeterReading[];
  measure: string;
  onRemove?: (row: MeterReading) => void;
}) {
  const [typed, setTyped] = useState("");
  const found = rows.filter((row) =>
    row.unit_code.toLowerCase().includes(typed.trim().toLowerCase()),
  );
  if (rows.length === 0) {
    return (
      <Panel>
        <Empty>{t("There are no units yet.")}</Empty>
      </Panel>
    );
  }
  return (
    <>
      <input
        type="search"
        aria-label={t("Search units")}
        placeholder={t("Unit number")}
        className="control mb-4 max-w-56"
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t("Unit")}</th>
              <th scope="col">{t("Last read")}</th>
              <th scope="col" className="amount">
                {t("Reading")}
              </th>
              <th scope="col" className="amount">
                {t("Used since the one before")}
              </th>
              {onRemove && (
                <th scope="col">
                  <span className="sr-only">{t("Actions")}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {found.map((row) => (
              <tr key={row.unit_id}>
                <td>{row.unit_code}</td>
                <td data-label={t("Last read")}>
                  {row.read_on ? formatDay(row.read_on) : t("Not yet")}
                </td>
                <td data-label={t("Reading")} className="amount">
                  {row.reading_milli === null ? t("None") : showMilli(row.reading_milli)}
                </td>
                <td data-label={t("Used since the one before")} className="amount">
                  {row.used_milli === null
                    ? row.reading_id && t("First reading")
                    : `${showMilli(row.used_milli)} ${measure}`}
                </td>
                {onRemove && (
                  <td className="sm:text-right">
                    {row.can_remove && (
                      <Button variant="quiet" onClick={() => onRemove(row)}>
                        {t("Remove")}
                        <span className="sr-only">
                          {" "}
                          {t("the last reading of {unit_code}", { unit_code: row.unit_code })}
                        </span>
                      </Button>
                    )}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </>
  );
}

/** One field for each unit, in the order in which someone walks through the building. */
function EnterReadings({
  meter,
  rows,
  onClose,
  onDone,
}: {
  meter: Meter;
  rows: MeterReading[];
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [on, setOn] = useState(today());
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [changed, setChanged] = useState<Record<string, boolean>>({});
  const [wrong, setWrong] = useState<Record<string, string>>({});
  const save = useMutation({
    mutationFn: async () => {
      const filled = rows.filter((row) => typed[row.unit_id]?.trim());
      const problems: Record<string, string> = {};
      const readings = filled.map((row) => {
        const milli = readMilli(typed[row.unit_id]!);
        if (milli === undefined) problems[row.unit_id] = t("Enter a number, such as 1204.5.");
        return { unit_id: row.unit_id, reading_milli: milli ?? 0, starts: !!changed[row.unit_id] };
      });
      setWrong(problems);
      if (filled.length === 0) throw new Error(t("Enter at least one reading."));
      if (Object.keys(problems).length > 0) throw new Error(t("Some readings are not right yet."));
      try {
        await call(
          api.POST("/meters/{meterId}/readings", {
            params: { path: { meterId: meter.id } },
            body: { read_on: on, readings },
          }),
        );
      } catch (error) {
        if (error instanceof ApiError && error.details.length > 0) {
          const other: string[] = [];
          for (const { field, message } of error.details) {
            const row = filled[Number(field?.match(/^readings\.(\d+)$/)?.[1] ?? -1)];
            if (row) problems[row.unit_id] = message;
            else other.push(message);
          }
          setWrong({ ...problems });
          throw new Error(other.join(" ") || t("Some readings are not right yet."));
        }
        throw error;
      }
      return filled.length;
    },
    onSuccess: (n) =>
      onDone(
        n === 1
          ? t("1 reading was saved.")
          : t("{value} readings were saved.", { value: n.toLocaleString("en-IN") }),
      ),
  });
  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        save.mutate();
      }}
    >
      <Section
        title={t("New readings")}
        action={
          <>
            <Button onClick={onClose}>{t("Cancel")}</Button>
            <Button type="submit" variant="primary" busy={save.isPending}>
              {t("Save readings")}
            </Button>
          </>
        }
      >
        <div className="mb-4 space-y-4">
          <FormError
            message={
              save.error
                ? save.error instanceof ApiError
                  ? errorMessage(save.error)
                  : save.error.message
                : undefined
            }
          />
          <Field label={t("Read on")}>
            {(props) => (
              <input
                type="date"
                max={today()}
                {...props}
                className="control max-w-xs"
                value={on}
                onChange={(event) => setOn(event.target.value)}
              />
            )}
          </Field>
          <Notice>
            {t(
              "Leave a unit empty if you could not read its meter. Its bill then has no charge for it.",
            )}
          </Notice>
        </div>
        <Panel>
          <ul className="divide-y divide-border">
            {rows.map((row) => (
              <li
                key={row.unit_id}
                className="flex flex-wrap items-start gap-x-6 gap-y-2 px-4 py-3"
              >
                <div className="w-64 max-w-full">
                  <Field
                    label={row.unit_code}
                    hint={
                      row.reading_milli === null
                        ? t("First reading")
                        : t("Last time {value}, on {read_on}", {
                            value: showMilli(row.reading_milli),
                            read_on: formatDay(row.read_on!),
                          })
                    }
                    error={wrong[row.unit_id]}
                  >
                    {(props) => (
                      <input
                        inputMode="decimal"
                        autoComplete="off"
                        {...props}
                        value={typed[row.unit_id] ?? ""}
                        onChange={(event) =>
                          setTyped({ ...typed, [row.unit_id]: event.target.value })
                        }
                      />
                    )}
                  </Field>
                </div>
                {row.reading_milli !== null && (typed[row.unit_id] || changed[row.unit_id]) && (
                  <label className="flex min-h-11 items-center gap-2 sm:mt-8">
                    <input
                      type="checkbox"
                      className="size-5"
                      checked={!!changed[row.unit_id]}
                      onChange={(event) =>
                        setChanged({ ...changed, [row.unit_id]: event.target.checked })
                      }
                    />
                    {t("The meter was changed")}
                    <span className="sr-only">, {row.unit_code}</span>
                  </label>
                )}
              </li>
            ))}
          </ul>
        </Panel>
      </Section>
    </form>
  );
}
