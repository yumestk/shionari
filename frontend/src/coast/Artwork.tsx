import { useState, type CSSProperties } from "react";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import "./artwork.css";

type Props = { work: WorkSummary; wide?: boolean; lazy?: boolean };

function printStyle(work: WorkSummary) {
  let seed = 0;
  for (const char of work.title + work.id) seed = (Math.imul(31, seed) + char.charCodeAt(0)) >>> 0;
  const hue = [0, 12, -26, 38, -62, 82, -15, 165][seed % 8];
  return {
    "--illustration": (seed >> 5) & 1 ? "var(--amber-art)" : "var(--tide-art)",
    "--tint": hue + "deg",
    "--view": (16 + (seed >>> 6) % 76) + "%",
  } as CSSProperties;
}

export function Artwork({ work, wide, lazy }: Props) {
  const [loaded, setLoaded] = useState<string>();
  const [broken, setBroken] = useState<string>();
  const image = wide ? work.backgroundRef : work.coverRef;
  const available = image && image !== broken;
  const ready = available && loaded === image;
  const framed = wide && !available && work.coverRef;
  return <span className="coast-art" aria-hidden="true" data-wide={wide} style={!ready ? printStyle(work) : undefined}>
    {available && <img onLoad={() => setLoaded(image)} style={{opacity:ready ? 1 : 0}} draggable={false} alt="" loading={lazy ? "lazy" : "eager"} src={`/${image}`}
      onError={() => setBroken(image)} />}
    {!ready && <>
      <span className="coast-print" />
      {framed && <span className="framed-print"><Artwork work={work} /></span>}
      {!wide && <span className="print-lettering">
        <span className="print-star">✦</span>
        <span className="print-title">{work.title}</span>
        <span className="print-imprint">Shionari　·　{work.id.padStart(3,"0")}</span>
      </span>}
    </>}
  </span>;
}
