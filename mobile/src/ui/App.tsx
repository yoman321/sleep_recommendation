// The phone app: holds who is signed in and which screen shows
// (plans/mobile-app.md, Design 1). The token lives only in the keychain
// (src/secure.ts, I1); the route is a state value holding web's hash strings,
// so web's chooseScreen decides every screen but Privacy.
import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { AppState, BackHandler, Pressable, ScrollView, StatusBar, View } from "react-native";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { createApi } from "../../../web/src/lib/api.ts";
import type { Api, User } from "../../../web/src/lib/api.ts";
import { readDeps } from "../../../web/src/lib/reads.ts";
import { themeFor } from "../../../web/src/lib/theme.ts";
import { zonedToday } from "../../../web/src/lib/time.ts";
import { BASE } from "../config.ts";
import { PHONE_KEPT, afterSignOut, saveSignIn, signOut } from "../lib/account.ts";
import type { After } from "../lib/account.ts";
import { palette } from "../lib/colors.ts";
import { PRIVACY_ROUTE, backRoute, mobileLinks, mobileScreen } from "../lib/routes.ts";
import { loadStore } from "../lib/store.ts";
import type { TokenStore } from "../lib/store.ts";
import { message } from "../lib/words.ts";
import { secureBackend } from "../secure.ts";
import { Forgot, Login, Reset, Signup, Verify } from "./Auth.tsx";
import type { Pending } from "./Auth.tsx";
import { Dashboard } from "./Dashboard.tsx";
import type { Tonight } from "./Dashboard.tsx";
import { Onboarding } from "./Onboarding.tsx";
import { Privacy } from "./Privacy.tsx";
import { Settings } from "./Settings.tsx";
import { Button, Card, LinkButton, Notice, PaletteContext, Txt, phoneZone, s, useLoad, useNow } from "./common.tsx";
import { GearIcon, MoonIcon } from "./Icons.tsx";

export function App() {
  return (
    <SafeAreaProvider>
      <Root />
    </SafeAreaProvider>
  );
}

function Root() {
  const [store, setStore] = useState<TokenStore | null>(null);
  const [storeError, setStoreError] = useState<unknown>(null);
  useEffect(() => {
    loadStore(secureBackend).then(setStore, setStoreError);
  }, []);
  const now = useNow(60_000);
  const look = palette(themeFor(null, null, now, phoneZone()).vars);
  if (!BASE.ok || storeError != null || !store) {
    return (
      <Frame palette={look} scheme="light">
        <View style={s.page}>
          {!BASE.ok ? <Notice kind="error">{BASE.message}</Notice> : storeError != null ? <Notice kind="error">This phone could not open its keychain. Close the app and open it again.</Notice> : <Txt tone="footSub">Loading…</Txt>}
        </View>
      </Frame>
    );
  }
  return <SignedIn store={store} base={BASE.base} />;
}

// Frame paints the page colour behind the safe area and sets the status bar.
function Frame(props: { palette: Record<string, string>; scheme: "light" | "dark"; children: ReactNode }) {
  return (
    <PaletteContext.Provider value={props.palette}>
      <StatusBar barStyle={props.scheme === "dark" ? "light-content" : "dark-content"} />
      <SafeAreaView style={{ flex: 1, backgroundColor: props.palette.page }}>{props.children}</SafeAreaView>
    </PaletteContext.Provider>
  );
}

let onLoggedOut = () => {};

