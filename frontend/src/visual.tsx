import { useState, type ComponentProps } from "react";

export function Brand() {
  return <div className="brand" aria-label="Shionari">
    <span>Shionari</span>
    <svg aria-hidden="true" viewBox="0 0 54 12" fill="none">
      <path d="M1 7 C12 8 16 1 27 5 S42 10 53 4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    </svg>
  </div>;
}

export function PrimaryButton({ className, ...props }: ComponentProps<"button">) {
  return <button type="button" className={["primary-button", className].filter(Boolean).join(" ")} {...props} />;
}

export function Cover({ reference, lazy = false, reflection = false }: {
  reference: string | null; lazy?: boolean; reflection?: boolean;
}) {
  const [broken, setBroken] = useState<string | null>(null);
  const src = reference && reference !== broken ? `/${reference}` : undefined;
  return <span className="cover">
    {src ? <>
      <img src={src} alt="" loading={lazy ? "lazy" : "eager"} draggable={false} onError={() => setBroken(reference)} />
      {reflection && <img className="cover-reflection" src={src} alt="" aria-hidden="true" draggable={false} />}
    </> : <span>无封面</span>}
  </span>;
}
