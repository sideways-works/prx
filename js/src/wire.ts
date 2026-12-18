// The wire format of a prx page: the tree a host sends at first, the
// patches that follow, and the worker's messages. It mirrors the Go types
// of the same names in github.com/sideways-works/prx.

// Value is words or a value: a key of the plugin's words with its
// arguments, a cell of the page's state, or a plain value.
export type Value = {
  key?: string;
  args?: Record<string, Value>;
  cell?: string;
  v?: string | number | boolean | null;
};

export type Option = { value: string; label: Value; hint?: Value };
export type Head = { label: Value; end?: boolean; quiet?: boolean };
export type Series = { label: Value; x: number[]; y: number[] };
export type Part = { kind: string; value: number };

// Props are an element's settings; each element reads the ones it names.
export type Props = {
  text?: Value;
  hint?: Value;
  level?: number;
  tone?: string;
  status?: string;
  href?: string;
  on?: string;
  server?: Record<string, string>;
  arg?: string;
  submit?: boolean;
  name?: string;
  value?: Value;
  input?: string;
  required?: boolean;
  options?: Option[];
  columns?: Value[];
  pages?: Value;
  cols?: number;
  unit?: string;
  series?: Series[];
  placeholder?: Value;
  count?: Value;
  short?: Value;
  current?: boolean;
  disabled?: boolean;
  size?: number;
  icon?: string;
  heads?: Head[];
  select?: string;
  look?: string[];
  space?: string;
  busy?: boolean;
  shape?: string;
  start?: number;
  parts?: Part[];
  fill?: number;
  of?: number;
  // fields are the plugin's own element's props, set as its properties
  fields?: Record<string, Value>;
};

// The elements a host draws, as prx.Types lists them.
export const kinds = [
  "stack",
  "row",
  "grid",
  "section",
  "heading",
  "text",
  "link",
  "button",
  "form",
  "field",
  "select",
  "checkbox",
  "table",
  "table-row",
  "status",
  "chart",
  "empty",
  "loading",
  "dialog",
  "tabs",
  "tab",
  "list",
  "item",
  "image",
  "download",
  "logo",
  "shell",
  "sidenav",
  "navgroup",
  "navitem",
  "para",
  "tiles",
  "tile",
  "filters",
  "segments",
  "data",
  "data-row",
  "card",
  "check",
  "tag",
  "command",
  "copy",
  "crumbs",
  "header",
  "facts",
  "fact",
  "markdown",
  "radios",
  "callout",
  "panel",
  "split",
  "pills",
  "glyph",
  "title",
  "name",
  "chips",
  "skeleton",
  "spark",
  "bars",
  "bar",
  "embed",
  "meter",
  "element",
] as const;

export type Kind = (typeof kinds)[number];

// Node is one element: its full key, its kind, its props and children.
export type Node = { k: string; t: Kind; p?: Props; c?: Node[] };

export type Cells = Record<string, unknown>;

// Env is what a page renders from: who opens it, in which language, the
// props its mount passes, and the call's time.
export type Env = {
  caller?: { subject: string; role: string };
  lang?: string;
  props?: Record<string, string>;
  at?: string;
};

// Op is one step of a patch: a cell's new value (none: removed), an
// element replaced, or an element's children reordered with new ones.
export type Op = {
  op: "cell" | "replace" | "children";
  id?: string;
  v?: unknown;
  key?: string;
  node?: Node;
  order?: string[];
  add?: Node[];
};

// Input is what an element does: its key, its action, and its value or
// a form's values.
export type Input = {
  key: string;
  action: string;
  value?: string;
  values?: Record<string, string>;
};

// Rendered is a page rendered from scratch, as the host's page socket and
// its first request answer it.
export type Rendered = {
  type?: "render";
  // page is the host's id of the open page
  page: string;
  seq: number;
  tree: Node;
  cells: Cells;
  data?: Record<string, unknown>;
  data_errors?: Record<string, string>;
  // messages are the plugin's words in the page's language
  messages?: Record<string, unknown>;
  // live: the socket pushes patches; note: what the page says of its
  // updates, such as "reload"
  live?: boolean;
  note?: string;
  // wasm: the plugin's browser build, when the page may run there, and
  // env, what its worker starts from
  wasm?: string;
  env?: Env;
  // fallback: when the browser can't run the page, the server takes it
  // over; false: the page stops and says why
  fallback?: boolean;
};

// Reply is the host's answer to a message, or a patch it pushed.
export type Reply = {
  type: "patch" | "refused" | "problem" | "data";
  seq?: number;
  event?: number;
  ops?: Op[];
  message?: string;
  text?: Value;
  data?: Record<string, unknown>;
  data_errors?: Record<string, string>;
  // a read's answer: its id, and its value or why it failed
  id?: string;
  value?: unknown;
  error?: string;
};

// Need is a read the worker lacks.
export type Need = { id: string; read: string; args?: unknown[] };

// WorkerOut is the worker's answer: the tree it started with or a patch,
// the reads it lacks, a writing event for the server, the cells it
// changed, a refusal's words; pending, a change waiting for its reads.
export type WorkerOut = {
  tree?: Node;
  ops?: Op[];
  needs?: Need[];
  send?: Input;
  cells?: Record<string, unknown>;
  problem?: Value;
  error?: string;
  pending?: boolean;
};
