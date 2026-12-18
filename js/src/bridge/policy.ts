// framePolicy is prx.FramePolicy, the Content-Security-Policy of a
// plugin's own UI, written with 'self' for the UI's own origin; a test on
// the Go side keeps the two the same.
export const framePolicy =
  "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; connect-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'";

// framePolicyFor is prx.FramePolicyFor, what a host sends with every file
// of a UI served from origin that only pages of ancestors may frame.
// origin stands beside each 'self': WebKit matches 'self' in a sandboxed
// frame against the frame's opaque origin, so it would refuse the UI its
// own fetches and workers.
export const framePolicyFor = (origin: string, ...ancestors: string[]): string =>
  `${framePolicy.replaceAll("'self'", `'self' ${origin}`)}; frame-ancestors ${ancestors.length > 0 ? ancestors.join(" ") : "'none'"}`;
