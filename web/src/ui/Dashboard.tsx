// The main screen, option E (plans/option-e-screen.md): a "Right now" card
// under a sky where the sun crosses from the person's wake to bed and the moon
// from bed to wake, with the Coach line; sleep debt over 14 nights and last
// night; how the times were picked; and the rest of today on a timeline. Only
// what can change sleep (plans/sleep-focus-page.md). The logic is in src/lib;
// this file only places it. Model and plan text shows as plain text only.
// At 1024 px wide or less the sections become tabs in a bar at the bottom
// (plans/phone-section-tabs.md, src/lib/tabs.ts).
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { oneRefresh } from "../lib/api.ts";
import type { Api, ManualLog, NightDetail, NightRow, User, Workout } from "../lib/api.ts";
import { bedChange, bedChip, coachLine } from "../lib/coach.ts";
import { dayline } from "../lib/dayline.ts";
import { DASH, duration, num } from "../lib/format.ts";
import { debtCard, lastNightView, todayView } from "../lib/focus.ts";
import type { Section } from "../lib/focus.ts";
import { adviceAt, dayStrip, nowCard, nowDetail, whyLines } from "../lib/now.ts";
import type { StripItem } from "../lib/now.ts";
import { heroWarnings } from "../lib/plan.ts";
import type { Plan, Recommendation } from "../lib/plan.ts";
import { readDeps } from "../lib/reads.ts";
import { adviceShown } from "../lib/settings.ts";
import { arcLabels, hourIn, skyBody, skyTimes } from "../lib/sky.ts";
import { FIRST_TAB, TABS, TAB_QUERY, nextTab } from "../lib/tabs.ts";
import type { Tab, TabId } from "../lib/tabs.ts";
import { clock, until, zonedToday } from "../lib/time.ts";
import { Notice, message, useLoad } from "./common.tsx";
import type { Loaded } from "./common.tsx";
import { Alarm, Bed, Bolt, Bowl, Calendar, Coffee, Glass, Heart, Info, Leaf, Moon, Screen, Sun } from "./Icons.tsx";

export type Tonight = { plan: Recommendation | null; latest: Recommendation | null; previous: Recommendation | null };

