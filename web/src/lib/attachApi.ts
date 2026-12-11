// Klien lampiran sesuai kontrak final (openapi.yaml, F-05).
import { ApiError, classifyError, xsrfToken } from "./api";
import type { AttachLimits, Quota } from "./attachments";

export type ScanStatus = "uploading" | "scanning" | "clean" | "infected" | "failed";
export type Attachment = {
  id: string; ticket_id: string; comment_id: string | null; uploader_id: string; name: string; mime: string; size_bytes: number;
  scan_status: ScanStatus; sanitized?: boolean; previewable?: boolean; created_at: string; scanned_at: string | null; download_url?: string;
};
export type QuotaInfo = { quota: Quota; limits: AttachLimits };

/** Unggah berkas (multipart, satu permintaan = satu balasan) dengan progres dan pembatalan. Token CSRF lewat header; tanpa storage. */
export function uploadAttachments(ticketId: string, files: File[], opts: { commentId?: string; onProgress?: (pct: number) => void; signal?: AbortSignal } = {}): Promise<{ data: Attachment[]; quota?: Quota }> {
  return new Promise((resolve, reject) => {
    const fd = new FormData();
    for (const f of files) fd.append("files", f, f.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/tickets/${ticketId}/attachments${opts.commentId ? `?comment_id=${encodeURIComponent(opts.commentId)}` : ""}`);
    xhr.setRequestHeader("Accept", "application/json");
    const tok = xsrfToken();
    if (tok) xhr.setRequestHeader("X-XSRF-TOKEN", tok);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (e) => { if (e.lengthComputable) opts.onProgress?.(Math.round((e.loaded / e.total) * 100)); };
    xhr.onerror = () => reject(new ApiError(0, "network"));
    xhr.onabort = () => reject(new ApiError(0, "aborted"));
    xhr.onload = () => {
      let data: unknown;
      try { data = JSON.parse(xhr.responseText); } catch { /* 413 proxy = HTML */ }
      if (xhr.status >= 200 && xhr.status < 300) { resolve(data as { data: Attachment[]; quota?: Quota }); return; }
      const c = classifyError(xhr.status, data);
      reject(new ApiError(xhr.status, c.code, c.fields, c.retryAfter));
    };
    opts.signal?.addEventListener("abort", () => xhr.abort());
    xhr.send(fd);
  });
}
export const downloadUrl = (a: Pick<Attachment, "id" | "download_url">) => a.download_url ?? `/api/attachments/${a.id}/download`;
export const inlineUrl = (a: Pick<Attachment, "id">) => `/api/attachments/${a.id}/download?inline=1`;
