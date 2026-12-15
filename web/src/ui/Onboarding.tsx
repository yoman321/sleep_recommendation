// First-run setup, one step at a time (plans/web-app.md, Design 1). Each step
// saves settings.onboarding_step, so a reload comes back to the same step.
import { useEffect, useState } from "react";
import type { Api, Connection, User } from "../lib/api.ts";
import { STEPS, checkSleep, next, stepFrom, withStep } from "../lib/onboarding.ts";
import type { Step } from "../lib/onboarding.ts";
import { Field, Notice, ZoneField, browserZone, message, useSubmit } from "./common.tsx";
import { Bed, Coffee, Leaf, Moon, Ring, Sun } from "./Icons.tsx";

const LABELS: Record<Step, string> = { welcome: "Welcome", profile: "You", sleep: "Sleep", oura: "Ring", done: "Ready" };

export function Onboarding({ api, me, setMe, ouraWord }: { api: Api; me: User; setMe: (u: User) => void; ouraWord: string | null }) {
  const saved = stepFrom(me.settings);
  // Back from Oura during setup with a good connect: show the last step.
  const [view, setView] = useState<Step>(saved === "oura" && ouraWord === "connected" ? "done" : saved);

  const save = async (patch: Partial<User>, step: Step) => {
    const u = await api.updateUser(me, { ...patch, settings: withStep(me.settings, step) });
    setMe(u);
    setView(step);
  };

  return (
    <div className="onboarding">
      <header className="onboarding-head">
        <span className="brand">
          <Moon size={20} /> Sleep planner
        </span>
        <ol className="steps" aria-label="Setup steps">
          {STEPS.map((s, i) => (
            <li key={s} className={i < STEPS.indexOf(view) ? "step-done" : s === view ? "step-now" : ""} aria-current={s === view ? "step" : undefined}>
              <span className="step-dot">{i + 1}</span>
              <span className="step-name">{LABELS[s]}</span>
            </li>
          ))}
        </ol>
      </header>
      <main className="onboarding-card card">
        {view === "welcome" && <Welcome me={me} onNext={() => save({}, next("welcome"))} />}
        {view === "profile" && <Profile me={me} onSave={(p) => save(p, next("profile"))} />}
        {view === "sleep" && <Sleep me={me} onSave={(p) => save(p, next("sleep"))} onBack={() => setView("profile")} />}
        {view === "oura" && <Oura api={api} ouraWord={ouraWord} onSkip={() => setView("done")} onBack={() => setView("sleep")} />}
        {view === "done" && <Done connected={ouraWord === "connected"} onFinish={() => save({}, "done")} />}
      </main>
    </div>
  );
}

function Welcome({ me, onNext }: { me: User; onNext: () => Promise<void> }) {
  const s = useSubmit(onNext);
  return (
    <section className="ob-step">
      <h1>Hi{me.display_name ? `, ${me.display_name}` : ""}. Let's plan better nights.</h1>
      <p className="lead">Three short steps, about a minute. Then each evening you get a plan built from your own days and nights.</p>
      <ul className="ob-points">
        <li>
          <Coffee /> When to have your last coffee
        </li>
        <li>
          <Leaf /> When to start winding down
        </li>
        <li>
          <Bed /> When to be in bed, and when you'll wake
        </li>
      </ul>
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <button className="btn btn-primary" onClick={() => s.onSubmit()} disabled={s.busy}>
        Let's start
      </button>
    </section>
  );
}

function Profile({ me, onSave }: { me: User; onSave: (p: Partial<User>) => Promise<void> }) {
  const [name, setName] = useState(me.display_name);
  // A user made by the CLI starts in UTC; the browser's zone is a better guess.
  const [zone, setZone] = useState(me.timezone === "UTC" ? browserZone() : me.timezone);
  const s = useSubmit(() => onSave({ display_name: name.trim(), timezone: zone }));
  return (
    <form className="ob-step" onSubmit={s.onSubmit} noValidate>
      <h1>About you</h1>
      <p className="lead">Your plan's times are in your own time zone.</p>
      <Field label="Your name" name="name" autoComplete="given-name" value={name} onChange={setName} required={false} />
      <ZoneField value={zone} onChange={setZone} />
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <div className="ob-actions">
        <button className="btn btn-primary" disabled={s.busy}>
          Next
        </button>
      </div>
    </form>
  );
}

