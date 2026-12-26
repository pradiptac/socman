/** Browsers still list some zones under their old names. */
const renamed: Record<string, string> = {
  get "Asia/Calcutta"() {
    return "Asia/Kolkata";
  },
};

export function TimezoneOptions({ current }: { current?: string }) {
  const zones = new Set(Intl.supportedValuesOf("timeZone").map((zone) => renamed[zone] ?? zone));
  if (current) zones.add(current);
  return [...zones].sort().map((zone) => (
    <option key={zone} value={zone}>
      {zone.replaceAll("_", " ")}
    </option>
  ));
}
