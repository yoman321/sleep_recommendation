// The main screen: what to do now and why (plans/day-plan.md, phase 3), then
// tonight's plan and today's activity, then last night (plans/web-app.md,
// Design 1). Model and plan text shows as plain text only.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Bar, BarChart, Cell, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { oneRefresh } from "../lib/api.ts";
import type { Api, NightDetail, User, Workout } from "../lib/api.ts";
import { activitySummary, hrPoints, stepsWeek } from "../lib/activity.ts";
import type { Document, SeriesPoint } from "../lib/activity.ts";
import { DASH, duration, kcal, num } from "../lib/format.ts";
import { adviceAt, dayStrip, nowCard, whyLines } from "../lib/now.ts";
import { readDeps } from "../lib/reads.ts";
import type { StripItem } from "../lib/now.ts";
import { timeline, warningLines } from "../lib/plan.ts";
import type { Plan, Recommendation, TimelineItem } from "../lib/plan.ts";
import { adviceShown } from "../lib/settings.ts";
import { clock, until, zonedToday } from "../lib/time.ts";
import { Notice, message } from "./common.tsx";
import { Alarm, Bed, Bolt, Bowl, Coffee, Flame, Glass, Heart, Leaf, Moon, Screen, Steps, Sun } from "./Icons.tsx";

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
  const steps = useLoad(() => api.stepsWeek(me, new Date()), readDeps("steps", me.id, day, fresh));
  const workouts = useLoad(() => api.workouts(me, new Date()), readDeps("workouts", me.id, day, fresh));
  const hr = useLoad(() => api.heartRate(me, new Date()), readDeps("hr", me.id, day, fresh));
  const last = useLoad(() => api.lastNight(me, new Date()), readDeps("last", me.id, day, fresh));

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
        <TodayCard steps={steps} workouts={workouts} hr={hr} today={day} tz={me.timezone} />
      </div>
      <LastNightCard state={last} />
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

function TodayCard({ steps, workouts, hr, today, tz }: { steps: L<Document[]>; workouts: L<Workout[]>; hr: L<SeriesPoint[]>; today: string; tz: string }) {
  const docs = steps.data ?? [];
  const sum = activitySummary(docs.find((d) => d.day === today));
  const week = stepsWeek(docs, today).map((w) => ({ ...w, label: new Date(w.day + "T12:00:00Z").toLocaleDateString("en-US", { weekday: "short", timeZone: "UTC" }) }));
  const points = hrPoints(hr.data ?? []).map((p) => ({ ...p, t: clock(p.ts, tz) }));
  const anyError = steps.error ?? workouts.error ?? hr.error;
  // The API lists newest first; a day reads in time order.
  const dayWorkouts = [...(workouts.data ?? [])].sort((a, b) => Date.parse(a.start_at) - Date.parse(b.start_at));
  return (
    <section className="card today" aria-labelledby="today-title">
      <p className="eyebrow">
        <Bolt size={16} /> Today
      </p>
      <h2 id="today-title">Your day so far</h2>
      {anyError != null && <Notice kind="error">{message(anyError)}</Notice>}
      <div className="stats">
        <Stat icon={<Steps />} label="steps" value={num(sum.steps)} tone="teal" />
        <Stat icon={<Flame />} label="active" value={kcal(sum.active_calories)} tone="coral" />
        <Stat icon={<Flame />} label="total" value={kcal(sum.total_calories)} tone="sand" />
        <Stat icon={<Bolt />} label="activity score" value={num(sum.score)} tone="indigo" />
      </div>

      <div className="chart-block">
        <h3>Steps, last 7 days</h3>
        {week.every((w) => w.steps === null) ? (
          <p className="muted">No activity yet. Steps show here once your ring syncs.</p>
        ) : (
          <div className="chart" role="img" aria-label={"Steps per day: " + week.map((w) => `${w.label} ${w.steps ?? "no data"}`).join(", ")}>
            <ResponsiveContainer width="100%" height={150}>
              <BarChart data={week} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
                <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fill: "var(--ink-soft)", fontSize: 12 }} />
                <YAxis hide />
                <Tooltip cursor={{ fill: "rgba(34,184,165,0.08)" }} formatter={(v) => [num(v as number), "steps"]} />
                <Bar dataKey="steps" radius={[6, 6, 0, 0]} isAnimationActive={false}>
                  {week.map((w) => (
                    <Cell key={w.day} fill={w.day === today ? "var(--coral)" : "var(--teal)"} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>

      <div className="chart-block">
        <h3>
          <Heart size={16} /> Heart rate today
        </h3>
        {points.length === 0 ? (
          <p className="muted">No heart-rate samples for today yet.</p>
        ) : (
          <div className="chart" role="img" aria-label={`Heart rate today, ${points.length} five-minute averages, from ${Math.min(...points.map((p) => p.bpm))} to ${Math.max(...points.map((p) => p.bpm))} bpm`}>
            <ResponsiveContainer width="100%" height={150}>
              <LineChart data={points} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                <XAxis dataKey="t" tickLine={false} axisLine={false} minTickGap={40} tick={{ fill: "var(--ink-soft)", fontSize: 12 }} />
                <YAxis width={32} tickLine={false} axisLine={false} domain={["dataMin - 5", "dataMax + 5"]} tick={{ fill: "var(--ink-soft)", fontSize: 12 }} />
                <Tooltip formatter={(v) => [`${v} bpm`, "heart rate"]} />
                <Line type="monotone" dataKey="bpm" stroke="var(--coral)" strokeWidth={2} dot={false} isAnimationActive={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>

      <div className="workouts">
        <h3>Workouts</h3>
        {dayWorkouts.length === 0 ? (
          <p className="muted">No workouts today.</p>
        ) : (
          <ul>
            {dayWorkouts.map((w) => (
              <li key={w.id}>
                <span className="wo-sport">{w.sport.replaceAll("_", " ")}</span>
                <span className="wo-time">
                  {clock(w.start_at, tz)}–{clock(w.end_at, tz)}
                </span>
                <span className="wo-meta">
                  {duration((Date.parse(w.end_at) - Date.parse(w.start_at)) / 1000)}
                  {w.energy_kcal != null ? ` · ${kcal(w.energy_kcal)}` : ""}
                  {w.intensity ? ` · ${w.intensity}` : ""}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function LastNightCard({ state }: { state: L<NightDetail | null> }) {
  const n = state.data;
  const s = n?.main_sleep ?? null;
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
    </section>
  );
}
