// frameWorker starts a worker from a script of the UI's own bundle. A
// sandboxed frame's origin is opaque, so the browser refuses a worker
// started from the script's address; one started from the script's text,
// as a blob, runs. The script is a classic one, bundled into one file:
// a blob has no address to import from.
export async function frameWorker(
  url: string | URL,
  opts: { signal?: AbortSignal } = {},
): Promise<Worker> {
  const res = await fetch(url, { signal: opts.signal });
  if (!res.ok) throw new Error(`the worker's script: ${res.status}`);
  const blob = new Blob([await res.text()], { type: "text/javascript" });
  const src = URL.createObjectURL(blob);
  try {
    return new Worker(src);
  } finally {
    // the worker has read its script once it starts
    setTimeout(() => URL.revokeObjectURL(src), 10_000);
  }
}
