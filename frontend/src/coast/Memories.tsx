import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Call, Events } from "@wailsio/runtime";
import { App as Native } from "../../bindings/github.com/yumestk/shionari";
import type { Profile, ProfileDay, ProfileDayWork, WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { LatestRequest } from "../latest";
import { civilLabel } from "../personal";
import { profileCalendar, profileDuration } from "../profileCalendar";
import { problem } from "../WorkForm";
import { Artwork } from "./Artwork";
import "./memories.css";

function useFootprints(year: number, revision: number, personal: boolean) {
  const [snapshot, setSnapshot] = useState<Profile>();
  const [failure, setFailure] = useState<{ year: number; message: string }>();
  const [attempt, setAttempt] = useState(0);
  const requested = year === snapshot?.currentYear ? 0 : year;

  useEffect(() => {
    const latest = new LatestRequest();
    let lastDate = "";
    const refresh = (ifDateChanged = false) => {
      const zone = new Intl.DateTimeFormat().resolvedOptions().timeZone ?? "";
      const key = `${zone}/${new Date().toDateString()}`;
      if (ifDateChanged && lastDate === key) return;
      lastDate = key;
      const request = personal ? Call.ByName("main.App.PersonalProfile", requested, zone) : Native.GetProfile(requested, zone);
      const current = latest.track(request);
      void request.then((profile) => {
        if (!current()) return;
        setSnapshot(profile);
        setFailure(undefined);
      }).catch((error) => {
        if (current()) setFailure({ year: requested, message: problem(error, "无法读取足迹，请重试。").message });
      });
    };
    const offProfile = Events.On("profile:changed", () => refresh());
    const offLaunch = Events.On("launch:changed", () => refresh());
    const onFocus = () => { if (!document.hidden) refresh(); };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onFocus);
    const timer = window.setInterval(() => { if (!document.hidden) refresh(true); }, 30_000);
    refresh();
    return () => {
      offProfile();
      offLaunch();
      latest.cancel();
      window.clearInterval(timer);
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onFocus);
    };
  }, [requested, attempt, revision, personal]);

  return {
    profile: snapshot?.year === (year || snapshot?.currentYear) ? snapshot : undefined,
    error: failure?.year === requested ? failure.message : "",
    retry: () => { setFailure(undefined); setAttempt(attempt + 1); },
  };
}

function duration(ms: number) {
  if (ms > 0 && ms < 60_000) return profileDuration(ms);
  const minutes = Math.floor(ms / 60_000);
  return minutes < 60 ? `${minutes} 分钟` : `${Math.floor(minutes / 60)} 时 ${String(minutes % 60).padStart(2, "0")} 分`;
}

function source(row: ProfileDayWork) {
  if (!row.manualMs) return "自动计时";
  if (row.manualMs === row.creditedMs) return "手动补录";
  return `自动 ${duration(row.creditedMs - row.manualMs)}　补录 ${duration(row.manualMs)}`;
}

function latestFootprint(profile: Profile) {
  const latest = profile.days?.at(-1)?.date;
  if (latest) return latest;
  const year = profile.years?.find((item) => item !== profile.currentYear);
  return year ? String(year).padStart(4, "0") : undefined;
}

function monthView(profile: Profile, month: string) {
  const { dates, offset } = profileCalendar(profile.year);
  const start = dates.findIndex(({ key }) => key.startsWith(month));
  const days = (profile.days ?? []).filter((day) => day.date.startsWith(month)).reverse();
  return {
    dates: dates.filter(({ key }) => key.startsWith(month)),
    offset: (offset + start) % 7,
    days,
    activity: new Map(days.map((day) => [day.date, day])),
    total: days.reduce((sum, day) => sum + day.creditedMs, 0),
  };
}

