"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Button, FormError, Loaded, PageHeader, Section } from "@/components/ui";
import { api, call, errorMessage, type Club, type ClubBookingItem } from "@/lib/api/client";
import { today } from "@/lib/format";
import { count, t } from "@/lib/language";

import { BookingList } from "./booking-list";
import { CardCheck } from "./check";
import { useBookings } from "./data";
import { InClub, useMayIn } from "./frame";

/** The workplace of the reception: who stands here, and who else comes today. */
export function Desk({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <Reception club={club} />}</InClub>;
}

/** Records with one press that everybody of a booking is here. */
export function useArrive(onDone?: () => void) {
  const client = useQueryClient();
  const mutation = useMutation({
    mutationFn: ({ id, positions }: { id: string; positions?: number[] }) =>
      call(
        api.POST("/bookings/{bookingId}/check-in", {
          params: { path: { bookingId: id } },
          body: { positions: positions ?? [] },
        }),
      ),
    onSuccess: () => {
      onDone?.();
      return client.invalidateQueries();
    },
  });
  return mutation;
}

function Reception({ club }: { club: Club }) {
  const mayIn = useMayIn(club);
  const [day, setDay] = useState(today);
  const bookings = useBookings(club.id, { from: day, until: day });
  const arrive = useArrive();
  const button = (booking: ClubBookingItem, onDone?: () => void) =>
    mayIn("club.booking.checkin") &&
    ["booked", "arrived"].includes(booking.status) &&
    booking.arrived < booking.people &&
    day === today() && (
      <Button
        busy={arrive.isPending && arrive.variables.id === booking.id}
        onClick={() => arrive.mutate({ id: booking.id }, { onSuccess: onDone })}
      >
        {booking.arrived > 0 ? t("The rest arrived") : t("Arrived")}
        <span className="sr-only">: {booking.name}</span>
      </Button>
    );
  return (
    <>
      <PageHeader title={t("Reception")} />
      <div className="space-y-10">
        <CardCheck>
          {(card, again) => (
            <BookingList
              rows={card.bookings}
              days={false}
              empty={t("This member has booked nothing for the rest of today.")}
              action={(booking) => button(booking, again)}
            />
          )}
        </CardCheck>
        <FormError message={arrive.error ? errorMessage(arrive.error) : undefined} />
        <Section
          title={day === today() ? t("Today") : t("Bookings")}
          action={
            <input
              type="date"
              aria-label={t("Day")}
              className="control w-auto"
              value={day}
              onChange={(event) => event.target.value && setDay(event.target.value)}
            />
          }
        >
          <Loaded query={bookings}>
            {(rows) => {
              const coming = rows.filter((row) => row.status !== "waiting");
              const waiting = rows.length - coming.length;
              return (
                <>
                  <BookingList
                    rows={coming}
                    names
                    days={false}
                    empty={t("Nothing is booked for this day.")}
                    action={button}
                  />
                  {waiting > 0 && (
                    <p className="mt-3 text-muted-foreground">
                      {t("{value} for a free place.", {
                        value: count(waiting, t("booking waits"), t("bookings wait")),
                      })}
                    </p>
                  )}
                </>
              );
            }}
          </Loaded>
        </Section>
      </div>
    </>
  );
}
