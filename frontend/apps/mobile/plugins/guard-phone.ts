import { AndroidConfig, withAndroidManifest, type ConfigPlugin } from "expo/config-plugins";

/**
 * Lets the guard app own a phone that belongs to the society, and be its first screen. Both only take effect
 * after someone made the app the owner of an empty phone with a cable: see docs/operations/apps.md. The app for
 * residents has none of this.
 */
const withGuardPhone: ConfigPlugin = (config) =>
  withAndroidManifest(config, (project) => {
    const app = AndroidConfig.Manifest.getMainApplicationOrThrow(project.modResults);
    app.receiver = [
      ...(app.receiver ?? []),
      {
        $: {
          "android:name": "app.communityos.phone.Owner",
          "android:permission": "android.permission.BIND_DEVICE_ADMIN",
          "android:exported": "true",
        },
        "meta-data": [
          {
            $: {
              "android:name": "android.app.device_admin",
              "android:resource": "@xml/phone_owner",
            },
          },
        ],
        "intent-filter": [
          { action: [{ $: { "android:name": "android.app.action.DEVICE_ADMIN_ENABLED" } }] },
        ],
      },
    ] as typeof app.receiver;
    // Switched off, so that ordinary phones never ask whether this is their home screen.
    const home = {
      $: {
        "android:name": ".Home",
        "android:targetActivity": ".MainActivity",
        "android:enabled": "false",
        "android:exported": "true",
      },
      "intent-filter": [
        {
          action: [{ $: { "android:name": "android.intent.action.MAIN" } }],
          category: [
            { $: { "android:name": "android.intent.category.HOME" } },
            { $: { "android:name": "android.intent.category.DEFAULT" } },
          ],
        },
      ],
    };
    Object.assign(app, { "activity-alias": [home] });
    // Without these lines Android does not say which apps make calls and take photos.
    const { manifest } = project.modResults;
    const does = (action: string, type?: string) => ({
      action: [{ $: { "android:name": action } }],
      ...(type ? { data: [{ $: { "android:mimeType": type } }] } : {}),
    });
    manifest.queries = [
      ...(manifest.queries ?? []),
      {
        intent: [
          does("android.intent.action.DIAL"),
          does("android.media.action.IMAGE_CAPTURE"),
          does("android.intent.action.GET_CONTENT", "image/*"),
        ],
      },
    ] as typeof manifest.queries;
    return project;
  });

export default withGuardPhone;
