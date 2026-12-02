export async function backdropSource(
  cover: string | null, background: string | null,
  decode: (ref: string) => Promise<string | null>,
  isCurrent: () => boolean,
) {
  const hd = background ? await decode(background) : null;
  if (!isCurrent()) return;
  if (hd) return { src: hd, sharp: true };
  const src = cover ? await decode(cover) : null;
  if (isCurrent()) return { src, sharp: false };
}
