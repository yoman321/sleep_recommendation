// Account and profile: the login email, the plan inputs, a password change,
// the Oura and Google Calendar connections, and log out.
import { useEffect, useState } from "react";
import type { Api, Connection, LoginInfo, User } from "../lib/api.ts";
import { isConnected } from "../lib/demo.ts";
import { checkSleep } from "../lib/onboarding.ts";
import { aiAdviceOn, lookFrom, withAiAdvice, withLook } from "../lib/settings.ts";
import type { Look } from "../lib/settings.ts";
import { Field, Notice, ZoneField, fieldOf, message, useSubmit } from "./common.tsx";
import { Calendar, Ring } from "./Icons.tsx";

export function Settings({ api, me, setMe, onLoggedOut }: { api: Api; me: User; setMe: (u: User) => void; onLoggedOut: () => void }) {
  return (
    <div className="settings">
      <header className="dash-head">
        <div>
          <p className="eyebrow">Settings</p>
          <h1>Your account</h1>
        </div>
      </header>
      <div className="settings-grid">
        <div className="settings-col">
          <Account api={api} onLoggedOut={onLoggedOut} />
          <Password api={api} />
        </div>
        <div className="settings-col">
          <Profile api={api} me={me} setMe={setMe} />
          <OuraCard api={api} me={me} />
          <GcalCard api={api} me={me} />
          <AiAdviceCard api={api} me={me} setMe={setMe} />
          <LookCard api={api} me={me} setMe={setMe} />
        </div>
      </div>
    </div>
  );
}

function Account({ api, onLoggedOut }: { api: Api; onLoggedOut: () => void }) {
  const [info, setInfo] = useState<LoginInfo | null>(null);
  const [err, setErr] = useState<unknown>(null);
  useEffect(() => {
    api.meLogin().then(setInfo, setErr);
  }, [api]);
  const out = useSubmit(async () => {
    await api.logout();
    onLoggedOut();
  });
  return (
    <section className="card">
      <h2>Sign-in</h2>
      {err != null && <Notice kind="error">{message(err)}</Notice>}
      <dl className="facts">
        <dt>Email</dt>
        <dd>{info ? (info.email ?? "No email yet") : "…"}</dd>
        <dt>Password</dt>
        <dd>{info ? (info.has_password ? "Set" : "Not set: use Forgot password on the sign-in page") : "…"}</dd>
      </dl>
      <button className="btn btn-ghost" onClick={() => out.onSubmit()} disabled={out.busy}>
        Log out of this tab
      </button>
    </section>
  );
}

