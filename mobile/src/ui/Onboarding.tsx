// First-run setup on the phone, one step at a time (plans/mobile-app.md,
// Design 1, as web's Onboarding). Each step saves settings.onboarding_step,
// so opening the app again comes back to the same step. The ring step shows
// connection state only: no authorize URL is opened from the phone.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ScrollView, View } from "react-native";
import type { Api, Connection, User } from "../../../web/src/lib/api.ts";
import { isConnected } from "../../../web/src/lib/demo.ts";
import { STEPS, checkSleep, next, stepFrom, withStep } from "../../../web/src/lib/onboarding.ts";
import type { Step } from "../../../web/src/lib/onboarding.ts";
import { message } from "../lib/words.ts";
import { Button, Card, Field, H, Notice, Txt, ZoneField, phoneZone, s, usePalette, useSubmit } from "./common.tsx";
import { BedIcon, CoffeeIcon, LeafIcon, MoonIcon, RingIcon, SunIcon } from "./Icons.tsx";

const STEP_NAMES: Record<Step, string> = { welcome: "Welcome", profile: "You", sleep: "Sleep", oura: "Ring", done: "Ready" };

export function Onboarding({ api, me, setMe }: { api: Api; me: User; setMe: (u: User) => void }) {
  const p = usePalette();
  const [view, setView] = useState<Step>(stepFrom(me.settings));
  const [ringOn, setRingOn] = useState(false);

  const save = async (patch: Partial<User>, step: Step) => {
    const u = await api.updateUser(me, { ...patch, settings: withStep(me.settings, step) });
    setMe(u);
    setView(step);
  };

  const at = STEPS.indexOf(view);
  return (
    <ScrollView contentContainerStyle={s.page} keyboardShouldPersistTaps="handled">
      <View style={[s.row, { marginBottom: 10 }]}>
        <MoonIcon size={20} color={p.footInk} />
        <Txt tone="foot" bold size={17}>
          Sleep planner
        </Txt>
      </View>
      <View style={[s.row, { flexWrap: "wrap", marginBottom: 12 }]} accessibilityLabel="Setup steps">
        {STEPS.map((st, i) => (
          <Txt key={st} tone={st === view ? "foot" : "footSub"} bold={st === view} size={13}>
            {`${i < at ? "✓" : i + 1} ${STEP_NAMES[st]}`}
          </Txt>
        ))}
      </View>
      <Card>
        {view === "welcome" && <Welcome me={me} onNext={() => save({}, next("welcome"))} />}
        {view === "profile" && <Profile me={me} onSave={(x) => save(x, next("profile"))} />}
        {view === "sleep" && <Sleep me={me} onSave={(x) => save(x, next("sleep"))} onBack={() => setView("profile")} />}
        {view === "oura" && (
          <Oura
            api={api}
            me={me}
            onSkip={(on) => {
              setRingOn(on);
              setView("done");
            }}
            onBack={() => setView("sleep")}
          />
        )}
        {view === "done" && <Done connected={ringOn} onFinish={() => save({}, "done")} />}
      </Card>
    </ScrollView>
  );
}

function Lead({ children }: { children: ReactNode }) {
  return (
    <Txt tone="sub" style={{ marginBottom: 14 }}>
      {children}
    </Txt>
  );
}

function Point({ icon, children }: { icon: ReactNode; children: string }) {
  return (
    <View style={[s.row, { marginBottom: 8 }]}>
      {icon}
      <Txt>{children}</Txt>
    </View>
  );
}

function Welcome({ me, onNext }: { me: User; onNext: () => Promise<void> }) {
  const sub = useSubmit(onNext);
  return (
    <View>
      <H size={22}>{`Hi${me.display_name ? `, ${me.display_name}` : ""}. Let's plan better nights.`}</H>
      <Lead>Three short steps, about a minute. Then each evening you get a plan built from your own days and nights.</Lead>
      <View style={{ marginBottom: 10 }}>
        <Point icon={<CoffeeIcon />}>When to have your last coffee</Point>
        <Point icon={<LeafIcon />}>When to start winding down</Point>
        <Point icon={<BedIcon />}>When to be in bed, and when you'll wake</Point>
      </View>
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title="Let's start" onPress={sub.onSubmit} busy={sub.busy} />
    </View>
  );
}

