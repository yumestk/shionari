import { useEffect, useState } from "react";
import { backdropSource } from "./backdropSource";

type Frame = { id: number; src: string | null; sharp: boolean };

async function decoded(reference: string) {
  const image = new Image();
  image.src = `/${reference}`;
  try {
    await image.decode();
    return image.src;
  } catch {
    return null;
  }
}

export function Backdrop({ cover, background = null }: { cover: string | null; background?: string | null }) {
  const [frames, setFrames] = useState<Frame[]>([{ id: 0, src: null, sharp: false }]);

  useEffect(() => {
    let active = true;
    void backdropSource(cover, background, decoded, () => active).then((next) => {
      if (!active || !next) return;
      setFrames(([front]) => front.src === next.src && front.sharp === next.sharp
        ? [front] : [{ id: front.id + 1, ...next }, front]);
    });
    return () => { active = false; };
  }, [cover, background]);

  return <div className="backdrop" aria-hidden="true">
    {[...frames].reverse().map(({ id, src, sharp }) => <div key={id} className={sharp ? "backdrop-frame backdrop-sharp" : "backdrop-frame"}>
      {src && <img src={src} alt="" />}
    </div>)}
    <div className="backdrop-shade" />
  </div>;
}
