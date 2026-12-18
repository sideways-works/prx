// The bridge between a plugin's own UI and the page that mounts it.
export {
  type FramedElements,
  type FramedOptions,
  framedElements,
  mountElement,
} from "./element.js";
export { type Handlers, type Served, type ServeOptions, Session, serve } from "./host.js";
export { framePolicy, framePolicyFor } from "./policy.js";
export {
  attach,
  type CallOptions,
  type ConnectOptions,
  connect,
  type Direct,
  direct,
  forget,
  type Host,
} from "./ui.js";
export {
  BridgeError,
  type Code,
  type Context,
  type Emits,
  hrefRefusal,
  routeRefusal,
  type Tone,
} from "./wire.js";
export { frameWorker } from "./worker.js";
