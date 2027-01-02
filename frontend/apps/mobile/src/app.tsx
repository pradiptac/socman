import * as SplashScreen from "expo-splash-screen";
import { StatusBar } from "expo-status-bar";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  AppState,
  BackHandler,
  KeyboardAvoidingView,
  Linking,
  Pressable,
  Share,
  StyleSheet,
  Text,
  ToastAndroid,
  View,
  Platform,
} from "react-native";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { WebView, type WebViewMessageEvent } from "react-native-webview";

import { phone } from "../modules/phone";

import { screenAt, wayOf } from "./address";
import { answer, goTo, introduce, read, type Asks, type Ask } from "./bridge";
import { ChooseCode, OpenPhone, useLock } from "./locked";
import { colours, Page, Press } from "./look";
import {
  messagePermission,
  messageToken,
  prepareMessages,
  remind,
  usePressedMessage,
} from "./messages";
import { about, home } from "./settings";
import { say } from "./words";

void SplashScreen.preventAutoHideAsync();

const tell = (text: string) =>
  Platform.OS === "android" && ToastAndroid.show(text, ToastAndroid.LONG);

/** Hands an address to another app: a call, a payment, a file, a page of someone else. */
const openOutside = (address: string) => Linking.openURL(address).catch(() => tell(say.cannotOpen));

const text = (value: unknown) => (typeof value === "string" ? value : undefined);

export function App() {
  return (
    <SafeAreaProvider>
      <StatusBar style="dark" />
      <SafeAreaView style={styles.all}>
        <Screens />
      </SafeAreaView>
    </SafeAreaProvider>
  );
}

