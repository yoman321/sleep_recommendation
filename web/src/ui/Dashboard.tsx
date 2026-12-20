// The main screen: what to do now and why (plans/day-plan.md, phase 3), then
// tonight's plan, then today and last night: only what can change sleep
// (plans/sleep-focus-page.md). Model and plan text shows as plain text only.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { oneRefresh } from "../lib/api.ts";
import type { Api, ManualLog, NightDetail, NightRow, User, Workout } from "../lib/api.ts";
import { DASH, duration, num } from "../lib/format.ts";
import { lastNightView, todayView } from "../lib/focus.ts";
import type { Section } from "../lib/focus.ts";
import { adviceAt, dayStrip, nowCard, whyLines } from "../lib/now.ts";
import { readDeps } from "../lib/reads.ts";
import type { StripItem } from "../lib/now.ts";
import { timeline, warningLines } from "../lib/plan.ts";
import type { Plan, Recommendation, TimelineItem } from "../lib/plan.ts";
import { adviceShown } from "../lib/settings.ts";
import { clock, until, zonedToday } from "../lib/time.ts";
import { Notice, message } from "./common.tsx";
import { Alarm, Bed, Bolt, Bowl, Coffee, Glass, Heart, Leaf, Moon, Screen, Sun } from "./Icons.tsx";

interface Loaded<T> {
  data: T | null;
  error: unknown;
}

function useLoad<T>(load: () => Promise<T>, deps: unknown[]): Loaded<T> & { loading: boolean } {
  const [state, setState] = useState<Loaded<T> & { loading: boolean }>({ data: null, error: null, loading: true });
  useEffect(() => {
    let live = true;
    load().then(
      (data) => live && setState({ data, error: null, loading: false }),
      (error) => live && setState({ data: null, error, loading: false }),
    );
    return () => {
      live = false;
    };
  }, deps);
  return state;
}

function useNow(everyMs: number): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), everyMs);
    return () => clearInterval(id);
  }, [everyMs]);
  return now;
}

