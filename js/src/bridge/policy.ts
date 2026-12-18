// framePolicy is prx.FramePolicy, the Content-Security-Policy a host sends
// with every file of a plugin's own UI and with its frame document; a test
// on the Go side keeps the two the same. A host adds frame-ancestors, its
// own origins.
export const framePolicy =
  "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; connect-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'";

// framePolicyFor is framePolicy for a UI only pages of ancestors may frame.
export const framePolicyFor = (...ancestors: string[]): string =>
  `${framePolicy}; frame-ancestors ${ancestors.length > 0 ? ancestors.join(" ") : "'none'"}`;