/** The web screens, and what covers them while they cannot be reached or the phone is being locked or opened. */
function Screens() {
  const web = useRef<WebView<object>>(null);
  const back = useRef(false);
  const loaded = useRef(false);
  const [round, setRound] = useState(0);
  const [start, setStart] = useState<string>();
  const [trouble, setTrouble] = useState<"connection" | "server">();
  const [opening, setOpening] = useState(false);
  const { state: lock, look } = useLock();

  const open = useCallback((path: unknown) => {
    const address = screenAt(path, home);
    if (!address) return;
    if (loaded.current) web.current?.injectJavaScript(goTo(address));
    else setStart(address);
  }, []);
  usePressedMessage(open);

  useEffect(() => {
    void prepareMessages();
    // A link in an email may have started the app.
    void Linking.getInitialURL()
      .catch(() => null)
      .then((link) => setStart((now) => now ?? screenAt(link, home) ?? home));
    const links = Linking.addEventListener("url", ({ url }) => open(url));
    const button = BackHandler.addEventListener("hardwareBackPress", () => {
      if (!back.current) return false;
      web.current?.goBack();
      return true;
    });
    return () => {
      links.remove();
      button.remove();
    };
  }, [open]);

  // Android ends the part that draws the page when memory is short, and the view with it.
  const renew = useCallback(() => {
    loaded.current = back.current = false;
    setRound((now) => now + 1);
  }, []);
  const again = useCallback(() => web.current?.reload(), []);
  useEffect(() => {
    if (!trouble) return;
    const watch = AppState.addEventListener("change", (next) => next === "active" && again());
    // A phone at the gate is always in front, and nobody may be there to press.
    const clock = setInterval(again, 15_000);
    return () => {
      watch.remove();
      clearInterval(clock);
    };
  }, [trouble, again]);
  const failed = useRef(false);
  const fail = (what: "connection" | "server") => {
    failed.current = true;
    setTrouble(what);
  };

  const does: { [A in Ask]: (values: Record<string, unknown>) => Promise<Asks[A]["gives"]> } = {
    "messages.permission": messagePermission,
    "messages.token": messageToken,
    "messages.reminder": async ({ at, title, text: words }) => {
      await remind(text(at), text(title), text(words));
      return null;
    },
    settings: async () => {
      await Linking.openSettings();
      return null;
    },
    share: async ({ text: words }) => {
      await Share.share({ message: text(words) ?? "" });
      return null;
    },
    print: async () => {
      await phone!.print("CommunityOS");
      return null;
    },
    calendar: async ({ title, place, starts, ends, allDay }) => {
      const times = [starts, ends].map((at) => Date.parse(text(at) ?? ""));
      if (times.some(Number.isNaN)) throw new Error("There is no such time.");
      await phone!.addToCalendar(
        text(title) ?? "",
        text(place) ?? "",
        times[0]!,
        times[1]!,
        allDay === true,
      );
      return null;
    },
  };
  const hear = async ({ nativeEvent }: WebViewMessageEvent) => {
    const asked = read(nativeEvent.data);
    if (!asked || !about.can.includes(asked.ask) || screenAt(nativeEvent.url, home) === null)
      return;
    const reply = (ok: boolean, value?: unknown) =>
      web.current?.injectJavaScript(answer(asked.id, ok, value));
    try {
      reply(true, await does[asked.ask](asked.with));
    } catch {
      reply(false);
    }
  };

  const closeOpening = useCallback(() => {
    setOpening(false);
    look();
  }, [look]);

  const shown = (lock && !lock.hasCode) || opening || !!trouble;
  useEffect(() => {
    // A server that takes long to answer must not keep the person before the picture of the start.
    const clock = setTimeout(() => void SplashScreen.hideAsync(), shown ? 0 : 4_000);
    return () => clearTimeout(clock);
  }, [shown]);

  if (!start) return null;
  const cover =
    lock && !lock.hasCode ? (
      <ChooseCode onDone={look} />
    ) : opening ? (
      <OpenPhone onClose={closeOpening} />
    ) : trouble ? (
      <Page
        title={trouble === "server" ? say.noAnswer : say.noConnection}
        hint={trouble === "server" ? say.noAnswerHint : say.noConnectionHint}
      >
        <Press words={say.tryAgain} onPress={again} />
      </Page>
    ) : null;

  return (
    <KeyboardAvoidingView style={styles.all} behavior="padding">
      {/* Outside the web screens: it has to work without a connection, and before anybody signed in. */}
      {lock?.hasCode && !opening && (
        <Pressable
          accessibilityRole="button"
          onPress={() => setOpening(true)}
          style={styles.bar}
          hitSlop={6}
        >
          <Text style={styles.barWords}>{say.leaveTitle}</Text>
        </Pressable>
      )}
      <WebView<object>
        key={round}
        ref={web}
        source={{ uri: start }}
        style={styles.web}
        // Questions about each address are asked below, not only about those that the package expects.
        originWhitelist={["*"]}
        onShouldStartLoadWithRequest={({ url, isTopFrame }) => {
          const way = wayOf(url, home);
          if (way === "outside" && isTopFrame !== false) void openOutside(url);
          return way === "inside";
        }}
        onOpenWindow={({ nativeEvent: { targetUrl } }) => {
          const way = wayOf(targetUrl, home);
          if (way === "inside") open(targetUrl);
          else if (way === "outside") void openOutside(targetUrl);
        }}
        injectedJavaScriptBeforeContentLoaded={introduce(about)}
        onMessage={(event) => void hear(event)}
        onNavigationStateChange={({ canGoBack, url }) => {
          back.current = canGoBack;
          // Android opens a page after a quarter of a second without an answer to the question above.
          if (wayOf(url, home) !== "inside" && url !== "about:blank") {
            web.current?.stopLoading();
            web.current?.injectJavaScript(goTo(home));
          }
        }}
        onLoadStart={() => (failed.current = false)}
        onLoadEnd={() => {
          loaded.current = true;
          if (!failed.current) setTrouble(undefined);
          void SplashScreen.hideAsync();
        }}
        onError={() => fail("connection")}
        onHttpError={({ nativeEvent: { statusCode } }) => statusCode >= 500 && fail("server")}
        renderError={() => <View style={styles.web} />}
        onRenderProcessGone={renew}
        onContentProcessDidTerminate={again}
        applicationNameForUserAgent={`CommunityOS/${about.kind}`}
        allowsInlineMediaPlayback
        mediaPlaybackRequiresUserAction={false}
        mediaCapturePermissionGrantType="grantIfSameHostElsePrompt"
        allowFileAccess={false}
        mixedContentMode="never"
        thirdPartyCookiesEnabled={false}
        geolocationEnabled={false}
        allowsBackForwardNavigationGestures
        webviewDebuggingEnabled={__DEV__}
      />
      {cover && <View style={StyleSheet.absoluteFill}>{cover}</View>}
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  all: { flex: 1, backgroundColor: colours.card },
  bar: { minHeight: 36, paddingHorizontal: 16, justifyContent: "center", alignItems: "flex-end" },
  barWords: { color: colours.soft, fontSize: 15, textDecorationLine: "underline" },
  web: { flex: 1, backgroundColor: colours.wall },
});
