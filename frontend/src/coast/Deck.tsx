import { useLayoutEffect, useRef, type PointerEvent } from "react";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { Artwork } from "./Artwork";
import "./deck.css";

interface Props {
  books: WorkSummary[];
  index: number;
  pick: (index: number) => void;
  open: (work: WorkSummary) => void;
  still: boolean;
}

function offset(i: number, n: number) {
  return n < 5 ? i : i - n * Math.floor(i / n + .5);
}

function nearby(books: WorkSummary[], index: number, radius: number) {
  const shown = [];
  for (let d = -radius; d <= radius; d++) {
    const i = (index + d + books.length) % books.length;
    if (offset(i - index, books.length) === d) shown.push({ work: books[i], i, d });
  }
  return shown;
}

export function MoonDeck({ books, index, pick, open, still }: Props) {
  const deck = useRef<HTMLDivElement>(null);
  const spring = useRef({ position: index, speed: 0, frame: 0 });
  const drag = useRef<{ start: number; position: number; last: number; time: number; speed: number; moved: boolean }>();
  const suppress = useRef(0);
  const count = books.length;
  const order = books.map(book => book.id).join(',');

  function layout() {
    const span = Math.min(innerWidth * .233, innerHeight * .39);
    for (const el of deck.current!.querySelectorAll<HTMLElement>("[data-index]")) {
      const d = offset(Number(el.dataset.index) - spring.current.position, count);
      const a = Math.abs(d), k = Math.min(1, a);
      const x = Math.sign(d) * span * (k + Math.max(0, a - 1) * .73);
      const size = Math.max(.42, 1 - .25 * k - .14 * Math.max(0, a - 1));
      el.style.transform = `translate(-50%,-50%) translate3d(${x}px,${k * 1.8}vh,0) rotateY(${-Math.sign(d) * k * 31}deg) scale(${size})`;
      el.style.zIndex = String(100 - Math.round(a * 19));
      el.style.setProperty("--depth", String(Math.min(.55, .165 * a)));
      el.style.opacity = String(Math.max(0, Math.min(1, (2.93 - a) * 1.26)));
      el.style.pointerEvents = a > 2.62 ? "none" : "auto";
    }
  }

  function settle(target: number) {
    const state = spring.current;
    cancelAnimationFrame(state.frame);
    let last = performance.now();
    function tick(t: number) {
      if (drag.current || !deck.current) return;
      const dt = Math.max(0, Math.min(.032, (t - last) * .001));
      last = t;
      const delta = offset(state.position - target, count);
      const decay = Math.exp(-15 * dt), velocity = state.speed + delta * 15;
      state.position = target + (delta + velocity * dt) * decay;
      state.speed = (state.speed - velocity * 15 * dt) * decay;
      if (Math.abs(state.position - target) < .0005 || still || Math.abs(delta) > 3.5) {
        state.position = target;
        state.speed = 0;
      } else state.frame = requestAnimationFrame(tick);
      layout();
    }
    tick(last);
  }

  useLayoutEffect(() => {
    settle(index);
    window.addEventListener("resize", layout);
    return () => {
      window.removeEventListener("resize", layout);
      cancelAnimationFrame(spring.current.frame);
    };
  }, [index, count, still, order]);

  function release(event: PointerEvent) {
    const active = drag.current;
    drag.current = undefined;
    if (!active?.moved) { settle(index); return; }
    suppress.current = performance.now() + 120;
    const push = event.timeStamp - active.time < 85 ? Math.min(1.6, Math.max(-1.6, active.speed * 124)) : 0;
    const next = Math.round(spring.current.position + push);
    spring.current.speed = push * 6;
    const target = count < 5 ? Math.max(0, Math.min(count - 1, next)) : (next + count) % count;
    if (target !== index) pick(target);
    else settle(index);
  }

  return <div className="moon-deck" ref={deck} role="listbox" aria-label="最近的作品"
    onPointerDown={event => {
      if (event.button || !event.isPrimary) return;
      drag.current = { start:event.clientX, position:spring.current.position, last:event.clientX,
        time:event.timeStamp, speed:0, moved:false };
    }}
    onPointerMove={event => {
      const active = drag.current;
      if (!active || !event.isPrimary) return;
      if (!event.buttons) { release(event); return; }
      const travel = event.clientX - active.start;
      if (!active.moved && Math.abs(travel) < 5) return;
      if (!active.moved) event.currentTarget.setPointerCapture(event.pointerId);
      active.moved = true;
      const span = Math.min(innerWidth * .24, innerHeight * .4);
      const p = active.position - Math.max(-2.4, Math.min(2.4, travel / span));
      const edge = Math.min(count - 1, Math.max(0, p));
      spring.current.position = count < 5 ? edge + (p - edge) * .2 : p;
      active.speed = (active.last - event.clientX) / Math.max(8, event.timeStamp - active.time) / span;
      active.last = event.clientX;
      active.time = event.timeStamp;
      layout();
    }}
    onPointerLeave={event => { if (!drag.current?.moved) release(event); }}
    onPointerUp={release} onPointerCancel={release}>
    {nearby(books, index, 5).map(({work, i}) => <button role="option" key={work.id}
      className="moon-book" aria-label={work.title} title={work.title} aria-selected={index === i}
      data-index={i} data-origin={work.id} tabIndex={index === i ? 0 : -1}
      onClick={() => { if (performance.now() >= suppress.current) index === i ? open(work) : pick(i); }}>
      <Artwork work={work} />
      <span className="mirror"><Artwork work={work} /></span>
    </button>)}
  </div>;
}

export function SurfDeck({books, index, pick, open}: Props) {
  const current = books[index];
  const previous = useRef(current);
  const prior = previous.current;
  useLayoutEffect(() => { previous.current = current; }, [current]);
  return <>
    <button className="surf-art" onClick={() => open(current)} aria-label={"翻开 " + current.title}>
      {prior.id !== current.id && <Artwork key={prior.id} work={prior} wide />}
      <Artwork key={current.id} work={current} wide />
    </button>
    <div className="wash" />
    <svg key={current.id} className="cut" viewBox="0 0 1000 1000" preserveAspectRatio="none" aria-hidden="true">
      <path fill="var(--accent)" d="M0 0H430Q200 490 655 756Q780 840 1000 780V1000H0Z"/>
      <path fill="var(--blue)" d="M0 0H469Q174 466 612 760Q820 900 1000 821V1000H0Z"/>
      <path fill="var(--navy)" d="M0 0H316Q171 581 625 855L1000 1000H0Z"/>
    </svg>
    <div className="surf-tracks" role="listbox" aria-label="最近的作品">
      {nearby(books,index,3).map(({work, i, d}) =>
        <button key={work.id} role="option" aria-label={work.title} title={work.title}
          tabIndex={d ? -1 : 0} aria-selected={!d} className="surf-track"
          style={{ opacity: 1 - Math.abs(d) * .16,
            transform:`translate(${Math.abs(d) * 1.5}vw,calc(-50% + ${d * 8.95}vh)) scale(${d ? 1 - .095 * Math.abs(d) : 1.24})` }}
          onClick={() => d ? pick(i) : open(work)}>
          <small>{String(i + 1).padStart(2,"0")}</small><span>{work.vndb?.originalTitle || work.title}</span>
        </button>)}
    </div>
  </>;
}
