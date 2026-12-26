// Account and profile on the phone (plans/mobile-app.md, Designs 1, 3 and 5),
// as web's Settings: the sign-in, a password change, the plan inputs, the
// Oura and Google Calendar state, AI advice, the look, Privacy, and deleting
// the account. Connections are state only: connecting happens on the web page.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ScrollView, View } from "react-native";
import type { Api, Connection, LoginInfo, User } from "../../../web/src/lib/api.ts";
import { isConnected } from "../../../web/src/lib/demo.ts";
import { checkSleep } from "../../../web/src/lib/onboarding.ts";
import { aiAdviceOn, lookFrom, withAiAdvice, withLook } from "../../../web/src/lib/settings.ts";
import type { Look } from "../../../web/src/lib/settings.ts";
import { afterDelete, afterSignOut, confirmDelete, deleteAccount, saveSignIn, signOut } from "../lib/account.ts";
import type { After } from "../lib/account.ts";
import { PRIVACY_ROUTE } from "../lib/routes.ts";
import type { TokenStore } from "../lib/store.ts";
import { message } from "../lib/words.ts";
import { Button, Card, Eyebrow, Field, H, LinkButton, Notice, Txt, ZoneField, fieldOf, s, useLoad, useSubmit } from "./common.tsx";
import { CalendarIcon, RingIcon } from "./Icons.tsx";

export function Settings({ api, me, setMe, store, go, onDone }: { api: Api; me: User; setMe: (u: User) => void; store: TokenStore; go: (route: string) => void; onDone: (after: After) => void }) {
  const conns = useLoad(() => api.connections(), [api]);
  return (
    <ScrollView contentContainerStyle={s.page} keyboardShouldPersistTaps="handled">
      <Eyebrow tone="footSub">Settings</Eyebrow>
      <H tone="foot" size={24}>
        Your account
      </H>
      <View style={{ height: 8 }} />
      <Account api={api} store={store} onDone={onDone} />
      <Password api={api} store={store} />
      <Profile api={api} me={me} setMe={setMe} />
      <ConnCard
        title="Oura ring"
        icon={<RingIcon size={18} />}
        provider="oura"
        me={me}
        conns={conns}
        extra={(c) => {
          const missing = c.missing_scopes ?? [];
          return isConnected(c, me) && missing.length > 0 ? <Notice kind="info">{`Some Oura data is not shared: ${missing.join(", ")}. Connect again on the web page and allow all items.`}</Notice> : null;
        }}
      />
      <ConnCard
        title="Google Calendar"
        icon={<CalendarIcon size={18} />}
        provider="gcal"
        me={me}
        conns={conns}
        blurb="Your plan moves around your busy times. Only start and end times are read, never what the event is."
      />
      <AiAdviceCard api={api} me={me} setMe={setMe} />
      <LookCard api={api} me={me} setMe={setMe} />
      <LinkButton title="Privacy" onPress={() => go(PRIVACY_ROUTE)} onPage />
      <DeleteCard api={api} me={me} store={store} onDone={onDone} />
    </ScrollView>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <View style={{ marginBottom: 8 }}>
      <Txt tone="sub" size={13} bold>
        {label}
      </Txt>
      <Txt>{value}</Txt>
    </View>
  );
}

function Account({ api, store, onDone }: { api: Api; store: TokenStore; onDone: (after: After) => void }) {
  const [info, setInfo] = useState<LoginInfo | null>(null);
  const [err, setErr] = useState<unknown>(null);
  useEffect(() => {
    api.meLogin().then(setInfo, setErr);
  }, [api]);
  const out = useSubmit(async () => onDone(afterSignOut(await signOut(api, store))));
  return (
    <Card>
      <H>Sign-in</H>
      {err != null && <Notice kind="error">{message(err)}</Notice>}
      <Fact label="Email" value={info ? (info.email ?? "No email yet") : "…"} />
      <Fact label="Password" value={info ? (info.has_password ? "Set" : "Not set: use Forgot password on the sign-in page") : "…"} />
      {out.error != null && <Notice kind="error">{message(out.error)}</Notice>}
      <Button title="Sign out" onPress={out.onSubmit} busy={out.busy} secondary />
    </Card>
  );
}

function Password({ api, store }: { api: Api; store: TokenStore }) {
  const [current, setCurrent] = useState("");
  const [fresh, setFresh] = useState("");
  const [done, setDone] = useState(false);
  const [kept, setKept] = useState<string | null>(null);
  const sub = useSubmit(async () => {
    setDone(false);
    setKept(null);
    await api.changePassword(current, fresh);
    setCurrent("");
    setFresh("");
    const n = await saveSignIn(store);
    if (n !== null) setKept(n);
    else setDone(true);
  });
  return (
    <Card>
      <H>Change password</H>
      <Field label="Current password" secure autoComplete="password" value={current} onChange={setCurrent} error={fieldOf(sub.error) === "current_password"} />
      <Field label="New password" secure autoComplete="new-password" value={fresh} onChange={setFresh} hint="At least 10 characters." error={fieldOf(sub.error) === "new_password"} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      {kept !== null && <Notice kind="error">{kept}</Notice>}
      {done && <Notice kind="ok">Password changed. Anywhere else you were signed in is now signed out.</Notice>}
      <Button title="Change password" onPress={sub.onSubmit} busy={sub.busy} />
    </Card>
  );
}