function SignedIn({ store, base }: { store: TokenStore; base: string }) {
  const api: Api = useMemo(() => createApi({ base, fetch: (u, i) => fetch(u, i), storage: store, onLoggedOut: () => onLoggedOut() }), [store, base]);
  const [route, setRoute] = useState("");
  const [from, setFrom] = useState<string | null>(null);
  const [me, setMe] = useState<User | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [notice, setNotice] = useState<{ kind: "error" | "ok"; text: string } | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [tries, setTries] = useState(0);
  const [, setTick] = useState(0);
  const [active, setActive] = useState(0);

  // go moves to a route; Privacy remembers where it came from, for Back.
  const go = useCallback(
    (r: string) => {
      if (r === PRIVACY_ROUTE) setFrom(route === PRIVACY_ROUTE ? from : route);
      setRoute(r);
    },
    [route, from],
  );

  // The typed password is needed only on Verify and Reset; leaving them drops it.
  useEffect(() => {
    if (route !== "#/verify" && route !== "#/reset") setPending(null);
  }, [route]);

  const finish = useCallback((after: After) => {
    setMe(null);
    setPending(null);
    setRoute(after.route);
    setNotice(after.notice ? { kind: "error", text: after.notice } : null);
    setTick((n) => n + 1);
  }, []);

  // A 401 cleared the store: wait for the keychain, then show sign-in.
  useEffect(() => {
    onLoggedOut = () => {
      store.flush().then(
        () => finish({ route: "#/login", notice: null }),
        () => finish({ route: "#/login", notice: PHONE_KEPT }),
      );
    };
  }, [store, finish]);

  const hasToken = api.hasToken();
  useEffect(() => {
    if (!hasToken || me) return;
    setLoadError(null);
    api.me().then(setMe, setLoadError);
  }, [hasToken, me, tries, api]);

  // After each call that keeps a token: wait for the keychain, say if it failed.
  const signedIn = useCallback(async () => {
    const n = await saveSignIn(store);
    setPending(null);
    setNotice(n ? { kind: "error", text: n } : null);
    setRoute("");
    setTick((x) => x + 1);
  }, [store]);

  const leave = useCallback(async () => finish(afterSignOut(await signOut(api, store))), [api, store, finish]);

  // Coming back to the app reads the clock and the plan again.
  useEffect(() => {
    const sub = AppState.addEventListener("change", (st) => {
      if (st === "active") setActive((n) => n + 1);
    });
    return () => sub.remove();
  }, []);

  const screen = mobileScreen(route, { hasToken, me });

  useEffect(() => {
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      const r = backRoute(screen, from);
      if (r === null) return false;
      setRoute(r);
      return true;
    });
    return () => sub.remove();
  }, [screen, from]);

  const now = useNow(60_000);
  const planScreen = me !== null && (screen === "dashboard" || screen === "settings");
  const day = me ? zonedToday(me.timezone, now) : "";
  const tonight = useLoad<Tonight | null>(
    () => (planScreen && me ? api.tonight(me, new Date()) : Promise.resolve(null)),
    [planScreen, active, ...readDeps("tonight", me?.id ?? "", day, 0)],
  );
  const shown = tonight.data ? (tonight.data.plan ?? tonight.data.latest) : null;
  const theme = themeFor(hasToken ? me : null, planScreen ? shown : null, now, phoneZone());
  const p = palette(theme.vars);

  let body: ReactNode;
  if (screen === "privacy") body = <Privacy onBack={() => setRoute(backRoute("privacy", from) ?? "#/")} />;
  else if (screen === "login") body = <Login api={api} go={go} onSignedIn={signedIn} />;
  else if (screen === "signup") body = <Signup api={api} go={go} onPending={(x) => { setPending(x); go("#/verify"); }} />;
  else if (screen === "verify") body = <Verify api={api} go={go} pending={pending} onSignedIn={signedIn} />;
  else if (screen === "forgot") body = <Forgot api={api} go={go} onPending={(x) => { setPending(x); go("#/reset"); }} />;
  else if (screen === "reset") body = <Reset api={api} go={go} pending={pending} onSignedIn={signedIn} />;
  else if (screen === "loading" || !me) {
    body = (
      <ScrollView contentContainerStyle={s.page}>
        {loadError != null ? (
          <Card>
            <Notice kind="error">{message(loadError)}</Notice>
            <Button title="Try again" onPress={() => setTries((n) => n + 1)} />
          </Card>
        ) : (
          <Txt tone="footSub">Loading…</Txt>
        )}
      </ScrollView>
    );
  } else if (screen === "onboarding") body = <Onboarding api={api} me={me} setMe={setMe} />;
  else {
    body = (
      <View style={{ flex: 1 }}>
        <View style={[s.row, { paddingHorizontal: 16, paddingVertical: 10, justifyContent: "space-between" }]}>
          <Pressable accessibilityRole="link" onPress={() => go("#/")} style={s.row}>
            <MoonIcon color={p.footInk} />
            <Txt tone="foot" bold size={17}>
              Sleep planner
            </Txt>
          </Pressable>
          <View style={s.row}>
            {mobileLinks(me).map((l) =>
              l === "today" ? (
                screen === "dashboard" ? null : <LinkButton key={l} title="Today" onPress={() => go("#/")} onPage />
              ) : l === "settings" ? (
                screen === "settings" ? null : (
                  <Pressable key={l} accessibilityRole="link" accessibilityLabel="Settings" onPress={() => go("#/settings")} style={[s.row, { paddingVertical: 8 }]}>
                    <GearIcon color={p.pageLabel} />
                    <Txt tone="pageLabel" bold>
                      Settings
                    </Txt>
                  </Pressable>
                )
              ) : l === "privacy" ? (
                <LinkButton key={l} title="Privacy" onPress={() => go(PRIVACY_ROUTE)} onPage />
              ) : (
                <LinkButton key={l} title="Leave demo" onPress={leave} onPage />
              ),
            )}
          </View>
        </View>
        {screen === "settings" ? (
          <Settings api={api} me={me} setMe={setMe} store={store} go={go} onDone={finish} />
        ) : (
          <Dashboard api={api} me={me} now={now} active={active} tonight={{ ...tonight, data: tonight.data ?? null, loading: tonight.loading || (tonight.data === null && tonight.error == null) }} />
        )}
      </View>
    );
  }

  return (
    <Frame palette={p} scheme={theme.scheme}>
      {notice && (
        <View style={{ paddingHorizontal: 16, paddingTop: 8 }}>
          <Notice kind={notice.kind}>{notice.text}</Notice>
          <LinkButton title="Dismiss" onPress={() => setNotice(null)} onPage />
        </View>
      )}
      {body}
    </Frame>
  );
}
