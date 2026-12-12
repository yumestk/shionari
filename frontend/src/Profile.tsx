import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { Profile as ProfileSnapshot } from "../bindings/github.com/yumestk/shionari/internal/library";
import { LatestRequest } from "./latest";
import { heatLevel, moveCalendarDay, profileCalendar, profileDuration } from "./profileCalendar";
import { civilLabel } from "./personal";
import { recentPlayDate } from "./playFormat";
import { Cover } from "./visual";
import { problem } from "./WorkForm";

const weekdays = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"];
const calendarKeys = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"]);
const levelLabels = ["无游玩", "不足 30 分钟", "30 分钟至不足 1 小时", "1 小时至不足 3 小时", "3 小时及以上"];

function calendarDate(date: string) {
  const [year, month, day] = date.split("-").map(Number);
  return `${year} 年 ${month} 月 ${day} 日`;
}

function Heatmap({ profile }: { profile: ProfileSnapshot }) {
  const { dates, offset, weeks } = useMemo(() => profileCalendar(profile.year), [profile.year]);
  const activity = useMemo(() => new Map((profile.days ?? []).map((day) => [day.date, day])), [profile.days]);
  const [focusDay, setFocusDay] = useState(() => Math.max(0, dates.findIndex((day) => day.key === profile.today)));
  const [inspectedDay, setInspectedDay] = useState<number>();
  const cells = useRef<(HTMLDivElement | null)[]>([]);
  const selected = inspectedDay === undefined ? undefined : dates[inspectedDay];
  const breakdown = selected && activity.get(selected.key);

  return <>
    <div className="profile-calendar-scroll">
      <div role="grid" aria-label={`${profile.year} 年每日游玩时长`} className="profile-calendar"
        style={{ "--calendar-weeks": weeks } as CSSProperties}>
        <div role="row" className="profile-calendar-months">
          <div role="columnheader" aria-label="星期" />
          {Array.from({ length: weeks }, (_, week) => {
            const index = week * 7 - offset;
            const month = dates.slice(Math.max(0, index), index + 7).find((date) => date.monthStart)?.monthStart;
            return <div role="columnheader" key={week} aria-label={month ? `${month} 月` : `第 ${week + 1} 周`}>
              {month ? <span>{month}月</span> : null}
            </div>;
          })}
        </div>
        {weekdays.map((weekday, row) => <div role="row" className="profile-calendar-weekday" key={weekday}>
          <div role="rowheader" aria-label={weekday}>{row % 2 === 0 ? weekday : null}</div>
          {Array.from({ length: weeks }, (_, week) => {
            const index = week * 7 + row - offset;
            const date = dates[index]?.key;
            if (!date) return <div key={week} role="gridcell" aria-hidden="true" className="profile-day profile-day-padding" />;
            const played = activity.get(date);
            const total = played?.creditedMs ?? 0;
            const future = date > profile.today && !played;
            const label = `${calendarDate(date)}，${future ? "未来日期" : total ? profileDuration(total) : "无游玩记录"}`;
            return <div key={week} role="gridcell" className="profile-day" data-level={heatLevel(total)}
              data-future={future || undefined} data-inspected={inspectedDay === index || undefined}
              aria-label={label} tabIndex={index === focusDay ? 0 : -1}
              ref={(element) => { cells.current[index] = element; }}
              onPointerEnter={() => setInspectedDay(index)}
              onClick={(event) => event.currentTarget.focus()}
              onFocus={() => { setFocusDay(index); setInspectedDay(index); }}
              onKeyDown={(event) => {
                if (!calendarKeys.has(event.key)) return;
                event.preventDefault();
                cells.current[moveCalendarDay(index, dates.length, offset, event.key, event.ctrlKey)]?.focus();
              }} />;
          })}
        </div>)}
      </div>
    </div>
    <div className="profile-legend" aria-label="热力图颜色区间">
      <span>少</span>
      {levelLabels.map((label, level) => <span key={label} className="profile-day" role="img" data-level={level} title={label} aria-label={label} />)}
      <span>多</span>
    </div>
    <div className="profile-day-detail" aria-live="polite" aria-atomic="true">
      {selected ? <>
        <div className="profile-day-heading">
          <time dateTime={selected.key}>{calendarDate(selected.key)}</time>
          <strong>{breakdown ? profileDuration(breakdown.creditedMs) : selected.key > profile.today ? "未来日期" : "无游玩记录"}</strong>
        </div>
        {breakdown && <ul>{breakdown.works?.map((work) => <li key={work.workId}>
          <span>{work.title}</span><span>{profileDuration(work.creditedMs)}
            {work.manualMs > 0 && <small className="archive-source"> · 自动 {profileDuration(work.creditedMs - work.manualMs)} · 手动 {profileDuration(work.manualMs)}</small>}
          </span>
        </li>)}</ul>}
      </> : <p>{profile.activeDays ? "选择日期查看当天的作品与有效时长。" : "这一年暂无已结算的游玩记录。"}</p>}
    </div>
  </>;
}

