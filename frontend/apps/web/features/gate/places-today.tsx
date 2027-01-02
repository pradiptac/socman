"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { Badge, Button, FormError, Panel, Section } from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { api, call, errorMessage, type ExpectedAtPlace } from "@/lib/api/client";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

const early = 3_600_000;

/** Homes that booked a place for today at which somebody marks who came. Most days there are none. */
export function PlacesToday({ gateId }: { gateId: string }) {
  const { may } = useCurrent();
  const client = useQueryClient();
  const params = { path: { gateId } };
  const key = ["places-today", gateId];
  const expected = useQuery({
    queryKey: key,
    enabled: may("amenity.booking.check_in"),
    staleTime: 0,
    refetchInterval: 60_000,
    queryFn: async () => (await call(api.GET("/gates/{gateId}/place-bookings", { params }))).data,
  });
  const mark = useMutation({
    mutationFn: ({ id, came }: { id: string; came: boolean }) =>
      call(
        api.POST("/gates/{gateId}/place-attendance", { params, body: { booking_id: id, came } }),
      ),
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  });
  if (!expected.data?.length) return null;
  const now = expected.dataUpdatedAt;
  const button = (b: ExpectedAtPlace, came: boolean) => (
    <Button
      variant={came ? "secondary" : "quiet"}
      busy={mark.isPending && mark.variables.id === b.id && mark.variables.came === came}
      disabled={mark.isPending}
      onClick={() => mark.mutate({ id: b.id, came })}
    >
      {came ? t("They came") : t("They did not come")}
      <span className="sr-only">
        : {b.unit_code}, {b.place_name}
      </span>
    </Button>
  );
  return (
    <Section title={t("Booked places today")}>
      <FormError message={mark.error ? errorMessage(mark.error) : undefined} />
      <Panel>
        <ul className="divide-y divide-border">
          {expected.data.map((b) => (
            <li
              key={b.id}
              className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
            >
              <div>
                <p className="text-lg font-semibold">
                  {b.unit_code}, {b.place_name}
                </p>
                <p>
                  {formatSpan(b.starts_at, b.ends_at)}, {count(b.people, "person", "people")}
                </p>
                {b.came !== null && (
                  <Badge attention={!b.came}>{b.came ? t("Came") : t("Did not come")}</Badge>
                )}
              </div>
              <div className="flex flex-wrap gap-3">
                {!b.came && now >= Date.parse(b.starts_at) - early && button(b, true)}
                {b.came !== false && now >= Date.parse(b.starts_at) && button(b, false)}
              </div>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}
