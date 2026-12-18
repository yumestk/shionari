import { useLayoutEffect, useRef } from "react";
import "./sea.css";

interface SeaProps {
  amber: boolean;
  scene: "moon" | "surf" | "library" | "memories";
  still: boolean;
  rippleKey?: string | number;
}

export function Sea({ amber, scene, still, rippleKey }: SeaProps) {
  const shelf = scene === "library" || scene === "memories";
  return <div aria-hidden="true" className="coast-sea" data-scene={shelf ? "shelf" : scene}
    data-amber={amber} data-still={still}>
    {scene === "moon" && <Moon still={still} rippleKey={rippleKey} />}
    {shelf && <>
      <div className="sea-panorama" />
      {!amber && <div className="sea-spray" />}
      <div className="sea-curves" />
    </>}
  </div>;
}

function Moon({ still, rippleKey }: Pick<SeaProps, "still" | "rippleKey">) {
  const sky = useRef<HTMLCanvasElement>(null);
  const light = useRef<HTMLCanvasElement>(null);
  const glint = useRef<HTMLCanvasElement>(null);
  const rings = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const night = sky.current!;
    const waves = [light.current!, glint.current!];
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      if (width && height) paint(night, waves, width, height);
    });
    observer.observe(night);
    return () => observer.disconnect();
  }, []);

  useLayoutEffect(() => {
    if (!still) ripple(rings.current!);
  }, [still, rippleKey]);

  useLayoutEffect(() => {
    const layer = rings.current!;
    const host = layer.closest<HTMLElement>(".coast");
    if (still || !host) return;
    const splash = (event: MouseEvent) => {
      if (!event.detail || event.target instanceof Element && event.target.closest("button, input, textarea, dialog")) return;
      const { left, top } = layer.getBoundingClientRect();
      if (event.clientY > top) ripple(layer, event.clientX - left, event.clientY - top);
    };
    host.addEventListener("click", splash);
    return () => {
      host.removeEventListener("click", splash);
      layer.replaceChildren();
    };
  }, [still]);

  return <>
    <canvas ref={sky} className="sea-sky" />
    <div className="sea-water">
      <canvas ref={light} />
      <canvas ref={glint} />
      <div ref={rings} className="sea-rings" />
    </div>
  </>;
}

function ripple(layer: HTMLElement, x?: number, y?: number) {
  while (layer.childElementCount > 6) layer.firstElementChild!.remove();
  for (let i = 0; i < 3; i++) {
    const ring = document.createElement("i");
    if (x !== undefined) ring.style.left = x + "px";
    if (y !== undefined) ring.style.top = y + "px";
    layer.append(ring);
    const flow = ring.animate([
      { opacity: 0, transform: "scale(.04)" },
      { opacity: .68, offset: .1 },
      { opacity: 0, transform: "scale(1)" },
    ], { duration: 1590, delay: i * 94, easing: "cubic-bezier(.12,.44,.31,1)" });
    flow.onfinish = () => ring.remove();
  }
}

