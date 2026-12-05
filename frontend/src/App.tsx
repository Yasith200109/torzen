import { useState, type FormEvent } from "react";
import { inspectMagnet, inspectTorrent, type Inspection } from "./api";
import { Result } from "./Result";

type State =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "error"; message: string }
  | { status: "done"; data: Inspection; id: number };

export function App() {
  const [uri, setUri] = useState("");
  const [state, setState] = useState<State>({ status: "idle" });
  const busy = state.status === "loading";

  async function run(task: () => Promise<Inspection>) {
    setState({ status: "loading" });
    try {
      setState({ status: "done", data: await task(), id: Date.now() });
    } catch (e) {
      setState({ status: "error", message: e instanceof Error ? e.message : "Something went wrong." });
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!busy && uri.trim()) void run(() => inspectMagnet(uri));
  }

  return (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col px-4">
      <header className="flex items-center gap-3 py-5">
        <img src="/logo.svg" alt="" className="size-9" />
        <span className="text-lg font-bold tracking-[0.25em]">TORZEN</span>
      </header>
      <main className="flex-1 space-y-6 py-8">
        <div>
          <h1 className="bg-linear-to-r from-electric to-violet bg-clip-text pb-1 text-4xl font-bold text-transparent sm:text-5xl">
            Stream Without Limits
          </h1>
          <p className="mt-3 text-muted">
            Early development build: inspect magnet links and .torrent files. Streaming and downloads aren't available
            yet.
          </p>
        </div>

        <form onSubmit={submit} className="space-y-3 rounded-2xl border border-line bg-panel p-5 sm:p-6">
          <label htmlFor="magnet" className="block text-sm font-medium">
            Magnet link
          </label>
          <div className="flex flex-col gap-3 sm:flex-row">
            <input
              id="magnet"
              value={uri}
              onChange={(e) => setUri(e.target.value)}
              placeholder="magnet:?xt=urn:btih:…"
              autoComplete="off"
              spellCheck={false}
              className="min-w-0 flex-1 rounded-lg border border-line bg-ink px-3 py-2.5"
            />
            <button
              type="submit"
              disabled={busy || !uri.trim()}
              className="rounded-lg bg-linear-to-r from-electric to-violet px-5 py-2.5 font-semibold transition-opacity disabled:opacity-40"
            >
              Inspect
            </button>
          </div>
          <label className="block pt-2 text-sm text-muted">
            Or choose a .torrent file
            <input
              type="file"
              accept=".torrent,application/x-bittorrent"
              disabled={busy}
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = "";
                if (file) void run(() => inspectTorrent(file));
              }}
              className="mt-2 block w-full text-sm file:mr-3 file:rounded-lg file:border-0 file:bg-line file:px-4 file:py-2 file:text-slate-100"
            />
          </label>
        </form>

        <div aria-live="polite">
          {state.status === "loading" && (
            <div role="status" className="h-40 animate-pulse rounded-2xl bg-panel">
              <span className="sr-only">Inspecting…</span>
            </div>
          )}
          {state.status === "error" && (
            <p role="alert" className="rounded-xl border border-red-500/40 bg-red-500/10 p-4 text-red-200">
              {state.message}
            </p>
          )}
          {state.status === "done" && <Result key={state.id} data={state.data} />}
          {state.status === "idle" && <p className="text-center text-sm text-muted">Nothing inspected yet.</p>}
        </div>
      </main>
      <footer className="py-6 text-xs text-muted">Only use content you own or are authorized to access.</footer>
    </div>
  );
}
