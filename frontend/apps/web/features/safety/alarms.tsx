"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect } from "react";

import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";

import { alarmKinds, placeOf } from "./words";

/**
 * Stands above every screen of those who answer an alarm, wherever they are working. It sounds until somebody
 * has said that they are coming.
 */
export function Alarms() {
  const { me, can, societyId } = useCurrent();
  const path = usePathname();
  const alarms = useQuery({
    queryKey: ["open-alarms", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/emergencies", {
            params: { path: { societyId }, query: { open: true } },
          }),
        )
      ).data,
    enabled: societyId !== "" && gateGoesOn(me) && can("security.emergency.answer"),
    staleTime: 0,
    refetchInterval: 5_000,
    refetchIntervalInBackground: true, // The screen of the gate may show something else.
  });
  const open = alarms.data ?? [];
  const unanswered = open.some((alarm) => !alarm.coming_by);
  useEffect(() => {
    if (unanswered) ring();
  }, [unanswered, alarms.dataUpdatedAt]);
  const elsewhere = open.filter((alarm) => path !== `/emergencies/${alarm.id}`);
  if (elsewhere.length === 0) return null;
  return (
    <div role="alert" className="space-y-3 print:hidden">
      {elsewhere.map((alarm) => (
        <Link
          key={alarm.id}
          href={`/emergencies/${alarm.id}`}
          className={`block rounded-xl px-6 py-4 ${alarm.coming_by ? "border-2 border-destructive bg-destructive-soft" : "bg-destructive text-white"}`}
        >
          <span className="block text-2xl font-semibold">
            {t("Alarm: {kind}", { kind: alarmKinds[alarm.kind] })}
          </span>
          <span className="block text-lg">
            {placeOf(alarm)}, {alarm.raised_by}
          </span>
          <span className="block font-medium underline underline-offset-4">
            {alarm.coming_by
              ? t("{coming_by} is on the way. Open", { coming_by: alarm.coming_by })
              : t("Nobody is on the way yet. Open")}
          </span>
        </Link>
      ))}
    </div>
  );
}

let sound: AudioContext | undefined;

/** Browsers stay silent until somebody has touched the page once. */
function ring() {
  sound ??= new AudioContext();
  void sound.resume();
  const now = sound.currentTime;
  const volume = sound.createGain();
  volume.gain.setValueAtTime(0.4, now);
  volume.connect(sound.destination);
  [880, 660, 880, 660].forEach((pitch, i) => {
    const tone = sound!.createOscillator();
    tone.frequency.value = pitch;
    tone.connect(volume);
    tone.start(now + i * 0.3);
    tone.stop(now + i * 0.3 + 0.25);
  });
}
