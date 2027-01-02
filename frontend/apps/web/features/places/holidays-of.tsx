"use client";

import { useState } from "react";
import { z } from "zod";

import { Checks, FormDialog, Input } from "@/components/forms";
import { Notice } from "@/components/ui";
import { api, ApiError, call, type Place, type PlaceSettings } from "@/lib/api/client";
import { formatDay, today } from "@/lib/format";
import { t } from "@/lib/language";

const daysForm = z
  .object({ known: z.array(z.string()), day: z.string(), name: z.string().trim().max(80) })
  .refine((values) => values.known.length > 0 || values.day, {
    path: ["day"],
    error: () => t("Choose at least one day."),
  })
  .refine((values) => !values.day || values.name, {
    path: ["name"],
    error: () => t("Enter what the day is called."),
  });

/** Closes one place on whole days: holidays that the society entered before, or another day. */
export function HolidaysOf({
  place,
  known,
  onClose,
  onDone,
}: {
  place: Place;
  known: PlaceSettings["holidays"];
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  // Set once the API says that something is booked on these days.
  const [booked, setBooked] = useState<{ message: string; of: string }>();
  return (
    <FormDialog
      title={t("Close {name} on holidays", { name: place.name })}
      schema={daysForm}
      defaults={{ known: [], day: "", name: "" }}
      save={booked ? t("Close and cancel the bookings") : t("Close on these days")}
      tone="danger"
      onClose={onClose}
      onSave={async (values) => {
        const days = known.filter((holiday) => values.known.includes(holiday.day));
        if (values.day && !days.some((holiday) => holiday.day === values.day)) {
          days.push({ day: values.day, name: values.name });
        }
        const of = JSON.stringify(days);
        try {
          await call(
            api.POST("/places/{placeId}/holidays", {
              params: { path: { placeId: place.id } },
              // Agreed to for exactly the days that were shown.
              body: { days, cancel_bookings: booked?.of === of },
            }),
          );
        } catch (error) {
          if (!(error instanceof ApiError) || error.code !== "BOOKED_TIMES") throw error;
          setBooked({ message: error.message, of });
          return;
        }
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Nobody can book {name} on these days. Other places stay open. To open a day again, use “Open again” in the list.",
              { name: place.name },
            )}
          </p>
          {known.length > 0 && (
            <Checks
              form={form}
              name="known"
              label={t("Holidays entered for repairs")}
              options={known.map((holiday) => [
                holiday.day,
                `${holiday.name}, ${formatDay(holiday.day)}`,
              ])}
            />
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="day"
              type="date"
              min={today()}
              label={known.length > 0 ? t("Another day (optional)") : t("Day")}
            />
            <Input form={form} name="name" label={t("What it is called")} />
          </div>
          {booked && (
            <Notice tone="warning">
              {t("{message} Everyone who booked is told and pays nothing.", {
                message: booked.message,
              })}
            </Notice>
          )}
        </>
      )}
    </FormDialog>
  );
}