function Profile({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const [name, setName] = useState(me.display_name);
  const [zone, setZone] = useState(me.timezone);
  const [hours, setHours] = useState(String(me.default_sleep_need_minutes / 60));
  const [prep, setPrep] = useState(String(me.prep_minutes));
  const [saved, setSaved] = useState(false);
  const [bad, setBad] = useState<{ field: string; message: string } | null>(null);
  const sub = useSubmit(async () => {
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
    <Card>
      <H>Profile and plan</H>
      <Field label="Your name" autoComplete="name" value={name} onChange={setName} />
      <ZoneField value={zone} onChange={setZone} />
      <Field label="Sleep you need (hours)" keyboard="decimal-pad" value={hours} onChange={setHours} error={bad?.field === "default_sleep_need_minutes"} />
      <Field label="Morning prep (minutes)" keyboard="number-pad" value={prep} onChange={setPrep} error={bad?.field === "prep_minutes"} />
      {bad && <Notice kind="error">{bad.message}</Notice>}
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      {saved && <Notice kind="ok">Saved. Tonight's plan uses it.</Notice>}
      <Button title="Save" onPress={sub.onSubmit} busy={sub.busy} />
    </Card>
  );
}

// ConnCard shows one connection's state. The phone opens no authorize URL:
// connecting happens on the web page (plans/mobile-app.md, Design 1).
function ConnCard(props: {
  title: string;
  icon: ReactNode;
  provider: string;
  me: User;
  conns: { data: Connection[] | null; error: unknown; loading: boolean };
  blurb?: string;
  extra?: (c: Connection) => ReactNode;
}) {
  const { data, error, loading } = props.conns;
  const conn = data ? (data.find((c) => c.provider === props.provider) ?? null) : null;
  const active = isConnected(conn, props.me);
  return (
    <Card>
      <View style={s.row}>
        {props.icon}
        <H>{props.title}</H>
      </View>
      {props.blurb ? (
        <Txt tone="sub" style={{ marginBottom: 8 }}>
          {props.blurb}
        </Txt>
      ) : null}
      {error != null && <Notice kind="error">{message(error)}</Notice>}
      {loading && error == null && <Txt tone="sub">Checking…</Txt>}
      {data && (active ? <Txt>Connected.</Txt> : <Txt>Not connected.</Txt>)}
      {data && !active && (
        <Txt tone="sub" style={{ marginTop: 4 }}>
          Connect it on the web page.
        </Txt>
      )}
      {conn && props.extra ? props.extra(conn) : null}
    </Card>
  );
}

// AiAdviceCard is the person's AI switch (plans/recap-advice.md, Design 4). It
// says what goes to the model, in plain words, before it is turned on or off.
function AiAdviceCard({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const on = aiAdviceOn(me.settings);
  const sub = useSubmit(async () => {
    setMe(await api.updateUser(me, { settings: withAiAdvice(me.settings, !on) }));
  });
  return (
    <Card>
      <H>AI advice</H>
      <Txt style={{ marginBottom: 8 }}>
        {on
          ? "On. Each morning Claude gets a short summary and suggests what to do today for a better night."
          : "Off. Nothing is sent to Claude. Your plan is made by our own rules."}
      </Txt>
      <Txt tone="sub" size={13} style={{ marginBottom: 8 }}>
        What is sent: last night and yesterday as numbers next to your usual (sleep, heart rate, workouts), how rested you felt this morning, your caffeine and alcohol logs, and the start and end of today's busy times. Never your name, email, notes, or event titles.
      </Txt>
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title={on ? "Turn off" : "Turn on"} onPress={sub.onSubmit} busy={sub.busy} secondary={on} />
    </Card>
  );
}

const LOOK_CHOICES: [Look, string][] = [
  ["time", "Follows the time"],
  ["light", "Always light"],
  ["dark", "Always dark"],
];

// LookCard is how the app is coloured (plans/option-e-screen.md, Design 4),
// saved in users.settings.look through the API, never on the phone.
function LookCard({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const look = lookFrom(me.settings);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const choose = async (pick: Look) => {
    if (busy || pick === look) return;
    setBusy(true);
    setError(null);
    try {
      setMe(await api.updateUser(me, { settings: withLook(me.settings, pick) }));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card>
      <H>Look</H>
      <Txt style={{ marginBottom: 8 }}>
        {look === "time"
          ? "The colours follow your day: sunrise at your wake time, bright at noon, sunset before bed, dark at night."
          : look === "light"
            ? "Always light, whatever the time."
            : "Always dark, whatever the time."}
      </Txt>
      {error != null && <Notice kind="error">{message(error)}</Notice>}
      <View accessibilityLabel="Look">
        {LOOK_CHOICES.map(([value, label]) => (
          <Button key={value} title={label} secondary={value !== look} selected={value === look} disabled={busy} onPress={() => choose(value)} />
        ))}
      </View>
    </Card>
  );
}

// DeleteCard deletes the account (Design 5). A failed delete throws before the
// phone erases anything, so the person stays signed in and sees why.
function DeleteCard({ api, me, store, onDone }: { api: Api; me: User; store: TokenStore; onDone: (after: After) => void }) {
  const [typed, setTyped] = useState("");
  const sub = useSubmit(async () => onDone(afterDelete(await deleteAccount(api, me, store))));
  return (
    <Card>
      <H>Delete my account</H>
      <Txt style={{ marginBottom: 8 }}>
        This deletes your account and every row linked to it at once, Oura's raw answers and your sign-in mail records included. It cannot be undone.
      </Txt>
      <Field label="Type DELETE to confirm" autoComplete="off" value={typed} onChange={setTyped} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title="Delete my account" onPress={sub.onSubmit} busy={sub.busy} disabled={!confirmDelete(typed)} />
    </Card>
  );
}
