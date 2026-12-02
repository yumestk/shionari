import { useEffect, useState } from "react";

type Frame = { id: number; src: string | null };

export function Backdrop({ cover }: { cover: string | null }) {
  const [frames, setFrames] = useState<Frame[]>([{ id: 0, src: null }]);

  useEffect(() => {
    let active = true;
    function show(src: string | null) {
      if (!active) return;
      setFrames(([front]) => front.src === src ? [front] : [{ id: front.id + 1, src }, front]);
    }
    if (!cover) {
      show(null);
      return;
    }
    const image = new Image();
    image.src = `/${cover}`;
    void image.decode().then(() => show(image.src), () => show(null));
    return () => { active = false; };
  }, [cover]);

  return <div className="backdrop" aria-hidden="true">
    {[...frames].reverse().map(({ id, src }) => <div key={id} className="backdrop-frame">
      {src && <img src={src} alt="" />}
    </div>)}
    <div className="backdrop-shade" />
  </div>;
}