function Profile({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const [name, setName] = useState(me.display_name);
  const [zone, setZone] = useState(me.timezone);
  const [hours, setHours] = useState(String(me.default_sleep_need_minutes / 60));
  const [prep, setPrep] = useState(String(me.prep_minutes));
  const [saved, setSaved] = useState(false);
  const [bad, setBad] = useState<{ field: string; message: string } | null>(null);
  const s = useSubmit(async () => {
    setSaved(false);
    const c = checkSleep(Number(hours), Number(prep));
    if (!c.ok) {
      setBad(c);
      return;
    }
    setBad(null);
    setMe(await api.updateUser(me, { display_name: name.trim(), timezone: zone, default_sleep_need_minutes: c.needMinutes, prep_minutes: c.prepMinutes }));
    setSaved(true);
  });
  return (
    <form className="card" onSubmit={s.onSubmit} noValidate>
      <h2>Profile and plan</h2>
      <Field label="Your name" name="name" value={name} onChange={setName} required={false} />
      <ZoneField value={zone} onChange={setZone} />
      <Field label="Sleep you need (hours)" name="need" type="number" inputMode="decimal" step="0.25" min="3" max="15" value={hours} onChange={setHours} error={bad?.field === "default_sleep_need_minutes"} />
      <Field label="Morning prep (minutes)" name="prep" type="number" inputMode="numeric" step="5" min="0" max="600" value={prep} onChange={setPrep} error={bad?.field === "prep_minutes"} />
      {bad && <Notice kind="error">{bad.message}</Notice>}
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      {saved && <Notice kind="ok">Saved. Tonight's plan uses it.</Notice>}
      <button className="btn btn-primary" disabled={s.busy}>
        Save
      </button>
    </form>
  );
}

function Password({ api }: { api: Api }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [done, setDone] = useState(false);
  const s = useSubmit(async () => {
    setDone(false);
    await api.changePassword(current, next);
    setCurrent("");
    setNext("");
    setDone(true);
  });
  return (
    <form className="card" onSubmit={s.onSubmit} noValidate>
      <h2>Change password</h2>
      <Field label="Current password" name="current" type="password" autoComplete="current-password" value={current} onChange={setCurrent} error={fieldOf(s.error) === "current_password"} />
      <Field label="New password" name="new" type="password" autoComplete="new-password" value={next} onChange={setNext} hint="At least 10 characters." error={fieldOf(s.error) === "new_password"} />
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      {done && <Notice kind="ok">Password changed. Anywhere else you were signed in is now signed out.</Notice>}
      <button className="btn btn-primary" disabled={s.busy}>
        Change password
      </button>
    </form>
  );
}

function OuraCard({ api, me }: { api: Api; me: User }) {
  const [conn, setConn] = useState<Connection | null | undefined>(undefined);
  const [err, setErr] = useState<unknown>(null);
  useEffect(() => {
    api.connections().then((cs) => setConn(cs.find((c) => c.provider === "oura") ?? null), setErr);
  }, [api]);
  const s = useSubmit(async () => {
    location.assign(await api.ouraAuthorize());
  });
  const active = isConnected(conn ?? null, me);
  const missing = conn?.missing_scopes ?? [];
  return (
    <section className="card">
      <h2>
        <Ring size={18} /> Oura ring
      </h2>
      {err != null && <Notice kind="error">{message(err)}</Notice>}
      {conn === undefined && err == null && <p className="muted">Checking…</p>}
      {conn === null && <p>Not connected.</p>}
      {conn && <p>{active ? "Connected." : conn.status === "revoked" || conn.status === "error" ? "The connection stopped working. Connect again." : "Not connected."}</p>}
      {active && missing.length > 0 && <Notice kind="info">Some Oura data is not shared: {missing.join(", ")}. Connect again and allow all items.</Notice>}
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      {conn !== undefined && (
        <button className="btn btn-primary" onClick={() => s.onSubmit()} disabled={s.busy}>
          {active ? "Connect again" : "Connect Oura"}
        </button>
      )}
    </section>
  );
}

// The words the Google Calendar callback may send back (gateway gcalReturn).
export const GCAL_WORDS: Record<string, string> = {
  connected: "Your Google Calendar is connected. Busy times show in your plan after the next sync.",
  oauth_denied: "Google Calendar access was not allowed. Connect again and allow access.",
  invalid_state: "That connect link expired. Start the connect again.",
  oauth_exchange_failed: "Google did not accept the connect. Try again in a minute.",
  not_configured: "Google Calendar is not set up on this server yet.",
  invalid: "The connect did not finish. Try again.",
  not_found: "Your account was not found. Sign in again.",
  internal: "Something went wrong on our side. Try again.",
};

// GcalCard connects Google Calendar. Only busy start and end times are read:
// never a title, a place or who is invited (plans/day-plan.md).
function GcalCard({ api, me }: { api: Api; me: User }) {
  const [conn, setConn] = useState<Connection | null | undefined>(undefined);
  const [err, setErr] = useState<unknown>(null);
  useEffect(() => {
    api.connections().then((cs) => setConn(cs.find((c) => c.provider === "gcal") ?? null), setErr);
  }, [api]);
  const s = useSubmit(async () => {
    location.assign(await api.gcalAuthorize());
  });
  const active = isConnected(conn ?? null, me);
  return (
    <section className="card">
      <h2>
        <Calendar size={18} /> Google Calendar
      </h2>
      <p className="muted">Your plan moves around your busy times. Only start and end times are read, never what the event is.</p>
      {err != null && <Notice kind="error">{message(err)}</Notice>}
      {conn === undefined && err == null && <p className="muted">Checking…</p>}
      {conn === null && <p>Not connected.</p>}
      {conn && <p>{active ? "Connected." : conn.status === "revoked" || conn.status === "error" ? "The connection stopped working. Connect again." : "Not connected."}</p>}
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      {conn !== undefined && (
        <button className="btn btn-primary" onClick={() => s.onSubmit()} disabled={s.busy}>
          {active ? "Connect again" : "Connect Google Calendar"}
        </button>
      )}
    </section>
  );
}

// AiAdviceCard is the person's AI switch (plans/recap-advice.md, Design 4). It
// says what goes to the model, in plain words, before it is turned on or off.
function AiAdviceCard({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const on = aiAdviceOn(me.settings);
  const s = useSubmit(async () => {
    setMe(await api.updateUser(me, { settings: withAiAdvice(me.settings, !on) }));
  });
  return (
    <form className="card" onSubmit={s.onSubmit} noValidate>
      <h2>AI advice</h2>
      <p>
        {on
          ? "On. Each morning Claude gets a short summary and suggests what to do today for a better night."
          : "Off. Nothing is sent to Claude. Your plan is made by our own rules."}
      </p>
      <p className="field-hint">
        What is sent: last night and yesterday as numbers next to your usual (sleep, heart rate, workouts), how rested you
        felt this morning, your caffeine and alcohol logs, and the start and end of today's busy times. Never your name,
        email, notes, or event titles.
      </p>
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <button className={on ? "btn btn-ghost" : "btn btn-primary"} disabled={s.busy} aria-pressed={on}>
        {on ? "Turn off" : "Turn on"}
      </button>
    </form>
  );
}

const LOOKS: [Look, string][] = [
  ["time", "Follows the time"],
  ["light", "Always light"],
  ["dark", "Always dark"],
];

// LookCard is how the app is coloured (plans/option-e-screen.md, Design 4),
// saved in users.settings.look through the API, never in the browser.
function LookCard({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const look = lookFrom(me.settings);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const choose = async (next: Look) => {
    if (busy || next === look) return;
    setBusy(true);
    setError(null);
    try {
      setMe(await api.updateUser(me, { settings: withLook(me.settings, next) }));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="card">
      <h2>Look</h2>
      <p>
        {look === "time"
          ? "The colours follow your day: sunrise at your wake time, bright at noon, sunset before bed, dark at night."
          : look === "light"
            ? "Always light, whatever the time."
            : "Always dark, whatever the time."}
      </p>
      {error != null && <Notice kind="error">{message(error)}</Notice>}
      <div className="look-buttons" role="group" aria-label="Look">
        {LOOKS.map(([value, label]) => (
          <button key={value} type="button" className={value === look ? "btn btn-primary" : "btn btn-ghost"} aria-pressed={value === look} disabled={busy} onClick={() => choose(value)}>
            {label}
          </button>
        ))}
      </div>
    </section>
  );
}
