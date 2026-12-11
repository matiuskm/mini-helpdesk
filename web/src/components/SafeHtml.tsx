"use client";
import { useEffect, useRef } from "react";

/**
 * SATU-SATUNYA tempat dangerouslySetInnerHTML di aplikasi. Alasan: konten tiket/komentar dirender dari HTML yang SUDAH disanitasi server
 * (allowlist tag, FR-29); markdown mentah tidak pernah dirender di klien untuk konten tersimpan.
 * Defensif: tautan eksternal dipaksa target=_blank + rel="noopener noreferrer"; tautan non-http(s)/mailto dinetralkan.
 */
export function SafeHtml({ html, className = "" }: { html: string; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    ref.current?.querySelectorAll("a[href]").forEach((a) => {
      const href = a.getAttribute("href") ?? "";
      if (/^(https?:)?\/\//i.test(href)) { a.setAttribute("target", "_blank"); a.setAttribute("rel", "noopener noreferrer"); }
      else if (!/^(mailto:|#|\/)/i.test(href)) a.removeAttribute("href");
    });
  }, [html]);
  return <div ref={ref} className={`prose-hd ${className}`} dangerouslySetInnerHTML={{ __html: html }} />;
}