function Calendar({ view, cursor, today, select }: {
  view: ReturnType<typeof monthView>; cursor: string; today: string; select: (value: string) => void;
}) {
  const buttons = useRef<(HTMLButtonElement | null)[]>([]);
  const month = cursor.slice(0, 7);
  function move(delta: number) {
    const date = new Date(month + "-01T00:00:00Z");
    date.setUTCMonth(date.getUTCMonth() + delta);
    select(date.toISOString().slice(0, 7));
  }

  return <div className="mem-calendar">
    <div className="mem-picker">
      <button type="button" aria-label="上个月" disabled={month === "0001-01"} onClick={() => move(-1)}>←</button>
      <input type="month" aria-label="游玩月份" min="0001-01" max={today.slice(0, 7)} value={month}
        onChange={({ currentTarget }) => {
          if (currentTarget.value && currentTarget.validity.valid) select(currentTarget.value);
        }} />
      <button type="button" aria-label="下个月" disabled={month >= today.slice(0, 7)} onClick={() => move(1)}>→</button>
    </div>
    <div className="mem-days" role="group" aria-label={civilLabel(month)}>
      {Array.from("一二三四五六日", (name) => <span key={name} aria-hidden="true">{name}</span>)}
      {Array.from({ length: view.offset }, (_, index) => <i key={index} />)}
      {view.dates.map(({ key }, index) => {
        const ms = view.activity.get(key)?.creditedMs ?? 0;
        const weekday = (index + view.offset) % 7;
        const label = `${civilLabel(key)}，${ms ? profileDuration(ms) : key > today ? "未来日期" : "无游玩记录"}`;
        return <button key={key} type="button" ref={(node) => { buttons.current[index] = node; }}
          title={label} aria-label={label} aria-pressed={key === cursor} aria-current={key === today ? "date" : undefined}
          tabIndex={key === cursor || (cursor === month && index === 0) ? 0 : -1}
          disabled={key > today && !ms}
          style={{ "--credit": ms ? Math.min(.92, .25 + ms / 16_200_000) : 0 } as CSSProperties}
          onClick={() => select(key)}
          onKeyDown={(event) => {
            let target: number;
            switch (event.key) {
              case "ArrowLeft": target = index - 1; break;
              case "ArrowRight": target = index + 1; break;
              case "ArrowUp": target = index - 7; break;
              case "ArrowDown": target = index + 7; break;
              case "Home": target = event.ctrlKey ? 0 : Math.max(0, index - weekday); break;
              case "End": {
                const last = view.dates.length - 1;
                target = event.ctrlKey ? last : Math.min(last, index + 6 - weekday);
                while (target > index && buttons.current[target]?.disabled) target--;
                break;
              }
              default: return;
            }
            event.preventDefault();
            event.stopPropagation();
            const button = buttons.current[target];
            if (!button || button.disabled) return;
            button.focus();
            select(view.dates[target].key);
          }}>{index + 1}</button>;
      })}
    </div>
    <button className="mem-all" type="button" aria-pressed={cursor === month} onClick={() => select(month)}>
      全月　{duration(view.total)}　→
    </button>
  </div>;
}

export function Stamp() {
  return <span className="mem-stamp" aria-hidden="true">
    <svg viewBox="0 0 46 36" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round">
      <path d="M2 25Q11 27 19 13Q26 1 35 10Q29 7 26 16Q20 31 8 30M20 30Q25 30 31 21Q36 14 44 19Q39 18 35 25Q31 32 25 33" />
      <circle cx="9" cy="12" r="3" fill="currentColor" stroke="none" />
    </svg>潮 鳴
  </span>;
}