export function Profile({ openWork }: { openWork(id: string): void }) {
  const [year, setYear] = useState(0);
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{ selection: number; profile: ProfileSnapshot; zone: string }>();
  const [failure, setFailure] = useState<{ selection: number; message: string }>();

  useEffect(() => {
    const latest = new LatestRequest();
    let displayKey = "";
    const refresh = (ifDateChanged = false) => {
      const zone = new Intl.DateTimeFormat().resolvedOptions().timeZone ?? "";
      const key = `${zone}/${new Date().toDateString()}`;
      if (ifDateChanged && key === displayKey) return;
      displayKey = key;
      const request = Native.GetProfile(year, zone);
      const current = latest.track(request);
      void request.then((profile) => {
        if (!current()) return;
        if (year && !profile.years?.includes(year)) {
          setYear(0);
          return;
        }
        setResult({ selection: year, profile, zone });
        setFailure(undefined);
      }).catch((error) => {
        if (current()) setFailure({ selection: year, message: problem(error, "无法读取个人档案，请重试。").message });
      });
    };
    const off = Events.On("profile:changed", () => refresh());
    const offLaunch = Events.On("launch:changed", () => refresh());
    const onFocus = () => refresh();
    const onVisibility = () => { if (!document.hidden) refresh(); };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onVisibility);
    const timer = window.setInterval(() => { if (!document.hidden) refresh(true); }, 30_000);
    refresh();
    return () => {
      off();
      offLaunch();
      latest.cancel();
      window.clearInterval(timer);
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [year, attempt]);

  const summary = result?.profile;
  const profile = result?.selection === year ? summary : undefined;
  const displayedYear = year || summary?.currentYear;
  const error = failure?.selection === year ? failure.message : "";
  const waiting = error ? <div className="profile-load">
    <p role="alert">{error}</p>
    <button type="button" onClick={() => { setFailure(undefined); setAttempt(attempt + 1); }}>重试</button>
  </div> : <p role="status" className="profile-load">正在读取个人档案…</p>;

  return <section className="profile" aria-labelledby="profile-heading">
    <h1 id="profile-heading">个人档案</h1>
    {summary ? <>
      <dl className="profile-stats">
        <div><dt>作品总数</dt><dd>{summary.workCount} <small>部</small></dd></div>
        <div><dt>已通关</dt><dd>{summary.completedCount} <small>部</small></dd></div>
        <div><dt>累计游玩 <span>· 全历史</span></dt><dd>{profileDuration(summary.totalMs)}</dd></div>
        <div><dt>活跃天数 <span>· {displayedYear} 年</span></dt><dd>{profile && !error ? <>{profile.activeDays} <small>天</small></> : "—"}</dd></div>
      </dl>
      {summary.historicalMs > 0 && <p className="profile-caption archive-source">无日期历史补录仅计入累计，不参与游玩足迹。</p>}
      <div className="profile-content">
        <section className="profile-activity" aria-labelledby="profile-activity-heading">
          <div className="profile-section-heading">
            <h2 id="profile-activity-heading">游玩足迹</h2>
            <select className="compact-select" aria-label="游玩年份" value={displayedYear} onChange={(event) => {
              const next = Number(event.target.value);
              setYear(next === summary.currentYear ? 0 : next);
            }}>
              {summary.years?.map((item) => <option key={item} value={item}>{item} 年</option>)}
            </select>
          </div>
          {profile && !error ? <Heatmap key={profile.year} profile={profile} /> : waiting}
        </section>
        <section className="profile-recent" aria-labelledby="profile-recent-heading">
          <div className="profile-section-heading"><h2 id="profile-recent-heading">最近游玩记录</h2></div>
          {summary.recent?.length ? <ul>{summary.recent.map((item) => <li key={`${item.manualDate ? "manual" : "automatic"}:${item.sessionId}`}>
            <button type="button" onClick={() => openWork(item.workId)}>
              <Cover reference={item.coverRef} />
              <span className="profile-recent-copy">
                <strong>{item.title}</strong>
                {item.manualDate ? `${civilLabel(item.manualDate)} · 手动补录` : item.confirmedAtUtcMs == null ? "" : recentPlayDate(item.confirmedAtUtcMs, result?.zone || undefined)}
              </span>
              <span className="profile-recent-duration">{profileDuration(item.creditedMs)}</span>
            </button>
          </li>)}</ul> : <p>暂无已结算的游玩记录。</p>}
        </section>
      </div>
    </> : waiting}
  </section>;
}
