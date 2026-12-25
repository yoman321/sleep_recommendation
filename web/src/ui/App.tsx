// The page: picks a screen, holds who is signed in. The token lives in this
// tab's sessionStorage only, so closing the tab signs out.
import { useEffect, useLayoutEffect, useReducer, useState } from "react";
import { createApi } from "../lib/api.ts";
import type { User } from "../lib/api.ts";
import { gcalReturn, ouraReturn, stepFrom } from "../lib/onboarding.ts";
import { leaveDemo } from "../lib/demo.ts";
import { chooseScreen, topLinks } from "../lib/screens.ts";
import { readDeps } from "../lib/reads.ts";
import { themeFor } from "../lib/theme.ts";
import { zonedToday } from "../lib/time.ts";
import { API_BASE } from "../config.ts";
import { Forgot, Login, Reset, Signup, Verify } from "./Auth.tsx";
import type { Pending } from "./Auth.tsx";
import { Dashboard } from "./Dashboard.tsx";
import type { Tonight } from "./Dashboard.tsx";
import { Onboarding, OURA_WORDS } from "./Onboarding.tsx";
import { GCAL_WORDS, Settings } from "./Settings.tsx";
import { Notice, browserZone, message, useLoad, useNow } from "./common.tsx";
import { Gear, Moon } from "./Icons.tsx";

let signedOut = () => {};

const api = createApi({
  base: API_BASE,
  fetch: (url, init) => window.fetch(url, init),
  storage: window.sessionStorage,
  onLoggedOut: () => signedOut(),
});

// The word the Oura or Google Calendar callback sent back, read once; then
// the URL is cleaned.
const ouraWord = ouraReturn(location.search);
const gcalWord = gcalReturn(location.search);
if (location.search) history.replaceState(null, "", location.pathname + location.hash);

export function App() {
  const [, refresh] = useReducer((n: number) => n + 1, 0);
  const [me, setMe] = useState<User | null>(null);
  const [hash, setHash] = useState(location.hash);
  const [pending, setPending] = useState<Pending | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [tries, setTries] = useState(0);
  const [banner, setBanner] = useState<string | null>(ouraWord ? OURA_WORDS[ouraWord] : gcalWord ? GCAL_WORDS[gcalWord] : null);
  const bannerOk = (ouraWord ?? gcalWord) === "connected";

  useEffect(() => {
    const on = () => setHash(location.hash);
    addEventListener("hashchange", on);
    return () => removeEventListener("hashchange", on);
  }, []);

  useEffect(() => {
    signedOut = () => {
      setMe(null);
      setPending(null);
      location.hash = "#/login";
      refresh();
    };
  }, []);

  const hasToken = api.hasToken();
  useEffect(() => {
    if (!hasToken || me) return;
    setLoadError(null);
    api.me().then(setMe, setLoadError);
  }, [hasToken, me, tries]);

  const signedIn = () => {
    setPending(null);
    location.hash = "";
    refresh();
  };

  const screen = chooseScreen({ hasToken, me, hash });

  // The colours follow the time of day on every screen (plans/option-e-screen.md,
  // Design 3). Tonight's plan is read here, on the screens that have one, so one
  // read feeds the colours and the dashboard. themeFor makes every choice;
  // this only applies it, before paint, once a minute.
  const now = useNow(60_000);
  const planScreen = me !== null && (screen === "dashboard" || screen === "settings");
  const day = me ? zonedToday(me.timezone, now) : "";
  const tonight = useLoad<Tonight | null>(
    () => (planScreen && me ? api.tonight(me, new Date()) : Promise.resolve(null)),
    [planScreen, ...readDeps("tonight", me?.id ?? "", day, 0)],
  );
  const shown = tonight.data ? (tonight.data.plan ?? tonight.data.latest) : null;
  const theme = themeFor(hasToken ? me : null, planScreen ? shown : null, now, browserZone());
  const themeKey = theme.scheme + JSON.stringify(theme.vars);
  useLayoutEffect(() => {
    const root = document.documentElement;
    for (const [k, v] of Object.entries(theme.vars)) root.style.setProperty(k, v);
    root.style.colorScheme = theme.scheme;
    root.dataset.scheme = theme.scheme;
  }, [themeKey]);
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [screen]);
  const showBanner = banner && !(ouraWord === "connected" && me && stepFrom(me.settings) === "oura");

  if (screen === "login") return <Login api={api} onSignedIn={signedIn} />;
  if (screen === "signup") return <Signup api={api} onPending={setPending} />;
  if (screen === "verify") return <Verify api={api} pending={pending} onSignedIn={signedIn} />;
  if (screen === "forgot") return <Forgot api={api} onPending={setPending} />;
  if (screen === "reset") return <Reset api={api} pending={pending} onSignedIn={signedIn} />;
  if (screen === "loading" || !me) {
    return (
      <div className="loading">
        {loadError != null ? (
          <div className="card">
            <Notice kind="error">{message(loadError)}</Notice>
            <button className="btn btn-primary" onClick={() => setTries((n) => n + 1)}>
              Try again
            </button>
          </div>
        ) : (
          <p className="muted">
            <Moon /> Loading…
          </p>
        )}
      </div>
    );
  }
  if (screen === "onboarding") return <Onboarding api={api} me={me} setMe={setMe} ouraWord={ouraWord} />;

  return (
    <div className="shell">
      <nav className="topbar">
        <a className="brand" href="#/">
          <Moon size={20} /> Sleep planner
        </a>
        <div className="topbar-links">
          {topLinks(me).map((l) =>
            l === "today" ? (
              <a key={l} href="#/" aria-current={screen === "dashboard" ? "page" : undefined}>
                Today
              </a>
            ) : l === "settings" ? (
              <a key={l} href="#/settings" aria-current={screen === "settings" ? "page" : undefined}>
                <Gear size={18} /> Settings
              </a>
            ) : (
              <button key={l} type="button" onClick={() => leaveDemo(api, () => signedOut())}>
                Leave demo
              </button>
            ),
          )}
        </div>
      </nav>
      {showBanner && (
        <div className="banner-wrap">
          <Notice kind={bannerOk ? "ok" : "error"}>
            {banner}{" "}
            <button className="link" onClick={() => setBanner(null)}>
              Dismiss
            </button>
          </Notice>
        </div>
      )}
      <main className="content">
        {screen === "settings" ? (
          <Settings api={api} me={me} setMe={setMe} onLoggedOut={() => signedOut()} />
        ) : (
          <Dashboard api={api} me={me} now={now} tonight={{ ...tonight, data: tonight.data ?? null, loading: tonight.loading || (tonight.data === null && tonight.error == null) }} />
        )}
      </main>
    </div>
  );
}