function greeting(tz: string, now: Date): string {
  const h = Number(clock(now.toISOString(), tz).slice(0, 2));
  return h < 5 ? "Good night" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function longDay(day: string): string {
  return new Date(day + "T12:00:00Z").toLocaleDateString("en-US", { weekday: "long", month: "long", day: "numeric", timeZone: "UTC" });
}

export function Dashboard({ api, me }: { api: Api; me: User }) {
  const now = useNow(60_000);
  // Reads run once per load, and again when the day changes. Once per load
  // the page asks for a fresh Oura run; when one is kept, the reads in
  // readDeps run again. Old data stays shown until the new data comes.
  const day = zonedToday(me.timezone, now);
  const [fresh, setFresh] = useState(0);
  const [refresh] = useState(() => oneRefresh(api));
  useEffect(() => {
    refresh(me, () => setFresh((n) => n + 1));
  }, [me.id]);
  const tonight = useLoad(() => api.tonight(me, new Date()), readDeps("tonight", me.id, day, fresh));
  const workouts = useLoad(() => api.workouts(me, new Date()), readDeps("workouts", me.id, day, fresh));
  const last = useLoad(() => api.lastNight(me, new Date()), readDeps("last", me.id, day, fresh));
  const nights = useLoad(() => api.recentNights(me, new Date()), readDeps("nights", me.id, day, fresh));
  const logs = useLoad(() => api.restedLogs(me, new Date()), readDeps("logs", me.id, day, fresh));
  // The need is the one the Tonight card shows, so the two cards agree.
  const shown = tonight.data?.plan ?? tonight.data?.latest ?? null;
  const needHours = shown?.plan.sleep_need_hours ?? null;

  return (
    <div className="dash">
      <header className="dash-head">
        <div>
          <p className="eyebrow">{longDay(day)}</p>
          <h1>
            {greeting(me.timezone, now)}
            {me.display_name ? `, ${me.display_name}` : ""}
          </h1>
        </div>
      </header>
      <NowCard state={tonight} now={now} tz={me.timezone} settings={me.settings} />
      <div className="dash-main">
        <TonightCard state={tonight} now={now} tz={me.timezone} settings={me.settings} />
        <TodayCard tonight={tonight} workouts={workouts} last={last} today={day} />
      </div>
      <LastNightCard state={last} nights={nights} logs={logs} needHours={needHours} today={day} />
    </div>
  );
}

const TIME_ICONS: Record<string, ReactNode> = {
  caffeine_cutoff: <Coffee />,
  workout_cutoff: <Bolt />,
  wind_down_start: <Leaf />,
  bedtime_target: <Bed />,
  wake_time: <Alarm />,
};

const STRIP_ICONS: Record<string, ReactNode> = {
  wake_daylight: <Sun />,
  coffee_by: <Coffee />,
  lunch_by: <Bowl />,
  caffeine_cutoff: <Coffee />,
  workout_cutoff: <Bolt />,
  wind_down_start: <Leaf />,
  bedtime_target: <Bed />,
};

// One icon per advice category (plans/recap-advice.md).
const CATEGORY_ICONS: Record<string, ReactNode> = {
  caffeine: <Coffee />,
  exercise: <Bolt />,
  nap: <Moon />,
  light: <Sun />,
  meal: <Bowl />,
  alcohol: <Glass />,
  screens: <Screen />,
  wind_down: <Leaf />,
};

// A code row keeps its own icon, joined advice or not (plans/advice-fixes.md).
function iconFor(plan: Plan, key: string): ReactNode {
  if (STRIP_ICONS[key]) return STRIP_ICONS[key];
  const advice = adviceAt(plan, key);
  return advice ? CATEGORY_ICONS[advice.category] : null;
}

// NowCard is the one thing to do now, its reasons, and the day in order. It
// shows only for the plan of right now; loading and errors show in TonightCard.
// With AI advice off, stored advice is hidden at once and the day items show.
function NowCard({ state, now, tz, settings }: { state: L<{ plan: Recommendation | null; latest: Recommendation | null }>; now: Date; tz: string; settings: Record<string, unknown> }) {
  const stored = state.data?.plan?.plan;
  if (!stored) return null;
  const plan = adviceShown(stored, settings);
  const card = nowCard(plan, now);
  if (!card) return null;
  const why = whyLines(plan, card.key, tz);
  const strip = dayStrip(plan, now);
  return (
    <section className="card now" aria-labelledby="now-title">
      <p className="eyebrow">
        <span className="now-icon">{iconFor(plan, card.key)}</span> Right now
      </p>
      <h2 id="now-title" className="now-title">
        {card.text}
      </h2>
      {why.length > 0 && (
        <details className="now-why">
          <summary>Why now</summary>
          <ul>
            {why.map((line, i) => (
              <li key={i}>{line}</li>
            ))}
          </ul>
        </details>
      )}
      <ol className="strip" aria-label="Your day">
        {strip.map((s: StripItem) => (
          <li key={s.key} className={s.next ? "next" : s.passed ? "passed" : ""} aria-current={s.next ? "step" : undefined}>
            <span className="strip-icon">{iconFor(plan, s.key)}</span>
            <span className="strip-time">{s.hhmm}</span>
            <span className="strip-label">{s.label}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}

function TonightCard({ state, now, tz, settings }: { state: Loaded<{ plan: Recommendation | null; latest: Recommendation | null }> & { loading: boolean }; now: Date; tz: string; settings: Record<string, unknown> }) {
  if (state.loading) return <section className="card tonight tonight-empty" aria-busy="true"><div className="skeleton" /></section>;
  if (state.error != null) {
    return (
      <section className="card tonight tonight-empty">
        <h2>Tonight</h2>
        <Notice kind="error">{message(state.error)}</Notice>
      </section>
    );
  }
  const row = state.data?.plan ?? state.data?.latest ?? null;
  if (!row) {
    return (
      <section className="card tonight tonight-empty">
        <p className="eyebrow">
          <Moon size={16} /> Tonight
        </p>
        <h2>Your first plan is on its way</h2>
        <p>Plans are made each evening from your ring's data. Once Oura has synced a night or two, your plan shows up here.</p>
      </section>
    );
  }
  const plan = adviceShown(row.plan, settings); // older tips hide too when AI advice is off
  const items = timeline(plan, now);
  const upcoming = items.find((i) => !i.passed);
  const isTonight = state.data?.plan != null;
  const lines = warningLines(plan); // code-made, so they show with AI advice off too
  const text = row.explanation ?? plan.explanation;
  return (
    <section className="card tonight" aria-labelledby="tonight-title">
      <div className="tonight-top">
        <p className="eyebrow">
          <Moon size={16} /> {isTonight ? "Tonight" : `Latest plan, night of ${row.night}`}
        </p>
        {row.confidence && <span className={"chip chip-" + row.confidence}>{row.confidence[0].toUpperCase() + row.confidence.slice(1)} confidence</span>}
      </div>
      <h2 id="tonight-title" className="tonight-title">
        In bed by <strong>{items.find((i) => i.key === "bedtime_target")?.hhmm ?? DASH}</strong>
      </h2>
      <p className="tonight-sub">
        Wake around {items.find((i) => i.key === "wake_time")?.hhmm ?? DASH} · {plan.sleep_need_hours} h of sleep
      </p>
      {isTonight && upcoming && (
        <p className="countdown">
          {upcoming.label} in <strong>{until(upcoming.utc, now)}</strong>
        </p>
      )}
      <ol className="timeline">
        {items.map((i: TimelineItem) => (
          <li key={i.key} className={i.passed && isTonight ? "passed" : ""}>
            <span className="tl-icon">{TIME_ICONS[i.key]}</span>
            <span className="tl-label">{i.label}</span>
            <span className="tl-time">{i.hhmm}</span>
          </li>
        ))}
      </ol>
      {text && <p className="explanation">{text}</p>}
      {isTonight && lines.length > 0 && (
        <ul className="warnings">
          {lines.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      )}
      {/* Tips are on older plans only: new ones carry advice, shown above. */}
      {plan.tips?.length > 0 && (
        <div className="tips">
          <h3>Tips for you</h3>
          <ul>
            {plan.tips.map((t) => (
              <li key={t.finding_id + t.text}>{t.text}</li>
            ))}
          </ul>
        </div>
      )}
      {plan.reasons.length > 0 && (
        <details className="reasons">
          <summary>Why these times</summary>
          <ul>
            {plan.reasons.map((r, i) => (
              <li key={i}>
                <span className={"src src-" + r.source}>{r.source === "your_nights" ? "Your nights" : r.source === "research" ? "Research" : "Rule"}</span>
                {r.text}
              </li>
            ))}
          </ul>
        </details>
      )}
      {!isTonight && <p className="muted">Tonight's plan is made this evening. Times above are from the night of {row.night}.</p>}
      <p className="muted small">Times are in {tz.replaceAll("_", " ")}.</p>
    </section>
  );
}

function Stat({ icon, label, value, tone }: { icon: ReactNode; label: string; value: string; tone: string }) {
  return (
    <div className={"stat stat-" + tone}>
      <span className="stat-icon">{icon}</span>
      <span className="stat-value">{value}</span>
      <span className="stat-label">{label}</span>
    </div>
  );
}

type L<T> = Loaded<T> & { loading: boolean };

// Sections shows a card's code-made lines as plain text.
function Sections({ sections }: { sections: Section[] }) {
  return (
    <>
      {sections.map((sec, i) => (
        <div className="focus-section" key={i}>
          {sec.heading && <h3>{sec.heading}</h3>}
          <ul className="focus-lines">
            {sec.lines.map((l, j) => (
              <li key={j} className={l.warn ? "warn" : ""}>
                {l.text}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </>
  );
}

// TodayCard is what today did that can change tonight: workouts and naps, each
// against tonight's plan (plans/sleep-focus-page.md, Design 1).
function TodayCard({ tonight, workouts, last, today }: { tonight: L<{ plan: Recommendation | null; latest: Recommendation | null }>; workouts: L<Workout[]>; last: L<NightDetail | null>; today: string }) {
  const anyError = tonight.error ?? workouts.error ?? last.error;
  const loading = tonight.loading || workouts.loading || last.loading;
  // A read that failed is not "none recorded": its section is left out, and the error shows.
  const sections = todayView(tonight.data?.plan?.plan ?? null, workouts.data ?? [], last.data?.naps ?? [], today).filter(
    (sec) => !(sec.heading === "Workouts" && workouts.error != null) && !(sec.heading === "Naps" && last.error != null),
  );
  return (
    <section className="card today" aria-labelledby="today-title">
      <p className="eyebrow">
        <Bolt size={16} /> Today
      </p>
      <h2 id="today-title">Today, before bed</h2>
      {anyError != null && <Notice kind="error">{message(anyError)}</Notice>}
      {loading ? <div className="skeleton" /> : <Sections sections={sections} />}
    </section>
  );
}

function LastNightCard({ state, nights, logs, needHours, today }: { state: L<NightDetail | null>; nights: L<NightRow[]>; logs: L<ManualLog[]>; needHours: number | null; today: string }) {
  const n = state.data;
  const s = n?.main_sleep ?? null;
  const view = lastNightView(n, nights.data, logs.data, needHours, today);
  const readError = nights.error ?? logs.error;
  return (
    <section className="card last-night" aria-labelledby="last-title">
      <p className="eyebrow">
        <Bed size={16} /> Last night
      </p>
      <h2 id="last-title">How you slept</h2>
      {state.error != null && <Notice kind="error">{message(state.error)}</Notice>}
      {!state.loading && state.error == null && !s && <p className="muted">No sleep recorded for last night yet. It shows up after your ring syncs this morning.</p>}
      {s && (
        <div className="stats stats-row">
          <Stat icon={<Moon />} label="asleep" value={duration(s.total_sleep_seconds)} tone="indigo" />
          <Stat icon={<Bed />} label="deep" value={duration(s.deep_seconds)} tone="indigo" />
          <Stat icon={<Bed />} label="REM" value={duration(s.rem_seconds)} tone="indigo" />
          <Stat icon={<Leaf />} label="efficiency" value={s.efficiency == null ? DASH : s.efficiency + "%"} tone="teal" />
          <Stat icon={<Heart />} label="lowest heart rate" value={s.lowest_heart_rate == null ? DASH : s.lowest_heart_rate + " bpm"} tone="coral" />
          <Stat icon={<Moon />} label="sleep score" value={num(n?.scores.oura_sleep_score?.score)} tone="sand" />
          <Stat icon={<Bolt />} label="readiness" value={num(n?.scores.oura_readiness_score?.score)} tone="sand" />
        </div>
      )}
      {view.schedule && (
        <div className="focus-section">
          <h3>Bed and wake</h3>
          <table className="schedule">
            <thead>
              <tr>
                <th scope="col"></th>
                <th scope="col">Last night</th>
                <th scope="col">Usual</th>
                <th scope="col">Difference</th>
              </tr>
            </thead>
            <tbody>
              {view.schedule.map((r) => (
                <tr key={r.label}>
                  <th scope="row">{r.label}</th>
                  <td>{r.last}</td>
                  <td>{r.usual}</td>
                  <td>{r.diff}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {readError != null && <Notice kind="error">{message(readError)}</Notice>}
      <Sections sections={view.sections} />
    </section>
  );
}
