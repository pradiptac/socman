"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { z } from "zod";

import { FormDialog, Input } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { toTime } from "@/features/visitors/schedule";
import { api, call } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { pointsOf, readTimes } from "./words";

export const routeForm = z.object({
  name: text(60),
  due_minutes: z.string().transform((typed, ctx) => {
    const times = readTimes(typed);
    if (times && times.length <= 24) return times;
    ctx.addIssue({ code: "custom", message: t("Enter times such as 22:00, 01:00.") });
    return z.NEVER;
  }),
});

export function Patrols() {
  const router = useRouter();
  const { may, societyId } = useCurrent();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const path = { params: { path: { societyId } } };
  const routes = useQuery({
    queryKey: ["patrol-routes", societyId],
    queryFn: async () => (await call(api.GET("/societies/{societyId}/patrol-routes", path))).data,
  });
  const misses = useQuery({
    queryKey: ["patrol-misses", societyId],
    queryFn: async () => (await call(api.GET("/societies/{societyId}/patrol-misses", path))).data,
  });
  const rounds = usePages(["patrol-rounds", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/patrol-rounds", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Patrols")}
        intro={t("Guards scan a printed code at each point. Nobody follows where they are.")}
        action={
          may("security.patrol.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a patrol")}
            </Button>
          )
        }
      />
      <div className="space-y-10">
        <Loaded query={routes}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>{t("There is no patrol yet. Add one, and then the points to pass.")}</Empty>
              ) : (
                <ul className="divide-y divide-border">
                  {rows.map((route) => (
                    <li key={route.id} className="px-4 py-3">
                      <Link href={`/patrols/${route.id}`} className="link text-lg">
                        {route.name}
                      </Link>{" "}
                      {route.status === "closed" && <Badge>{t("No longer walked")}</Badge>}
                      {route.status === "active" && route.point_count === 0 && (
                        <Badge attention>{t("Has no points yet")}</Badge>
                      )}
                      <p className="text-sm text-muted-foreground">
                        {route.point_count === 1
                          ? t("1 point")
                          : t("{point_count} points", { point_count: route.point_count })}
                        {route.due_minutes.length > 0
                          ? t(", due at {value}", {
                              value: route.due_minutes.map(toTime).join(", "),
                            })
                          : t(", at no fixed time")}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </Panel>
          )}
        </Loaded>
        {!!misses.data?.length && (
          <Section title={t("Not walked in the last 14 days")}>
            <Panel>
              <ul className="divide-y divide-border">
                {misses.data.map((miss) => (
                  <li key={miss.id} className="border-l-4 border-warning px-4 py-3">
                    <span className="font-medium">{miss.route_name}</span>
                    <span className="text-muted-foreground">
                      {t(", due {value}", { value: atTime(miss.due_at) })}
                    </span>
                  </li>
                ))}
              </ul>
            </Panel>
          </Section>
        )}
        <Section title={t("Rounds")}>
          <Loaded query={rounds}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>{t("Nobody has walked a round yet.")}</Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Patrol")}</th>
                        <th scope="col">{t("Guard")}</th>
                        <th scope="col">{t("Started")}</th>
                        <th scope="col">{t("Result")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((round) => (
                        <tr key={round.id}>
                          <td>
                            <Link href={`/patrol-rounds/${round.id}`} className="link">
                              {round.route_name}
                            </Link>
                            {round.note && (
                              <p className="text-sm text-muted-foreground">{round.note}</p>
                            )}
                          </td>
                          <td data-label={t("Guard")}>{round.guard_name}</td>
                          <td data-label={t("Started")}>{atTime(round.started_at)}</td>
                          <td data-label={t("Result")}>
                            {round.points === null ? (
                              <Badge>{t("On the way")}</Badge>
                            ) : (
                              <Badge attention={round.scanned < round.points}>
                                {pointsOf(round.scanned, round.points)}
                              </Badge>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
                <LoadMore query={rounds} words={t("Show earlier rounds")} />
              </Panel>
            )}
          </Loaded>
        </Section>
      </div>
      {open && (
        <FormDialog
          title={t("Add a patrol")}
          schema={routeForm}
          defaults={{ name: "", due_minutes: "" }}
          save={t("Add patrol")}
          onClose={close}
          onSave={async (body) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/patrol-routes", { ...path, body }),
            );
            router.push(`/patrols/${data.id}`);
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} hint={t("Such as Night round.")} />
              <Input
                form={form}
                name="due_minutes"
                label={t("When it is due each day (optional)")}
                hint={t(
                  "Such as 22:00, 01:00, 04:00. You are told if nobody starts within half an hour.",
                )}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
