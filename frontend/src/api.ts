export interface TorrentFile {
  index: number;
  path: string;
  size: number;
}

export interface Inspection {
  infoHashV1?: string;
  infoHashV2?: string;
  name?: string;
  totalSize?: number;
  private?: boolean;
  files?: TorrentFile[];
  trackers: string[];
  rejectedTrackers: number;
}

export const MAX_UPLOAD_BYTES = 4 * 1024 * 1024;

async function request(path: string, init: RequestInit): Promise<Inspection> {
  let res: Response;
  try {
    res = await fetch(path, { ...init, signal: AbortSignal.timeout(30_000) });
  } catch {
    throw new Error("Can't reach the TORZEN server. Check your connection and try again.");
  }
  const body: unknown = await res.json().catch(() => null);
  if (!res.ok || body === null) {
    const message = (body as { error?: { message?: string } } | null)?.error?.message;
    throw new Error(message ?? `The server returned an error (${res.status}).`);
  }
  return body as Inspection;
}

export const inspectMagnet = (uri: string) =>
  request("/api/v1/inspect/magnet", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ uri }),
  });

export function inspectTorrent(file: File) {
  if (file.size > MAX_UPLOAD_BYTES) {
    return Promise.reject(new Error("The torrent file is larger than 4 MB."));
  }
  return request("/api/v1/inspect/torrent", {
    method: "POST",
    headers: { "Content-Type": "application/x-bittorrent" },
    body: file,
  });
}