function paint(sky: HTMLCanvasElement, waves: HTMLCanvasElement[], width: number, height: number) {
  const scale = Math.min(1.6, devicePixelRatio, Math.sqrt(4_000_000 / (width * height)));
  const moon = width * .79;
  const shore = height * .545;
  let seed = 183;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;

  sky.width = width * scale;
  sky.height = height * scale;
  const ctx = sky.getContext("2d");
  if (!ctx) return;
  ctx.scale(scale, scale);
  const gradient = ctx.createLinearGradient(0, 0, 0, height);
  const stops = [0, .22, .395, .505, .544, .546, .65, .81, 1];
  ["#051531", "#113865", "#2875ab", "#6cbfd2", "#f2cccc", "#337ba0", "#0c3961", "#061935", "#04132b"]
    .forEach((color, i) => gradient.addColorStop(stops[i], color));
  ctx.fillStyle = gradient;
  ctx.fillRect(0, 0, width, height);

  const glow = (x: number, y: number, radius: number, opacity: number) => {
    const halo = ctx.createRadialGradient(x, y, 0, x, y, radius);
    halo.addColorStop(0, "rgba(188,248,255," + opacity + ")");
    halo.addColorStop(1, "rgba(188,248,255,0)");
    ctx.fillStyle = halo;
    ctx.fillRect(x - radius, y - radius, 2 * radius, 2 * radius);
  };
  const moonY = height * .189;
  glow(moon, moonY, height * .41, .25);
  glow(moon, moonY, height * .1, .48);
  ctx.fillStyle = "#fffbea";
  ctx.beginPath();
  ctx.arc(moon, moonY, height * .028, 0, Math.PI * 2);
  ctx.fill();

  for (let i = 0; i < width * .43; i++) {
    const x = random() * width, y = random() * shore, radius = random() ** 4 * 1.5 + .22;
    ctx.fillStyle = "rgba(240,255,255," + random() * .77 + ")";
    ctx.beginPath();
    ctx.arc(x, y, radius, 0, Math.PI * 2);
    ctx.fill();
    if (radius > 1.48) {
      glow(x, y, 9, .4);
      ctx.fillStyle = "#d4feff88";
      ctx.fillRect(x - 4, y, 8, .55);
      ctx.fillRect(x, y - 5, .5, 10);
    }
  }

  for (let i = 0; i < 3; i++) {
    const x = random() * width, y = random() * shore * .55;
    const tail = ctx.createLinearGradient(x, y, x + 145, y - 55);
    tail.addColorStop(0, "#dcffffae");
    tail.addColorStop(1, "#dfffff00");
    ctx.strokeStyle = tail;
    ctx.beginPath();
    ctx.moveTo(x, y);
    ctx.lineTo(x + 145, y - 55);
    ctx.stroke();
  }

  for (let j = 0; j < 30; j++) {
    const x = width * random(), y = shore * (.59 + random() * .41);
    for (let i = 0; i < 26; i++) {
      ctx.fillStyle = "rgba(230,235,255," + random() * .036 + ")";
      ctx.beginPath();
      ctx.ellipse(x + random() * 210, y + random() * 11, random() * 75, random() * 2, -.043, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  for (const [j, color] of ["#668bad", "#315e88", "#123961"].entries()) {
    ctx.beginPath();
    ctx.moveTo(0, shore);
    let noise = 0;
    for (let x = 0; x <= width; x++) {
      noise = (noise + random() - .5) * .95;
      const peak = 1 + Math.sin(x * .013 + j * 3) * .26 + Math.sin(x * .062 + j) * .073 + noise * .039;
      const elevation = (Math.abs(x / width - .5) * 2 - .38) * peak * height * (.14 - j * .035);
      ctx.lineTo(x, shore - Math.max(0, elevation - j * 4));
    }
    ctx.lineTo(width, shore);
    ctx.fillStyle = color;
    ctx.fill();
  }

  for (let i = 0; i < 140; i++) {
    const x = random() * width;
    if (Math.abs(x / width - .5) < .32) continue;
    ctx.fillStyle = random() > .3 ? "#ffeec1" : "#c9e9ff";
    ctx.fillRect(x, shore - random() * 5, random() * 2, 1);
  }

  for (const layer of waves) {
    layer.width = width * scale;
    layer.height = height * .46 * scale;
    const water = layer.getContext("2d");
    if (!water) continue;
    water.scale(scale, scale);
    water.fillStyle = "#bdffff";
    for (let i = 0; i < width * 3.4; i++) {
      const depth = random() ** 1.85, x = width * random(), y = depth * height * .46;
      const shine = Math.max(0, 1 - Math.abs(x - moon) / (width * (.022 + .21 * depth)));
      water.globalAlpha = (.068 + shine * .75) * (1 - depth) ** 2 * random();
      water.fillRect(x, y, (random() * 17 + 1) * (.35 + depth) + shine * 4, .45 + depth + shine);
    }
  }
}