function greeting(tz: string, now: Date): string {
  const h = Number(clock(now.toISOString(), tz).slice(0, 2));
  return h < 5 ? "Good night" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function longDay(day: string): string {
  return new Date(day + "T12:00:00Z").toLocaleDateString("en-US", { weekday: "long", month: "long", day: "numeric", timeZone: "UTC" });
}

// useTabbed is true while the screen is TAB_QUERY wide or less, kept current
// as a phone turns or a window is resized.
function useTabbed(): boolean {
  const [on, setOn] = useState(() => window.matchMedia(TAB_QUERY).matches);
  useEffect(() => {
    const mq = window.matchMedia(TAB_QUERY);
    const change = () => setOn(mq.matches);
    mq.addEventListener("change", change);
    change();
    return () => mq.removeEventListener("change", change);
  }, []);
  return on;
}

const TAB_ICONS: Record<Tab["icon"], ReactNode> = { alarm: <Alarm />, moon: <Moon />, calendar: <Calendar />, bolt: <Bolt />, info: <Info /> };

// TabPanel is one tab's section. Hidden panels stay mounted, so an open
// "See the night" and each panel's scroll survive a switch.
function TabPanel({ id, tab, children }: { id: TabId; tab: TabId; children: ReactNode }) {
  return (
    <div role="tabpanel" id={"panel-" + id} aria-labelledby={"tab-" + id} tabIndex={0} className="tab-panel" hidden={tab !== id}>
      {children}
    </div>
  );
}

// The tonight read runs in App.tsx, so one read feeds the colours and this page.
export function Dashboard({ api, me, tonight, now }: { api: Api; me: User; tonight: Loaded<Tonight>; now: Date }) {
  // Reads run once per load, and again when the day changes. Once per load
  // the page asks for a fresh Oura run; when one is kept, the reads in
  // readDeps run again. Old data stays shown until the new data comes.
  const day = zonedToday(me.timezone, now);
  const [fresh, setFresh] = useState(0);
  const [refresh] = useState(() => oneRefresh(api));
  useEffect(() => {
    refresh(me, () => setFresh((n) => n + 1));
  }, [me.id]);
  const workouts = useLoad(() => api.workouts(me, new Date()), readDeps("workouts", me.id, day, fresh));
  const last = useLoad(() => api.lastNight(me, new Date()), readDeps("last", me.id, day, fresh));
  const nights = useLoad(() => api.recentNights(me, new Date()), readDeps("nights", me.id, day, fresh));
  const logs = useLoad(() => api.restedLogs(me, new Date()), readDeps("logs", me.id, day, fresh));
  const tz = me.timezone;
  const shown = tonight.data?.plan ?? tonight.data?.latest ?? null;
  const isTonight = tonight.data?.plan != null;
  // The need is the shown plan's, so every card agrees.
  const needHours = shown?.plan.sleep_need_hours ?? null;
  const change = isTonight ? bedChange(tonight.data?.plan ?? null, tonight.data?.previous ?? null, tz) : null;
  const times = skyTimes(shown, tz);
  const body = skyBody(hourIn(tz, now), times.wake, times.bed);
  const plan = isTonight && tonight.data?.plan ? adviceShown(tonight.data.plan.plan, me.settings) : null;
  const left = plan ? until(body.kind === "sun" ? plan.bedtime_target_utc : plan.wake_time_utc, now) : "passed";
  const tabbed = useTabbed();
  // React state only: Now on every open, never kept in the URL or storage.
  const [tab, setTab] = useState<TabId>(FIRST_TAB);

  const heroProps = {
    tonight, plan, now, tz, body, labels: arcLabels(times, body.kind),
    coach: last.loading ? null : coachLine(last.data?.main_sleep?.total_sleep_seconds ?? null, needHours, change),
  };
  const debtProps = { last, nights, logs, needHours, today: day, tz };
  const restProps = { plan, change, now, tz };
  const zone = tz.replaceAll("_", " ");
  const head = (
      <header className="dash-head">
        <div>
          <p className="eyebrow">
            {longDay(day)} · <span className="num">{clock(now.toISOString(), tz)}</span>
          </p>
          <h1>
            {greeting(tz, now)}
            {me.display_name ? `, ${me.display_name}` : ""}
          </h1>
        </div>
        {left !== "passed" && (
          <span className="head-chip">
            {body.kind === "sun" ? "Bedtime in" : "Wake in"} <strong>{left}</strong>
          </span>
        )}
      </header>
  );

  if (tabbed) {
    return (
      <div className="dash dash-tabbed">
        {head}
        <TabPanel id="now" tab={tab}>
          <Hero {...heroProps} />
        </TabPanel>
        <TabPanel id="sleep" tab={tab}>
          <DebtCard {...debtProps} />
        </TabPanel>
        <TabPanel id="day" tab={tab}>
          <RestOfToday {...restProps} />
          <p className="dash-foot">Times are in {zone}.</p>
        </TabPanel>
        <TabPanel id="today" tab={tab}>
          <TodayCard tonight={tonight} workouts={workouts} last={last} today={day} />
        </TabPanel>
        <TabPanel id="why" tab={tab}>
          {/* The hero shows loading and errors on its own tab, so this tab says them too. */}
          {tonight.loading ? (
            <div className="skeleton" />
          ) : tonight.error != null ? (
            <Notice kind="error">{message(tonight.error)}</Notice>
          ) : !tonight.data?.plan && !tonight.data?.latest ? (
            <section className="card">
              <p className="muted">How the times were picked shows here once a plan is made.</p>
            </section>
          ) : (
            <PickedCard tonight={tonight} settings={me.settings} />
          )}
        </TabPanel>
        <div role="tablist" aria-label="Sections" className="tabbar">
          {TABS.map((t) => (
            <button key={t.id} type="button" role="tab" className="tab" id={"tab-" + t.id} aria-selected={tab === t.id} aria-controls={"panel-" + t.id}
              tabIndex={tab === t.id ? 0 : -1} onClick={() => setTab(t.id)}
              onKeyDown={(e) => {
                const n = nextTab(t.id, e.key);
                if (!n) return;
                e.preventDefault();
                setTab(n);
                document.getElementById("tab-" + n)?.focus();
              }}>
              {TAB_ICONS[t.icon]}
              <span>{t.label}</span>
            </button>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="dash">
      {head}
      <div className="dash-grid">
        <div className="dash-left">
          <Hero {...heroProps} />
          <DebtCard {...debtProps} />
          <PickedCard tonight={tonight} settings={me.settings} />
          <TodayCard tonight={tonight} workouts={workouts} last={last} today={day} />
        </div>
        <RestOfToday {...restProps} />
      </div>
      <p className="dash-foot">Times are in {zone}.</p>
    </div>
  );
}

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

// Hero is the "Right now" card: the sky, what to do now and why, the Coach.
function Hero({ tonight, plan, now, tz, body, labels, coach }: {
  tonight: Loaded<Tonight>; plan: Plan | null; now: Date; tz: string;
  body: ReturnType<typeof skyBody>; labels: [string, string] | null; coach: string | null;
}) {
  const card = plan ? nowCard(plan, now) : null;
  const why = plan && card ? whyLines(plan, card.key, tz) : [];
  const warnings = tonight.data ? heroWarnings(tonight.data) : [];
  const low = body.kind === "sun" && body.low;
  return (
    <section className="hero" aria-labelledby="now-title">
      <div className="sky" aria-hidden="true">
        <div className="stars" />
        <svg className="sky-arc" viewBox="0 0 100 132" preserveAspectRatio="none">
          <path d="M0 132 Q50 -88 100 132" fill="none" stroke="var(--t-arc)" strokeWidth="1.5" strokeDasharray="4 6" vectorEffect="non-scaling-stroke" />
        </svg>
        <div className="sky-track">
          {/* The low sun's orange is decoration with no text, like .sky-sun's own literal (docs/project.md, Style). */}
          <div className={body.kind === "sun" ? "sky-sun" : "sky-moon"}
            style={{ left: body.left.toFixed(2) + "%", top: body.top.toFixed(1) + "px", ...(low ? { background: "#FB923C", boxShadow: "0 0 44px 14px rgba(251,146,60,0.45)" } : {}) }} />
        </div>
      </div>
      <div className="arc-labels">{labels ? <><span>{labels[0]}</span><span>{labels[1]}</span></> : null}</div>
      <p className="hero-label">
        Right now · <span className="num">{clock(now.toISOString(), tz)}</span>
      </p>
      {tonight.loading && <div className="skeleton" />}
      {tonight.error != null && <Notice kind="error">{message(tonight.error)}</Notice>}
      {!tonight.loading && tonight.error == null && !card && (
        <>
          <h2 id="now-title" className="hero-title">
            {tonight.data?.latest ? "Tonight's plan is on its way" : "Your first plan is on its way"}
          </h2>
          <p className="hero-detail">Plans are made each evening from your ring's data. Once Oura has synced a night or two, your plan shows up here.</p>
        </>
      )}
      {plan && card && (
        <>
          <h2 id="now-title" className="hero-title">
            {card.text}
          </h2>
          <p className="hero-detail">{nowDetail(plan, card.key, now, tz)}</p>
          {why.length > 1 && (
            <details className="hero-why">
              <summary>Why now</summary>
              <ul>
                {why.map((line, i) => (
                  <li key={i}>{line}</li>
                ))}
              </ul>
            </details>
          )}
        </>
      )}
      {coach && (
        <div className="coach">
          <p className="coach-label">Coach</p>
          <p className="coach-text">{coach}</p>
        </div>
      )}
      {warnings.length > 0 && (
        <ul className="hero-warnings">
          {warnings.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      )}
    </section>
  );
}

// DebtCard is sleep debt over 14 nights and last night, with the rest of last
// night one click away (A6).
function DebtCard({ last, nights, logs, needHours, today, tz }: {
  last: Loaded<NightDetail | null>; nights: Loaded<NightRow[]>; logs: Loaded<ManualLog[]>; needHours: number | null; today: string; tz: string;
}) {
  const debt = nights.data ? debtCard(nights.data, today, needHours) : null;
  const s = last.data?.main_sleep ?? null;
  const span = s ? `${clock(s.start_at, tz)} to ${clock(s.end_at, tz)}` : DASH;
  return (
    <section className="card debt" aria-labelledby="debt-title">
      <div className="debt-row">
        <div className="debt-cell">
          <p className="eyebrow" id="debt-title">Sleep debt, last 14 nights</p>
          {nights.loading ? <div className="skeleton skeleton-line" /> : (
            <>
              <p className="debt-value">{debt?.debt ?? DASH}</p>
              <p className="muted">
                <span className={debt?.change.startsWith("+") ? "debt-up" : ""}>{debt?.change ?? DASH}</span> since yesterday {debt?.note ?? ""}
              </p>
            </>
          )}
        </div>
        <div className="debt-cell">
          <p className="eyebrow">Last night</p>
          <p className="debt-last">{last.loading ? DASH : duration(s?.total_sleep_seconds)}</p>
          <p className="muted">
            {span} · need {needHours === null ? DASH : duration(needHours * 3600)}
          </p>
        </div>
      </div>
      {nights.error != null && <Notice kind="error">{message(nights.error)}</Notice>}
      {debt?.extra && <p className="muted">{debt.extra}</p>}
      <details className="see-night">
        <summary>See the night</summary>
        <NightDetails state={last} nights={nights} logs={logs} today={today} />
      </details>
    </section>
  );
}

// PickedCard is how the times were picked: confidence, the plan's words, tips
// on older plans, and each reason with its source.
function PickedCard({ tonight, settings }: { tonight: Loaded<Tonight>; settings: Record<string, unknown> }) {
  const row = tonight.data?.plan ?? tonight.data?.latest ?? null;
  if (tonight.loading || tonight.error != null || !row) return null; // the hero shows loading, errors and "on its way"
  const plan = adviceShown(row.plan, settings); // older tips hide too when AI advice is off
  const isTonight = tonight.data?.plan != null;
  const text = row.explanation ?? plan.explanation;
  return (
    <section className="card picked" aria-labelledby="picked-title">
      <div className="picked-top">
        <p className="eyebrow" id="picked-title">{isTonight ? "How we picked these times" : `Latest plan, night of ${row.night}`}</p>
        {row.confidence && <span className="chip">{row.confidence[0].toUpperCase() + row.confidence.slice(1)} confidence</span>}
      </div>
      {text && <p className="explanation">{text}</p>}
      {plan.reasons.length > 0 && (
        <ul className="reasons">
          {plan.reasons.map((r, i) => (
            <li key={i}>
              <span className={"src src-" + r.source}>{r.source === "your_nights" ? "Your nights" : r.source === "research" ? "Research" : "Rule"}</span>
              <span>{r.text}</span>
            </li>
          ))}
        </ul>
      )}
      {/* Tips are on older plans only: new ones carry advice, shown in the hero. */}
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
      {!isTonight && <p className="muted">Tonight's plan is made this evening. These are from the night of {row.night}.</p>}
    </section>
  );
}

const PILLS: [key: "coffee" | "workout", label: string, at: "caffeine_cutoff_utc" | "workout_cutoff_utc", cls: string][] = [
  ["coffee", "Last coffee", "caffeine_cutoff_utc", "dl-pill dl-coffee"],
  ["workout", "Hard workout done", "workout_cutoff_utc", "dl-pill dl-work"],
];

// RestOfToday is tonight's plan on a noon-to-morning axis, then every step.
function RestOfToday({ plan, change, now, tz }: { plan: Plan | null; change: number | null; now: Date; tz: string }) {
  if (!plan) {
    return (
      <section className="card rest" aria-label="The rest of your day">
        <p className="eyebrow">Rest of today</p>
        <p className="muted">Tonight's plan is made this evening. Its times show here.</p>
      </section>
    );
  }
  const d = dayline(plan, now, tz);
  const strip = dayStrip(plan, now);
  const chip = bedChip(change);
  return (
    <section className="card rest" aria-label="The rest of your day">
      <p className="eyebrow">Rest of today</p>
      {d && (
        <div className="dl" style={{ height: d.height + "px" }}>
          <div className="dl-axis" />
          {d.labels.map((l) => (
            <span key={l.text} className="dl-label num" style={{ top: l.top + "px" }}>{l.text}</span>
          ))}
          {d.now >= 0 && (
            <>
              <div className="dl-now" style={{ top: d.now + "px" }}>
                <span className="dl-now-dot" />
                <span className="dl-now-line" />
              </div>
              {/* At nowTag, clear of the wind-down and bed times (src/lib/dayline.ts). */}
              <span className="dl-now-tag num" style={{ top: d.nowTag + "px" }}>Now {clock(now.toISOString(), tz)}</span>
            </>
          )}
          {PILLS.map(([key, label, at, cls]) => {
            const p = d[key];
            return p ? (
              <div key={key} className={cls} style={{ top: p.top + "px" }}>
                <span>{label}</span>
                <span className="num">{clock(plan[at], tz)}</span>
              </div>
            ) : null;
          })}
          <div className="dl-wind" style={{ top: d.wind.top + "px", height: d.wind.height + "px" }}>
            <span>Wind down</span>
            <span className="num">{clock(plan.wind_down_start_utc, tz)}</span>
          </div>
          <div className="dl-sleep" style={{ top: d.sleep.top + "px", height: d.sleep.height + "px" }}>
            <div className="dl-sleep-row">
              <span className="dl-sleep-name">In bed</span>
              <span className="dl-sleep-time num">{clock(plan.bedtime_target_utc, tz)}</span>
            </div>
            {chip && <span className="chip">{chip}</span>}
            <span className="dl-sleep-need">{duration(plan.sleep_need_hours * 3600)} of sleep</span>
            <div className="dl-sleep-row">
              <span className="dl-sleep-name">Wake</span>
              <span className="dl-sleep-time num">{clock(plan.wake_time_utc, tz)}</span>
            </div>
          </div>
        </div>
      )}
      <details className="steps-all" open={!d}>
        <summary>Every step today</summary>
        <ol className="strip" aria-label="Your day">
          {strip.map((s: StripItem) => (
            <li key={s.key} className={s.next ? "next" : s.passed ? "passed" : ""} aria-current={s.next ? "step" : undefined}>
              <span className="strip-icon">{iconFor(plan, s.key)}</span>
              <span className="strip-time num">{s.hhmm}</span>
              <span className="strip-label">{s.label}</span>
            </li>
          ))}
        </ol>
      </details>
    </section>
  );
}

function Stat({ icon, label, value }: { icon: ReactNode; label: string; value: string }) {
  return (
    <div className="stat">
      <span className="stat-icon">{icon}</span>
      <span className="stat-value">{value}</span>
      <span className="stat-label">{label}</span>
    </div>
  );
}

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
function TodayCard({ tonight, workouts, last, today }: { tonight: Loaded<Tonight>; workouts: Loaded<Workout[]>; last: Loaded<NightDetail | null>; today: string }) {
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

// NightDetails is last night in full: its numbers, bed and wake against the
// usual, and what was far from usual.
function NightDetails({ state, nights, logs, today }: { state: Loaded<NightDetail | null>; nights: Loaded<NightRow[]>; logs: Loaded<ManualLog[]>; today: string }) {
  const n = state.data;
  const s = n?.main_sleep ?? null;
  const view = lastNightView(n, nights.data, logs.data, null, today);
  const readError = nights.error ?? logs.error;
  return (
    <div className="night">
      {state.error != null && <Notice kind="error">{message(state.error)}</Notice>}
      {!state.loading && state.error == null && !s && <p className="muted">No sleep recorded for last night yet. It shows up after your ring syncs this morning.</p>}
      {s && (
        <div className="stats">
          <Stat icon={<Moon />} label="asleep" value={duration(s.total_sleep_seconds)} />
          <Stat icon={<Bed />} label="deep" value={duration(s.deep_seconds)} />
          <Stat icon={<Bed />} label="REM" value={duration(s.rem_seconds)} />
          <Stat icon={<Leaf />} label="efficiency" value={s.efficiency == null ? DASH : s.efficiency + "%"} />
          <Stat icon={<Heart />} label="lowest heart rate" value={s.lowest_heart_rate == null ? DASH : s.lowest_heart_rate + " bpm"} />
          <Stat icon={<Moon />} label="sleep score" value={num(n?.scores.oura_sleep_score?.score)} />
          <Stat icon={<Bolt />} label="readiness" value={num(n?.scores.oura_readiness_score?.score)} />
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
    </div>
  );
}