function Profile({ me, onSave }: { me: User; onSave: (x: Partial<User>) => Promise<void> }) {
  const [name, setName] = useState(me.display_name);
  // A user made by the CLI starts in UTC; the phone's zone is a better guess.
  const [zone, setZone] = useState(me.timezone === "UTC" ? phoneZone() : me.timezone);
  const sub = useSubmit(() => onSave({ display_name: name.trim(), timezone: zone }));
  return (
    <View>
      <H size={22}>About you</H>
      <Lead>Your plan's times are in your own time zone.</Lead>
      <Field label="Your name" autoComplete="name" value={name} onChange={setName} />
      <ZoneField value={zone} onChange={setZone} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title="Next" onPress={sub.onSubmit} busy={sub.busy} />
    </View>
  );
}

function Sleep({ me, onSave, onBack }: { me: User; onSave: (x: Partial<User>) => Promise<void>; onBack: () => void }) {
  const [hours, setHours] = useState(String(me.default_sleep_need_minutes / 60));
  const [prep, setPrep] = useState(String(me.prep_minutes));
  const [bad, setBad] = useState<{ field: string; message: string } | null>(null);
  const sub = useSubmit(async () => {
    const c = checkSleep(Number(hours), Number(prep));
    if (!c.ok) {
      setBad(c);
      return;
    }
    setBad(null);
    await onSave({ default_sleep_need_minutes: c.needMinutes, prep_minutes: c.prepMinutes });
  });
  return (
    <View>
      <H size={22}>Your sleep</H>
      <Lead>A starting point. Once your ring has a few weeks of nights, your plan learns your real need.</Lead>
      <Field label="Sleep you need (hours)" keyboard="decimal-pad" value={hours} onChange={setHours} hint="Most adults need 7 to 9 hours." error={bad?.field === "default_sleep_need_minutes"} />
      <Field label="Morning prep (minutes)" keyboard="number-pad" value={prep} onChange={setPrep} hint="Time between waking and leaving, so the wake time fits your morning." error={bad?.field === "prep_minutes"} />
      {bad && <Notice kind="error">{bad.message}</Notice>}
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title="Next" onPress={sub.onSubmit} busy={sub.busy} />
      <Button title="Back" onPress={onBack} secondary />
    </View>
  );
}

function Oura({ api, me, onSkip, onBack }: { api: Api; me: User; onSkip: (connected: boolean) => void; onBack: () => void }) {
  const [conn, setConn] = useState<Connection | null>(null);
  useEffect(() => {
    api.connections().then(
      (cs) => setConn(cs.find((c) => c.provider === "oura") ?? null),
      () => setConn(null),
    );
  }, [api]);
  const active = isConnected(conn, me);
  return (
    <View>
      <H size={22}>Connect your Oura ring</H>
      <Lead>We read your sleep, readiness and activity to plan your nights. We never ask for your Oura email.</Lead>
      {active ? (
        <Notice kind="ok">
          <RingIcon size={16} /> Oura is connected.
        </Notice>
      ) : (
        <Txt style={{ marginBottom: 10 }}>Connect it on the web page.</Txt>
      )}
      <Button title={active ? "Next" : "Skip for now"} onPress={() => onSkip(active)} />
      <Button title="Back" onPress={onBack} secondary />
    </View>
  );
}

function Done({ connected, onFinish }: { connected: boolean; onFinish: () => Promise<void> }) {
  const sub = useSubmit(onFinish);
  return (
    <View>
      <View style={{ alignItems: "center", marginBottom: 8 }}>
        <SunIcon size={40} />
      </View>
      <H size={22}>You're all set</H>
      <Lead>{`${connected ? "Your ring is connected. " : ""}Your first plan arrives this evening. Your dashboard fills in as your ring syncs.`}</Lead>
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title="Go to my dashboard" onPress={sub.onSubmit} busy={sub.busy} />
    </View>
  );
}
