/**
 * Which apps may open the links of this installation. Android and iOS read it from the web address before links in
 * emails open in an app. See docs/operations/apps.md.
 */

/** From `id=fingerprint, id=fingerprint`. The fingerprint is that of the key with which the store signs. */
export const androidLinks = (setting = "") =>
  parts(setting).map((one) => {
    const [name, print] = one.split("=");
    if (!name || !/^([0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(print ?? ""))
      throw new Error("ANDROID_APPS must be a list of id=fingerprint.");
    return {
      relation: ["delegate_permission/common.handle_all_urls"],
      target: { namespace: "android_app", package_name: name, sha256_cert_fingerprints: [print] },
    };
  });

/** From `TEAM.id, TEAM.id`. The API is not for people, so its addresses never open in the app. */
export const appleLinks = (setting = "") => {
  const apps = parts(setting);
  if (!apps.every((one) => /^[A-Z0-9]{10}\.[A-Za-z0-9.-]+$/.test(one)))
    throw new Error("IOS_APPS must be a list of TEAM.id.");
  return (
    apps.length > 0 && {
      applinks: {
        details: [{ appIDs: apps, components: [{ "/": "/api/*", exclude: true }, { "/": "*" }] }],
      },
    }
  );
};

const parts = (setting: string) =>
  setting
    .split(",")
    .map((one) => one.trim())
    .filter(Boolean);
