"use client";
import { useEffect, useState } from "react";

/** QR di-render di klien dari matriks (tanpa dangerouslySetInnerHTML). Selalu hitam di atas putih agar terbaca pemindai di tema gelap. */
export function QrCode({ value, alt }: { value: string; alt: string }) {
  const [m, setM] = useState<boolean[][] | null>(null);
  useEffect(() => {
    let live = true;
    void import("uqr").then(({ encode }) => { if (live) setM(encode(value, { ecc: "M", border: 0 }).data); });
    return () => { live = false; };
  }, [value]);
  if (!m) return <div className="skeleton size-48" aria-hidden />;
  const n = m.length, pad = 4;
  let d = "";
  m.forEach((row, y) => row.forEach((on, x) => { if (on) d += `M${x + pad} ${y + pad}h1v1h-1z`; }));
  return (
    <svg role="img" aria-label={alt} viewBox={`0 0 ${n + pad * 2} ${n + pad * 2}`} className="size-52 rounded-md border border-line bg-white" shapeRendering="crispEdges">
      <path d={d} fill="#000" />
    </svg>
  );
}
