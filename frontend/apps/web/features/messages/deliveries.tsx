import { Panel } from "@/components/ui";
import type { ChannelProgress } from "@/lib/api/client";
import { t } from "@/lib/language";

import { channels as names } from "./words";

/** How many messages went out, are under way, or could not be delivered. */
export function Deliveries({ channels }: { channels: ChannelProgress[] }) {
  if (channels.length === 0) return null;
  return (
    <Panel className="max-w-2xl">
      <table className="table">
        <thead>
          <tr>
            <th scope="col">{t("Sent by")}</th>
            <th scope="col" className="amount">
              {t("Sent")}
            </th>
            <th scope="col" className="amount">
              {t("On the way")}
            </th>
            <th scope="col" className="amount">
              {t("Not delivered")}
            </th>
          </tr>
        </thead>
        <tbody>
          {channels.map(({ channel, sent, waiting, failed }) => (
            <tr key={channel}>
              <td className="font-medium">{names[channel]}</td>
              <td data-label={t("Sent")} className="amount">
                {sent}
              </td>
              <td data-label={t("On the way")} className="amount">
                {waiting}
              </td>
              <td data-label={t("Not delivered")} className="amount">
                {failed}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  );
}