function Postcards({ cursor, days, latest, works, open, select }: {
  cursor: string; days: ProfileDay[]; latest?: string; works: Map<string, WorkSummary>;
  open: (work: WorkSummary) => void; select: (value: string) => void;
}) {
  const [limit, setLimit] = useState(20);
  const monthly = cursor.length === 7;
  const entries = days.filter((day) => monthly || day.date === cursor)
    .flatMap((day) => (day.works ?? []).slice(0, limit + 1).map((row) => ({ date: day.date, row })));

  return <div className="mem-posts">
    <h3 aria-live="polite">{monthly ? "这个月" : cursor.replaceAll("-", " / ")}</h3>
    {entries.slice(0, limit).map(({ date, row }) => {
      const work = works.get(row.workId);
      return <button key={date + row.workId} type="button" className={monthly ? "mem-entry" : "mem-postcard"}
        title={`${row.title} · ${profileDuration(row.creditedMs)}`} disabled={!work} onClick={() => work && open(work)}>
        <span className="mem-print" data-origin={row.workId}>{work && <Artwork work={work} wide={!monthly} lazy />}</span>
        <span className="mem-caption">
          <small><time dateTime={date}>{date.replaceAll("-", " . ")}</time>　　{duration(row.creditedMs)}</small>
          <strong>{row.title}</strong>
          <span>{source(row)}</span>
        </span>
        {!monthly && <Stamp />}
      </button>;
    })}
    {entries.length > limit && <button className="mem-quiet" type="button" onClick={() => setLimit(limit + 20)}>更多记录</button>}
    {!entries.length && <div className="mem-empty">
      <p>这段时间没有记录。</p>
      {!monthly && <button type="button" className="mem-quiet" onClick={() => select(cursor.slice(0, 7))}>查看整月</button>}
      {latest && latest !== cursor && <button type="button" className="mem-all" onClick={() => select(latest)}>
        {latest.length === 4 ? "前往" : "最近足迹"}　{civilLabel(latest)}　→
      </button>}
    </div>}
  </div>;
}

export function Memories({ works, open, revision, personal }: {
  personal: boolean;
  works: WorkSummary[]; open: (work: WorkSummary) => void; revision: number;
}) {
  const [selection, setSelection] = useState<string>();
  const { profile, error, retry } = useFootprints(selection ? Number(selection.slice(0, 4)) : 0, revision, personal);
  const cursor = selection?.length === 4 ? profile?.days?.at(-1)?.date ?? selection + "-12"
    : selection ?? profile?.today ?? "";
  const month = cursor.slice(0, 7);
  const view = useMemo(() => profile && monthView(profile, month), [profile, month]);
  const catalog = useMemo(() => new Map(works.map((work) => [work.id, work])), [works]);

  return <section className="memories" aria-label="足迹">
    <div className="masthead">
      <strong>足迹</strong><em>Memories</em>
      {profile && !error && <span>{profile.year} 年 · {profile.activeDays} 天相伴</span>}
    </div>
    <div className="mem-journal">
      {error ? <div className="mem-empty">
        <p role="alert">{error}</p>
        <button className="mem-quiet" type="button" onClick={retry}>重试</button>
        {selection && <button className="mem-quiet" type="button" onClick={() => setSelection(undefined)}>回到今天</button>}
      </div> : profile && view ? <>
        <div className="mem-stats">
          <div>
            <small>我的游玩足迹</small>
            <h2 title={profileDuration(profile.totalMs)}>{duration(profile.totalMs)}</h2>
            <p>{profile.workCount} 部藏书　 /　 {profile.completedCount} 部通关</p>
          </div>
          <button type="button" className="mem-quiet" onClick={() => setSelection(undefined)}>回到今天</button>
        </div>
        {profile.historicalMs > 0 && <p className="mem-history">累计含 {duration(profile.historicalMs)} 无日期历史时长，未计入日历。</p>}
        <div className="mem-spread">
          <Calendar view={view} cursor={cursor} today={profile.today} select={setSelection} />
          <Postcards key={cursor} cursor={cursor} days={view.days} latest={latestFootprint(profile)}
            works={catalog} open={open} select={setSelection} />
        </div>
      </> : <p role="status">正在读取足迹…</p>}
    </div>
  </section>;
}
