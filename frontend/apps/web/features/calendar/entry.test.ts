import { expect, it } from "vitest";

import type { CalendarEntry } from "@/lib/api/client";

import { calendarFile } from "./entry";

const meeting: CalendarEntry = {
  kind: "meeting",
  id: "7d1c0c4e-0000-4000-8000-000000000001",
  title: "Annual meeting; budget, roof",
  starts_at: "2027-04-10T12:30:00Z",
  ends_at: null,
  day: "2027-04-10",
  place: "Hall\nGround floor",
  amount_minor: null,
  currency: null,
  timezone: "Asia/Kolkata",
};
const now = new Date("2027-01-02T03:04:05.678Z");

it("writes a meeting with its hour, and an hour long if nobody said when it ends", () => {
  expect(calendarFile(meeting, now).split("\r\n")).toEqual([
    "BEGIN:VCALENDAR",
    "VERSION:2.0",
    "PRODID:-//CommunityOS//Calendar//EN",
    "BEGIN:VEVENT",
    "UID:meeting-7d1c0c4e-0000-4000-8000-000000000001@communityos",
    "DTSTAMP:20270102T030405Z",
    "DTSTART:20270410T123000Z",
    "DTEND:20270410T133000Z",
    "SUMMARY:Meeting: Annual meeting\\; budget\\, roof",
    "LOCATION:Hall\\nGround floor",
    "END:VEVENT",
    "END:VCALENDAR",
    "",
  ]);
});

it("writes what is due as a whole day, which ends where the next begins", () => {
  const file = calendarFile(
    { ...meeting, kind: "bill", title: "LAKE-7", starts_at: null, day: "2027-12-31", place: "A-1" },
    now,
  );
  expect(file).toContain("DTSTART;VALUE=DATE:20271231\r\nDTEND;VALUE=DATE:20280101\r\n");
});

it("keeps every line short without cutting a character", () => {
  const title = "वार्षिक बैठक ".repeat(20).trim();
  const file = calendarFile({ ...meeting, title }, now);
  for (const line of file.split("\r\n"))
    expect(new TextEncoder().encode(line).length).toBeLessThanOrEqual(75);
  expect(file.replaceAll("\r\n ", "")).toContain(`SUMMARY:Meeting: ${title}\r\n`);
});
