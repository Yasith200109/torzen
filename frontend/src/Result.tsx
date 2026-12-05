import { useState } from "react";
import type { Inspection } from "./api";
import { formatBytes } from "./format";

const PAGE = 200;

export function Result({ data }: { data: Inspection }) {
  const [query, setQuery] = useState("");
  const [limit, setLimit] = useState(PAGE);
  const files = data.files ?? [];
  const matches = files.filter((f) => f.path.toLowerCase().includes(query.toLowerCase()));

  return (
    <section aria-label="Torrent details" className="rounded-2xl border border-line bg-panel p-5 sm:p-6">
      <h2 className="text-xl font-semibold break-words">{data.name || "Unnamed torrent"}</h2>
      <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
        {data.infoHashV1 && <Item label="Info hash (v1)" value={data.infoHashV1} />}
        {data.infoHashV2 && <Item label="Info hash (v2)" value={data.infoHashV2} />}
        {data.totalSize !== undefined && <Item label="Total size" value={formatBytes(data.totalSize)} />}
        {data.private !== undefined && <Item label="Private torrent" value={data.private ? "Yes" : "No"} />}
        <Item
          label="Trackers"
          value={`${data.trackers.length} accepted${data.rejectedTrackers ? `, ${data.rejectedTrackers} blocked or skipped` : ""}`}
        />
      </dl>

      {data.files === undefined ? (
        <p className="mt-5 text-sm text-muted">
          A magnet link doesn't include a file list. Fetching it from peers needs the torrent engine, which isn't part
          of this release. Upload the .torrent file to see its contents.
        </p>
      ) : (
        <>
          <label className="mt-6 block text-sm text-muted">
            Search {files.length} {files.length === 1 ? "file" : "files"}
            <input
              type="search"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setLimit(PAGE);
              }}
              className="mt-1 w-full rounded-lg border border-line bg-ink px-3 py-2 text-slate-100"
            />
          </label>
          {matches.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted">No files match your search.</p>
          ) : (
            <ul className="mt-3 divide-y divide-line text-sm">
              {matches.slice(0, limit).map((f) => (
                <li key={f.index} className="flex justify-between gap-4 py-2">
                  <span className="min-w-0 break-all">{f.path}</span>
                  <span className="shrink-0 text-muted tabular-nums">{formatBytes(f.size)}</span>
                </li>
              ))}
            </ul>
          )}
          {matches.length > limit && (
            <button type="button" onClick={() => setLimit(limit + PAGE)} className="mt-3 text-sm text-electric">
              Show more
            </button>
          )}
        </>
      )}
    </section>
  );
}

function Item({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-muted">{label}</dt>
      <dd className="break-all">{value}</dd>
    </div>
  );
}
