"use client";

import { t } from "@/lib/language";

/** What happens to the data of a person who deletes their account. The same words in the app and on the web page. */
export function DeletionWords() {
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <h2>{t("What is deleted")}</h2>
        <ul className="list-disc space-y-1 pl-5">
          <li>{t("Your login, on every device, in every society at once.")}</li>
          <li>{t("The email address and the phone number of your account.")}</li>
          <li>{t("Your choices about messages, and the devices that get them.")}</li>
          <li>{t("Your adverts end, and your conversations stop.")}</li>
          <li>{t("Your place in groups, and any task you had in the society.")}</li>
        </ul>
      </div>
      <div className="space-y-2">
        <h2>{t("What stays")}</h2>
        <ul className="list-disc space-y-1 pl-5">
          <li>{t("Bills and payments, because the society has to keep its accounts.")}</li>
          <li>{t("Records of the gate, and who did what in the app.")}</li>
          <li>
            {t(
              "What the office of your society holds about you as a resident. Ask the office to remove it when you move out.",
            )}
          </li>
          <li>{t("What you wrote, with your name beside it.")}</li>
        </ul>
        <p>{t("How long it stays is not decided yet. You can ask the office about it.")}</p>
      </div>
    </div>
  );
}