function Sleep({ me, onSave, onBack }: { me: User; onSave: (p: Partial<User>) => Promise<void>; onBack: () => void }) {
  const [hours, setHours] = useState(String(me.default_sleep_need_minutes / 60));
  const [prep, setPrep] = useState(String(me.prep_minutes));
  const [bad, setBad] = useState<{ field: string; message: string } | null>(null);
  const s = useSubmit(async () => {
    const c = checkSleep(Number(hours), Number(prep));
    if (!c.ok) {
      setBad(c);
      return;
    }
    setBad(null);
    await onSave({ default_sleep_need_minutes: c.needMinutes, prep_minutes: c.prepMinutes });
  });
  return (
    <form className="ob-step" onSubmit={s.onSubmit} noValidate>
      <h1>Your sleep</h1>
      <p className="lead">A starting point. Once your ring has a few weeks of nights, your plan learns your real need.</p>
      <Field label="Sleep you need (hours)" name="need" type="number" inputMode="decimal" step="0.25" min="3" max="15" value={hours} onChange={setHours} hint="Most adults need 7 to 9 hours." error={bad?.field === "default_sleep_need_minutes"} />
      <Field label="Morning prep (minutes)" name="prep" type="number" inputMode="numeric" step="5" min="0" max="600" value={prep} onChange={setPrep} hint="Time between waking and leaving, so the wake time fits your morning." error={bad?.field === "prep_minutes"} />
      {bad && <Notice kind="error">{bad.message}</Notice>}
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <div className="ob-actions">
        <button type="button" className="btn btn-ghost" onClick={onBack}>
          Back
        </button>
        <button className="btn btn-primary" disabled={s.busy}>
          Next
        </button>
      </div>
    </form>
  );
}

export const OURA_WORDS: Record<string, string> = {
  connected: "Your Oura ring is connected.",
  oauth_denied: "Oura access was not allowed. Connect again and allow all items.",
  invalid_state: "That connect link expired. Start the connect again.",
  oauth_exchange_failed: "Oura did not accept the connect. Try again in a minute.",
  not_configured: "Oura is not set up on this server yet.",
  invalid: "The connect did not finish. Try again.",
  not_found: "Your account was not found. Sign in again.",
  internal: "Something went wrong on our side. Try again.",
};

function Oura({ api, ouraWord, onSkip, onBack }: { api: Api; ouraWord: string | null; onSkip: () => void; onBack: () => void }) {
  const [conn, setConn] = useState<Connection | null>(null);
  useEffect(() => {
    api.connections().then((cs) => setConn(cs.find((c) => c.provider === "oura") ?? null), () => setConn(null));
  }, [api]);
  const s = useSubmit(async () => {
    // Same tab, so this tab's sign-in is still here when Oura sends you back.
    location.assign(await api.ouraAuthorize());
  });
  const active = conn?.status === "active" && conn.has_tokens;
  return (
    <section className="ob-step">
      <h1>Connect your Oura ring</h1>
      <p className="lead">We read your sleep, readiness and activity to plan your nights. We never ask for your Oura email.</p>
      {ouraWord && ouraWord !== "connected" && <Notice kind="error">{OURA_WORDS[ouraWord]}</Notice>}
      {active ? (
        <Notice kind="ok">
          <Ring size={18} /> Oura is connected.
        </Notice>
      ) : null}
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <div className="ob-actions">
        <button type="button" className="btn btn-ghost" onClick={onBack}>
          Back
        </button>
        <button type="button" className="btn btn-ghost" onClick={onSkip}>
          {active ? "Next" : "Skip for now"}
        </button>
        {!active && (
          <button type="button" className="btn btn-primary" onClick={() => s.onSubmit()} disabled={s.busy}>
            <Ring size={18} /> Connect Oura
          </button>
        )}
      </div>
    </section>
  );
}

function Done({ connected, onFinish }: { connected: boolean; onFinish: () => Promise<void> }) {
  const s = useSubmit(onFinish);
  return (
    <section className="ob-step ob-done">
      <div className="ob-done-icon">
        <Sun size={40} />
      </div>
      <h1>You're all set</h1>
      <p className="lead">
        {connected ? "Your ring is connected. " : ""}Your first plan arrives this evening. Your dashboard fills in as your ring syncs.
      </p>
      {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
      <button className="btn btn-primary" onClick={() => s.onSubmit()} disabled={s.busy}>
        Go to my dashboard
      </button>
    </section>
  );
}
