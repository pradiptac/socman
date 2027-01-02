import type {
  Meeting,
  Notice,
  NoticeListItem,
  OfficeHandover,
  Resolution,
  Term,
} from "@/lib/api/client";
import { t } from "@/lib/language";

export const positions: Record<Term["position"], string> = {
  get president() {
    return t("President");
  },
  get vice_president() {
    return t("Vice president");
  },
  get secretary() {
    return t("Secretary");
  },
  get joint_secretary() {
    return t("Joint secretary");
  },
  get treasurer() {
    return t("Treasurer");
  },
  get member() {
    return t("Member");
  },
};

export const meetingKinds: Record<Meeting["kind"], string> = {
  get general() {
    return t("General meeting");
  },
  get special_general() {
    return t("Special general meeting");
  },
  get committee() {
    return t("Committee meeting");
  },
};

export const meetingStatus: Record<Meeting["status"], string> = {
  get scheduled() {
    return t("Planned");
  },
  get held() {
    return t("Held");
  },
  get cancelled() {
    return t("Cancelled");
  },
};

export const resolutionStatus: Record<Resolution["status"], string> = {
  get draft() {
    return t("Draft");
  },
  get in_review() {
    return t("Waiting for approval");
  },
  get approved() {
    return t("Approved, not published");
  },
  get published() {
    return t("Published");
  },
  get withdrawn() {
    return t("Withdrawn");
  },
};

export const categories: Record<Notice["category"], string> = {
  get general() {
    return t("General");
  },
  get maintenance() {
    return t("Maintenance");
  },
  get meeting() {
    return t("Meeting");
  },
  get safety() {
    return t("Safety");
  },
  get event() {
    return t("Event");
  },
};

export const audiences: Record<NoticeListItem["audience"], string> = {
  get everyone() {
    return t("Everyone");
  },
  get owners() {
    return t("Owners only");
  },
  get tenants() {
    return t("Tenants only");
  },
};

/** Whom a notice is for, in the middle of a sentence: "the owners in A-101 and Tower B". */
export function audienceOf(
  notice: Pick<NoticeListItem, "audience" | "place_names" | "group_name">,
): string {
  if (notice.group_name) return notice.group_name;
  const who = { everyone: t("everyone"), owners: t("the owners"), tenants: t("the tenants") }[
    notice.audience
  ];
  if (notice.place_names.length === 0) return who;
  const shown = notice.place_names.slice(0, 3);
  if (notice.place_names.length > shown.length)
    return t("{who} in {value} and more", { who, value: shown.join(", ") });
  const last = shown.pop();
  return t("{who} in {value}", {
    who,
    value: shown.length ? t("{value} and {last}", { value: shown.join(", "), last }) : last,
  });
}

export const cameAs = {
  get owner() {
    return t("Owner");
  },
  get representative() {
    return t("For the owner");
  },
};

export const handoverStatus: Record<OfficeHandover["status"], [words: string, waits: boolean]> = {
  get started(): [string, boolean] {
    return [t("Not handed over yet"), true];
  },
  get handed_over(): [string, boolean] {
    return [t("Waits for the new one to confirm"), true];
  },
  get accepted(): [string, boolean] {
    return [t("Complete"), false];
  },
  get cancelled(): [string, boolean] {
    return [t("Stopped"), false];
  },
};
