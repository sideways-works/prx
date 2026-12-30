# Hosting plugins

A host is any product that runs prx plugins and draws their pages. prx
leaves the look, the access model and the data to the host. This document
is the contract every host keeps, so a plugin behaves the same in each:
what it may do, what a viewer and an admin see, and what is refused.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be read as
in RFC 2119 and RFC 8174 when they are in capitals. A host that keeps every
MUST conforms. The conformance kit (`hosttest`) checks each MUST a test can
observe through the host's own API; "Conformance" at the end lists the
ones it can't, and why.

The words used below:

- the **viewer**: the person, or the person's agent, whose browser or
  client shows a page;
- an **admin**: someone the host lets install plugins and approve what
  they ask for;
- the **operator**: whoever runs the host's install, with switches no
  admin reaches through the host's UI or API;
- the **pin**: the plugin's code as the host fetched and verified it;
- a plugin's **own code in the browser**: a UI bundle (`ui.bundle`), its
  own elements (`prx.Element`, `ui.elements`) or a module of custom
  elements (`ui.module`). A plugin with none of these draws only through
  the host's renderer.

## Two axes of trust

A plugin is trusted, or not, on two axes that don't depend on each other:
where its process runs, and what its code may do in the browser.

### The process: sandboxed by default

- A host MUST run every plugin's process in a sandbox: no network of its
  own (see "Egress"), no file of the host's but its program, its socket
  and its approved secrets, an environment made afresh, and the host's
  user without privileges.
- A host MAY offer **danger mode**: one plugin's process run without the
  sandbox, as a plain child process of the host. When it does:
  - it MUST be an explicit toggle on one installed plugin, set by an
    admin of the whole install, never a default and never a switch for
    every plugin at once;
  - turning it on MUST name the plugin and its pin again (the name typed)
    and say in plain words what the process can then reach;
  - it MUST hold for that pin alone: an upgrade, another checksum or the
    same name from another source runs sandboxed, and the host records
    why it turned danger mode off;
  - the operator MUST have a switch, out of every admin's reach, that
    turns danger mode off for the whole install; with it off, every
    process runs sandboxed at the host's next look and the toggle is
    refused, saying the operator turned it off;
  - every change, an admin's, an upgrade's or the operator's, MUST be
    recorded with who, when, which pin and why (see "Audit").
- A process in danger mode still gets its secrets and host calls exactly
  as a sandboxed one does, and its pin is still checked before it starts.

### The browser: described pages are trusted, own code is framed

- A plugin with no own code in the browser has **trusted UI**. Its pages
  are trees the host's own renderer draws, so they MUST show at once, with
  no approval step for the UI. Its process is still sandboxed by default,
  and its egress, secrets and write scopes still need an admin's approval
  at install.
- A plugin with own code in the browser MUST NOT draw anything of its own
  until an admin approves that code. Until then the host MUST show a
  placeholder in its place, naming the plugin and saying its UI waits for
  approval. The described parts of its pages draw as any described page.
- Approval lets the code draw its own pixels inside a box. Approved, the
  host MUST mount it in a frame (see "A plugin's own UI: the frame"),
  inside a border the host draws with the plugin's name, so a viewer
  always tells the plugin's pixels from the host's.
- `ui.bundle` and `prx.Element` MUST always be framed, approved or not, on
  every host.
- `ui.module` is framed by default too. A host MAY offer one more tier on
  top of approval, **trust**, which mounts a `ui.module`'s elements in the
  host's own page, running as each viewer. The tier is OPTIONAL for hosts.
  A host that offers it:
  - MUST require both an operator's switch that allows trust install-wide
    and an admin's toggle for the one plugin (`plugmanifest.Trust`);
  - MUST ask for trust as a step of its own after approval, with a
    confirmation that says the plugin's code then runs as each viewer,
    with their access;
  - MUST record each trust and each withdrawal (see "Audit").

  `trust.Place(kind)` says where to mount each kind of own code:
  `InFrame` for `plugmanifest.OwnBundle` and `plugmanifest.OwnElement`
  always, and for `plugmanifest.OwnModule` unless both switches hold.

  The kind follows where the element's code comes from, not where it
  mounts. An element the bundle defines (`ui.elements`) is `OwnElement`,
  in a described page or at a point. An element of the module
  (`ui.module`) is `OwnModule` wherever the host mounts it: embedded in a
  described page (`prx.Embed`), at one of its points as a panel, or at a
  point as a page of its own (such as under `nav`). Trusted, the host
  mounts it in its page at any of these, inside its border with the
  plugin's name; untrusted, it frames it on the plugin's UI origin and
  hands it the point's props as attributes, by message.

## Pins

- A plugin MUST be pinned to exact bytes: a commit, a zip, or a release,
  each with its SHA-256 (a release's files, or its `SHA256SUMS`, by
  checksum).
- A host MUST fetch the plugin by that checksum and refuse bytes that
  don't match it. A tag, a branch or "latest" alone is never a pin.
- The install MUST record the pin: where it came from, the version, the
  commit when there is one, and the checksums.
- A host MUST read the pin again for every page event (see "Event
  order"). A pin removed or replaced ends every open page of the old one
  with `gone`.
- An upgrade is a new pin: it asks again for whatever the old pin's
  approvals don't cover (see "Writes and scopes", "Secrets", "Egress"),
  and its own code in the browser needs approval again when its bundle's
  digest or module changed.

## Describe

`<program> describe` prints the plugin's describe answer. prx adds a `ui`
object to it (`prx.Described`):

- `protocol`: the contract's version, `prx.Protocol`; 2 from v0.2.0, 3
  from v0.3.0, where pages may hold the plugin's own elements. A host
  MUST refuse a `ui` without one (an older prx's, whose pages declare no
  props) and one above its own `prx.Protocol` (a newer prx's, whose
  contract it doesn't know);
- `pages`: each page's name, the access that opens it, the actions its
  elements send with the access each needs, the actions that write
  (`writes`), and the props it takes;
- `mounts`: where pages, and the plugin's own elements, ask to appear
  (`nav`, a panel, a tab), the host deciding which places it has, each
  with the props it passes the page or element. A page's mount names it
  in `page`, an element's in `element`;
- `reads` and `functions`: what the browser may ask the plugin's process
  for, each with the access it needs;
- `requires`: every access the server code needs beyond a page's own;
- `module`, when the plugin ships custom elements for `prx.Embed`: the
  path of their script inside the plugin's release;
- `bundle`, when the plugin ships its own UI: the bundle's `entry` and the
  `languages` it ships words in (`plugin.Bundle`). The manifest's
  `ui.bundle` lists the files;
- `elements`, the plugin's own elements its bundle defines: each one's
  `tag`, the `props` and `events` it takes and sends, and the `access` a
  viewer needs for the host to mount it at a point.

describe's `mcp` lists the plugin's tools (see "Operations").

A host MUST run describe on the verified pin, sandboxed, and keep its
answer with the install. A plugin declares its own accesses in its
manifest (`permissions`, read by `plugmanifest`); see "Roles".

## The process

The host starts `<program> serve <socket>` and listens on the socket. Each
line is a JSON `prx.Frame`. The host starts a call (`call`, with the
call's name and its `prx.Call`) and the plugin answers it (`out`, a
`prx.Answer`, or `error`). Many calls share one connection, told apart by
their `id`.

| Call | When | What it carries |
|---|---|---|
| `ui` | a first render, an event, new props, `again` | the page, the caller, the language, the cells and data the host keeps, the event |
| `read` | the browser's worker lacks a read, or `ui.shows` | the read and its arguments |
| `notify` | an effect mounts, or a watched source changed | the effect and the changes |
| `source` | a page with a server run is open | the server run to join, for as long as the page is open |

The plugin keeps nothing of a page between calls: the host sends what it
keeps with every call.

### Served processes

- A serving process serves one pin, and callers whose approved secrets
  are the same: a host MUST NOT let a process that holds one space's
  secret values serve a caller of another (key the processes by the
  secrets' digests, never by their values).
- A host MUST give every call a deadline. A call past it fails, and the
  host MUST kill the process it ran in; its other calls in flight fail
  too.
- A host SHOULD stop a process that served no call for five minutes, and
  MUST stop it when its pin changes or goes, when its danger mode or
  secrets change, and when memory runs short (the least recently used
  idle process first). It closes the connection and gives the process two
  seconds before it kills it.
- A process that ends on its own fails its calls in flight; the next call
  starts another. A host MUST back off exponentially and MUST NOT start a
  process again in a loop: each start after a process that failed to
  start, or ended soon after it started, waits longer than the last, up to
  a bound, until one stays up. plugkit's `plugin.Served` is the reference.
  A host SHOULD use its numbers: a process that ended within a second of
  its start delays the next start by 100 ms, doubling with each such end
  in a row up to 5 s, and a call waits out the delay within its deadline.
- Every start and stop MUST be in the host's log with why.
- A host MAY keep a spare process per pin, started for no caller, that a
  caller's first call takes; a spare serves one caller set and is never
  handed back to the pool.

## Page context (props)

A page learns which record it is about through props: string values the
host passes in every call's `props` and in the worker's `env.props`. A
page declares the props it takes (`PageDef.Takes`), and describe lists
them on the page and on each of its mounts (`props`).

- A host MUST pass a page the props it declares and drop every other. The
  runtime refuses a `ui`, `notify`, `source` or `read` call that carries a
  prop its page doesn't take (`prx.ErrProp`), and so does the browser's
  worker on `start` and `props`.
- A declared prop the point doesn't know is left out, and the page reads
  it as empty.
- When the address changes (another record), the host MUST send the new
  props: a `ui` call with no state on the server, or a `props` op in the
  worker. The page draws anew from them.

The convention: a prop's name is lower snake case and names a record in
the host's own words, its readable name first and its id after with
`_id`, such as `repo` and `repo_id`. A point passes the props of the
records on its way down, so a nested point's props are its parent's plus
its own. For example, in one host a build's panel and tab (`build.panel`,
`build.tab`) pass `repo`, `pipeline` and `build`, and a job's tab adds
`node`; a point on no record, such as `nav` or `nav.main`, passes the
page's query plus `page` and `slot`. This is an example of the
convention, not a list: each host lists its points and their props in
its own plugin docs and maps its slots onto them; prx keeps no list.

## Host calls

While it answers a call, the plugin's server code may ask the host for
things. Each ask is a `prx.HostCall`, and the host answers each with a
`prx.HostAnswer`.

- A host MUST make every host call as the viewer, with the viewer in its
  own request context, so its own permission checks apply exactly as to
  the viewer's own request. It MUST NOT hand the plugin a token, a cookie
  or any credential: `prx.Caller` names who is viewing and their role, for
  words and nothing else. A call made with nobody viewing (a server run,
  an interceptor) acts as the plugin itself (see "Writes and scopes").
- Every host MUST answer two calls:
  - `page.require` (`prx.HostRequire`): does the viewer hold the access in
    `key`? Answer `true` or `false`.
  - `page.cells` (`prx.HostCells`): a server run's new cells, in `body`.
    Keep them and push them to the page.
- Every other call is the host's own: its records, its API, its actions.
  A host publishes a client package for them (see the README). A host
  MUST answer a call it doesn't offer with an error, at once.
- **Over the connection.** A page's call (`ui`, `read`, `notify`,
  `source`) asks while it runs: each ask is a `host` frame holding one
  `prx.HostCall`, and the host answers it with a frame of `host_answers`
  before the plugin goes on.
- **Rounds.** A plugin's own handler (`plugin.Handle`: a route, a
  receive) holds nothing between rounds: it answers `{"host": [...]}`, the
  calls the round needs (`prx.Context.Host` answers `prx.ErrPending` for
  one not answered yet), and the runtime asks them in one `host` frame.
  The host answers them, and the handler runs again with
  `host_answers`: the answers of every round so far, each round's after
  the last's, so a handler that asks in two rounds keeps the first
  round's answers. Over the socket the runtime keeps them, and names an
  ask without an id by what it asks, so an ask repeated in a later round
  is answered and kept once; a host that runs a call on the command line
  MUST send them all, an answer of an ask's call and id taking the place
  of the one before. A host MUST answer
  up to eight rounds of one call and fail the call after the eighth.
- A host MUST make each distinct host call once per call it started (a
  `ui` call with all its asks and rounds) and answer its repeats from what
  it kept, so a call never reads twice and every ask sees the same
  answer. A host MAY bound how many host calls one call makes.
- `prx.Call.At` is the call's time, the same in every round.

## Operations

A plugin's tools are operations it adds to its host: describe lists them
under `mcp.tools` (`prx.ToolInfo`, set with `plugin.Tool`), each with its
name, what it does, the JSON Schemas of its input and output, the access
it needs, the kind of place it runs at, whether it writes and with which
write scopes, and examples.

Operations are OPTIONAL for hosts. A host that doesn't offer them offers
no plugin's tools in any form and never makes the `operation` call; it
SHOULD tell an admin installing a plugin with tools that it doesn't offer
them, and installs the rest of the plugin as it would without them. Every
MUST below holds for a host that offers tools.

### The contract's version

- describe's `mcp.protocol` is the operation contract's version,
  `prx.OperationProtocol` (1), which moves on its own, apart from `ui`'s
  `protocol`. A host MUST refuse, at install, an `mcp` without one and one
  above the version it speaks.
- A host MUST send the plugin's own `mcp.protocol` in every call's
  `protocol`. The plugin's runtime answers a call of another version as
  `failed`.

### At install

A host MUST refuse, at install, a plugin whose tools don't check
(`prx.MCP.Check`, with the host's places and the plugin's manifest):

- at most `prx.MaxTools` (64) tools, of names of lower-case words joined
  by dots or hyphens, each once; the full name `<plugin>.<tool>` at most
  `prx.MaxToolName` (64) characters;
- a description of at most `prx.MaxToolDescription` (2048) bytes;
- an access that is a permission the plugin's manifest declares
  (`permissions`);
- a place the host offers tools at (below);
- write scopes for a writing tool alone, each one the manifest's `writes`
  asks for. A writing tool that names none writes the plugin's own
  records alone;
- schemas prx reads (`prx.ParseSchema`) whose type is `"object"`;
- at most `prx.MaxToolExamples` (8) examples, each input and output at
  most `prx.MaxToolExampleBytes` (16 KiB) and fitting the schemas. A host
  shows examples to callers and never runs one.

What install and approval screens show (below) includes each tool, with
its access, its place, whether it writes and its scopes.

### Schemas

A tool's schemas are JSON Schema 2020-12, in the closed part `prx.Schema`
documents: types, enums and constants, bounds on numbers, strings, arrays
and objects, properties, `allOf`, `anyOf`, `oneOf`, `not`, `$defs`, and
`$ref` to a schema of the same document as a JSON pointer (`#/$defs/…`).
Every other keyword is refused, `$id`, `$anchor`, `$dynamicRef` and a
`$ref` to another document among them, so checking a value never fetches
anything; and so is `pattern`, whose regular expressions differ between
validators. `$schema`, where a schema has one, is
`https://json-schema.org/draft/2020-12/schema`, at the root alone. A
schema is at most `prx.MaxSchemaBytes` (64 KiB) and nests at most
`prx.MaxSchemaDepth` (32) deep. `format` is an annotation and constrains
nothing. A schema, an example, a call's input and its output that name
one key twice in an object are refused, and so is invalid UTF-8:
validators and decoders differ on which of two keys counts.

prx's check is bounded: it counts the work it does (each schema applied,
each property and name it looks at, each number it reads, each string it
measures and value it compares, by their size) and refuses a value as
not fitting once the work passes a bound that grows with the value's
size, so a few schemas applied once to each part of any value within
`prx.MaxOperationInput` fit. A check of a schema of 64 KiB against a
value of 1 MiB ends within about 150 ms of CPU, reading the value
included, and so does one whose branches fail: a branch that doesn't
fit is dropped without its error being written out, and an error names a
long key by its start and its length. A host that checks with its own validator MUST bound its work
as well, at install (the examples) and for every call.

A host MAY check values with its own validator of 2020-12 or with prx's
(`prx.ToolSchemas.CheckInput`, `CheckOutput`). prx's compares numbers
exactly; where a validator of floating-point numbers differs from it
(`multipleOf` of a decimal fraction, integers beyond 2^53), prx's is the
reference.

### Places

A tool runs at a place: a kind of the host's own records, such as `repo`,
`org`, `instance`, `pipeline` or `team`. prx checks a place's form alone
(lower-case words joined by underscores or hyphens). Each host lists in
its own plugin docs the kinds of place it offers tools at, and refuses at
install, saying so, a tool at a place it doesn't offer. Hosts use the same
name for the same place (`prx.PlaceRepo`, `prx.PlaceOrg`,
`prx.PlaceInstance`).

### A call

- A host offers each tool under the plugin's name, `<plugin>.<tool>`, in
  its API and MAY offer it as a command and an MCP tool.
- Before the plugin runs, in this order, a host MUST:
  1. resolve the place from the caller's request: a record of the tool's
     kind of place, refusing the call as `not_found` when there is none,
     or the tool is no tool of an installed plugin's;
  2. check the caller holds the tool's access at that place, refusing the
     call as `forbidden` otherwise;
  3. for a writing tool, check the caller's idempotency key (below),
     refusing the call as `invalid` without one or with one of another
     form;
  4. check the input is at most `prx.MaxOperationInput` (1 MiB) and fits
     the tool's input schema, refusing it as `invalid` otherwise.

  A call refused at any step never reaches the plugin.
- The call is `operation` (`prx.CallOperation`), a `prx.OperationCall`:
  the protocol, the tool, the input, the place with what the host tells
  the plugin of it (`props`, as a page's), the caller (`prx.Caller`, for
  words alone), and for a writing tool the caller's idempotency key. The
  plugin never sees a credential.
- The plugin's runtime checks the call again and answers `failed`, the
  host's failure, for a place of another kind than the tool's, a writing
  tool's call without a key, or input its schema refuses.

### The answer

- The answer is a `prx.OperationAnswer` of exactly one of: the output;
  host calls to make first (rounds, as a handler's: the tool runs again
  with the answers of every round so far in `host_answers`); or an error
  with its code (`invalid`, `not_found`, `conflict`, `failed`).
  `prx.OperationAnswer.Check` says whether an answer holds one. An answer
  with none, or more than one, is the plugin's failure: a host MUST answer
  it as `failed`.
- A host MUST read an error code no tool answers with as `failed`
  (`prx.OperationCodeOf`). A tool never answers `forbidden`: access is the
  host's.
- A host MUST check the output: at most `prx.MaxOperationOutput` (1 MiB),
  a JSON object, fitting the tool's output schema, or any JSON object for
  a tool without one. It MUST answer an output that fails the check as
  `failed`, logged for an admin, never as the tool's output.
- The codes reach the caller in the host's words: `forbidden` and
  `not_found` as the host's API says them, `invalid` as a request it
  can't take, `conflict` as one to retry after reading anew, `failed` as
  the host's or the plugin's failure.

### Writes

- A host MUST refuse every host call that writes from a tool that doesn't
  write (see "Writes and scopes"). The refusal reaches the tool as the
  host call's error.
- A writing tool's writes hold the scopes the tool names, among those an
  admin approved; a write of another scope is refused as any plugin's.
  The plugin's own records need no scope.
- A host MUST NOT offer the tools of a pin from an unreviewed change,
  such as a plugin pinned by a proposed change, in any form.
- A host MUST NOT run a writing tool for a caller acting with a
  credential handed to code from an unreviewed change, such as the token
  of a build of a proposed change: it refuses the call as `forbidden`.

### Idempotency

A writing tool takes an idempotency key, the caller's. A host MUST:

- refuse a writing tool's call without a key, or with one that isn't 1 to
  255 characters of visible ASCII (`prx.CheckIdempotencyKey`), as
  `invalid`;
- hold each key for one caller, plugin, tool and place: the same key from
  another caller, or for another plugin, tool or place, is another key;
- answer a key again with another input as `conflict`, without a call;
- answer a key whose call finished with the answer it gave (the output,
  the tool's error, or `failed` for an output that failed its check),
  kept, without a call, for at least 24 hours after it finished. A call
  refused before the plugin ran holds no key;
- answer a key whose call is still running as `conflict`, without a
  call.

A host marks a running key as held by the node running its call until
the call ends. The key is free again once the call's deadline has
passed, or once the host detects that node is gone; another node may
then take it. A host MAY do this with a lease no longer than the call's
deadline.

Each write a writing tool's call makes is idempotent under the call's
key. A host MUST:

- refuse a writing tool's write host call that has no `id`, as the host
  call's error: over the socket the runtime names an ask without one by
  what it asks, but a call on the command line gets no such name, and a
  write without an id can't be told from another;
- keep a record of each write host call it made, under a key of its own
  made of the call's key, held as the call's is (caller, plugin, tool,
  place and key), and the host call's `id`, with a digest: the SHA-256 of
  the host call as the host read it, a `prx.HostCall` encoded again with
  `encoding/json` (`json.Marshal`), not of the bytes the plugin sent, so
  the same write sent with its fields in another order or other spacing
  is the same write;
- keep each record for at least 24 hours after its write: a call that
  ended without an answer has no time it finished, so a record is kept
  from its write;
- answer a write asked again under that record's key with the same
  digest from the record, without writing again;
- refuse a write asked under that record's key with another digest, as
  the host call's error `conflict`: one id names one write, in one round,
  in one call or in a retry of it, so a call that asks one id for two
  writes has the second refused;
- make the write and its record commit together, in one transaction, or
  make the write through a target that takes the record's key itself and
  makes a write once per key, so no write is made without its record nor
  a record kept for a write not made.

A run that ends without an answer leaves the key free: one past its
deadline, one whose process ended, and one the plugin ended with an
`error` frame rather than `out` (a tool that crashed: the runtime ends
the call so) or, on the command line, a failing exit. A host keeps no
answer for such a key, `failed` included: a retry with the same key runs
the tool again, and the writes the first run made are answered from their
records, not made again, since the tool asks them under the same ids and
bodies.
A tool gives each write host call an id of its own that a retry asks
again (`plugin.ToolFunc`).

### Audit

A host MUST record every call of a tool, refused ones included: the
plugin and its pin, the tool, the place, the caller, the idempotency key
of a writing tool, the writes it made, and how it went (the code, and for
`failed` why). The record MUST NOT hold the input or the output in the
clear: at most their SHA-256 and size. A host that keeps an answer for a
key keeps it for that alone, and drops it with the key.

## Writes and scopes

- A render only reads. A host MUST refuse a host call that writes when it
  comes from a render, a `read`, a `notify` or anything other than an
  event's action that its page lists in `writes` (describe checks that
  `writes` names declared actions) or an `operation` of a tool that writes
  (`mcp.tools[].writes`, see "Operations"). The refusal reaches the plugin as the
  call's error; the plugin's runtime refuses such writes on its own side
  too.
- Beyond its own records, a plugin writes the host's data only with
  **scopes** its manifest asks for, each with why (the manifest's
  `writes`, typed by plugkit's manifest types, and listed in describe). A
  host MUST:
  - name the scope of every write its host calls and API make, from a
    catalog it publishes, and refuse to start with a write that names
    none;
  - have an admin approve or refuse each scope at install, keeping who,
    when and why on the install record, and refuse every write of a scope
    not approved;
  - on an upgrade, ask only for scopes never decided, and drop scopes the
    new pin no longer asks for;
  - check the scope against the install record read anew for every write,
    then make the write through its own API's path as the viewer, so its
    own access checks, interceptors and audit hold. A write from a page
    is never more than the viewer may do; `prx.Requires` gates the viewer,
    a scope gates the plugin.
- With nobody viewing (a server run), a write acts as the plugin itself
  in the space its process serves, holding only the operations of its
  approved scopes there and never the install's.
- Code from an unreviewed change, such as a plugin or a check pinned by a
  proposed change, MUST NOT hold a credential or a secret that writes. A
  pin from an unreviewed change has none of its tools offered, and no
  writing tool runs for a credential such code holds (see "Operations"). No
  plugin process holds a host credential at all: every write is a host
  call the host checks.

## Tree checks

Before a host keeps a tree it MUST check it, and refuse an answer whose
tree fails, keeping the page as it was:

- `prx.Validate`: the fixed vocabulary (`prx.Types`) only, every element
  with a key of its own, unique in the tree, links only to the host's own
  paths or to `https`, values that are keys, cells or plain scalars, and
  the bounds on depth and count;
- `described.CheckTree(tree)`: every plugin's own element is declared and
  set only with the props it declares;
- size: the tree is at most `prx.MaxTreeBytes` (1 MiB) as JSON;
- words: every key the tree names is in the words the plugin shipped (its
  locale files, sent with the first render). A host MUST resolve a key in
  the plugin's words alone, never in its own.

A refused tree is the plugin's failure: the event's answer is `failed`
and the host logs which check refused it.

## Page lifetime

- A host MUST keep each open page's cells (`State`), the reads it
  rendered from (`Data`, `DataErrors`) and its tree in its own memory
  alone, never in a store another node or a later process reads. It
  sends them back with every call.
- A host MUST drop a page 30 seconds after its last connection closed,
  and a page rendered but never connected 30 seconds after its render.
- A page asks to be rendered again from its state (`{"id": n, "again":
  true}`) every four minutes, and whenever its client asks, as when it
  shows again after a while hidden; it reads anew and refreshes signed
  links. A host MUST answer it with a `ui` call from the cells it holds,
  without the answers it holds, over every transport, socket-first
  included: the answer is a `patch` that carries the request's `id` and
  the next `seq`, with the ops that bring the page to the new render
  (none when nothing changed).
- Every patch, and every answer that carries ops, MUST carry a `seq`,
  one past the last the page got, over every transport, socket-first
  included. A client that sees a gap, a
  closed connection, or a host that doesn't hold its page MUST render the
  page from scratch. A host asked about a page it doesn't
  hold MUST render it from scratch for that viewer, never answer from
  another viewer's page.
- One call that changes a page runs at a time per page; the next waits.
- A host MUST stop a closed page's server runs and drop its watches.

## Event order

For every event a page sends, a host MUST, in this order, before the
plugin's `ui` call runs:

1. read the viewer's session, the pin and the page's access anew: a
   session gone ends the page with `signed_out`, a pin gone with `gone`,
   an access lost with `forbidden`, and the connection closes;
2. check the event's element is on the page as last rendered (its full
   key) and sends that action (`Props.On`), refusing it with `invalid`
   otherwise;
3. check the viewer holds the access the action needs (`Props.Server`,
   else the page's), refusing it with `forbidden` otherwise;
4. ask the `request` interceptors (see "Interceptors") about the event as
   `EVENT <plugin>/<page>/<action>`, refusing it with `forbidden` and
   their reason when one refuses.

Only then does the plugin run the event. A refusal says why, is logged,
and leaves the page's cells as they were. The plugin's own refusal
(`prx.Refuse`) reaches the page with the plugin's words (`problem`).

## Interceptors

An interceptor is a plugin the host asks at a fixed point, as a call with
a deadline, whose answer may refuse what is about to happen. Hosts use the
same names for the same points:

| Point | When | A refusal |
|---|---|---|
| `request` | a signed-in caller's API request or page event, after the host's own access check | refuses the request (`forbidden`, with the reason) |
| `admission` | before a worker or node takes a queued piece of work | holds the work back |
| `expansion` | before a run of work is expanded into its parts | ends the run, naming the plugin and its reason |
| `seal` | after a run of work ended and was recorded | nothing: it is told, once |

- A host that has such a point MUST use that name for it. A host without
  the point doesn't offer it, and a plugin asking for it is told so at
  install.
- describe lists the points a plugin intercepts; an admin approves them at
  install.
- Every call to an interceptor MUST have a deadline. An interceptor that
  can't be asked, or doesn't answer in time, refuses: a policy is never
  passed by because it was down.
- Requests to the host's own endpoints that manage plugins (disabling or
  uninstalling one, changing its approvals) MUST NOT be sent to
  `request` interceptors, so a broken interceptor can't keep anyone from
  removing it. Every other request is asked, an admin's included.
- Every refusal MUST be recorded with the plugin and its reason (see
  "Audit"). A host MAY keep an answer for up to 15 seconds.
- `seal` MUST be told of each run once, however soon the host forgets the
  run: the host records the call to make in the same transaction as the
  seal.

## Secrets

- A plugin's manifest declares the secrets it needs, each with why and
  whether it **writes** (can change anything outside), in plugkit's
  manifest types. An admin MUST approve each by name at install; a name
  not declared, or not approved, is never looked up.
- A host MUST hand the approved secrets to the process as files alone,
  one per secret, read-only, in the directory `PRX_SECRETS` names (or
  under `/run/prx/secrets` when it is unset); `plugin.Secrets` reads them
  in server code alone. A secret MUST NOT go into an environment
  variable, an argument, a URL, describe, a page, a tree or a log.
- A secret that writes MUST NOT reach code from an unreviewed change.
- A host MUST mask every secret value it handed a process in everything
  it logs or shows of that process (its output, its errors, its answers
  when logged): the value as it is, trimmed of surrounding white space,
  and in standard and URL-safe base64, padded or not. plugkit's `redact`
  masks the value and its standard padded base64 today; a host masks the
  other forms itself until it does.
- Resolving a secret, and failing to, is audited without the value.

## Egress

- A sandboxed process MUST have no network of its own. It reaches the
  approved hosts alone, through a proxy the host runs (`CONNECT
  host:port`) on a socket bound into the sandbox, which refuses the rest
  and says why.
- A manifest names hosts only (plugkit's manifest types): a name or
  `*.domain`, with a port where it isn't 443, never an address, which no
  reader of a manifest can tell apart. An admin approves them at install,
  and MAY approve more: another name, or a private address (below).
- A process in danger mode is offered the proxy, and nothing keeps it to
  it: an admin turning danger mode on is told so.

## Private addresses

An admin MAY approve a private address for a plugin, with its port. A
host MUST:

- take only an address in a private range, 10.0.0.0/8, 172.16.0.0/12,
  192.168.0.0/16 or fc00::/7, in canonical form, with a port;
- refuse, saying why, a public, loopback, link-local, unspecified or
  multicast address, a cloud's metadata address (169.254.169.254,
  fd00:ec2::254), an address without a port, with a zone, or written as
  IPv4 in IPv6;
- keep each address on the approval with who approved it and when, and
  audit each as an approval of its own, surviving later approvals by that
  record;
- let the process reach that address on that port alone, refusing its
  other ports.

## Builds

- A host MUST build a plugin that needs building (its WebAssembly for the
  browser, a native program from source) once per install and pin, as
  background work, never inside a request. Each node then fetches the
  build by its checksum and refuses bytes that don't match.
- The build MUST run `prx/lint`'s rules and refuse what they find.
- A build that needs private modules fetches them with a secret an admin
  approved for the install's builds. The host MUST NOT require them
  vendored into the plugin's source, and MUST NOT keep them where another
  install reads them.

## Audit and "why"

A host MUST record, each with who, when and why when one is given:

- an install, an upgrade and a removal, with the pin;
- each approval and refusal: of the plugin's own code in the browser, of
  each scope, each secret, each egress host and each private address
  (each its own entry);
- trust given and withdrawn, where the host offers trust;
- each danger mode change, the operator's switch included;
- each refused page event, refused host call and refused write, with the
  viewer, the plugin, the page and action or call, and why;
- each call of a plugin's tool, refused ones included, without its input
  or output (see "Operations");
- each interceptor's refusal, with its reason.

A host MUST answer a "why" query, in its UI and in its API or CLI, that
explains a plugin's state from these records: its pin, how its process
runs and since when, by whom, why; what it may reach (hosts, addresses)
and who approved each; its secrets by name, never by value; its scopes;
its trust; and, for a refused event or write, which check refused it.

## Routes and the bridge

- A plugin's own API is served under a path of the plugin's own on the
  host. The host MUST declare each route's access from describe, check
  the caller before the route reaches the plugin, and pass the caller's
  identity, never a token. A route's body is at most 1 MiB. A route's
  answer is served as data under a sandboxed policy, never as a page of
  the host's origin.
- A plugin's own code in the browser reaches the host only through
  `@sideways-works/prx/bridge` (its README has the API). The host's side
  is `serve(handlers, context, {frame, origin})`:
  - `call(route, body, signal)` proxies a route relative to the plugin's
    own routes, with the viewer's identity the host adds. The frame never
    holds a token, and reaches no route but its plugin's;
  - `navigate(href)` gets an address already checked: a path in the app
    or an http(s) address;
  - `subscribe`, `toast` and `confirm` are the host's own topics, toasts
    and dialogs; `emit` hears `height`, `shows`, `dirty` and `title`;
  - `bridges` are the host's named bridges (see "Named bridges").
- The frame's address names the host's origin as `#prx-host=<origin>`.
  The frame takes answers from that origin alone, and the host MUST
  answer its own frame's window alone, from origin `"null"` when the frame
  is sandboxed.
- The frame's policy MUST allow it no connection but its own UI origin
  (`connect-src`), which a host keeps as "The plugin's UI origin" says; it
  reaches the host through the bridge alone.

## Named bridges

A host MAY offer a plugin's own UI calls of its own beyond the plugin's
routes, each set under a name: a named bridge. Offering none is
conforming, and is what a host that names none does.

- The host lists each bridge it offers in `serve`'s (and `direct`'s)
  handlers, as `bridges: {<name>: (op, args, signal) => ...}`. A name is
  lower-case words joined by dashes, at most 64 characters, and a host
  offers one UI at most 32, none starting `prx-`, which prx keeps for
  names no host offers (`prx.CheckBridgeName`, `prx.CheckBridges`).
- The handshake declares them: the welcome carries `bridges`, the names
  offered. The handshake's version stays 1, so a frame and a host of any
  version still meet; a welcome without `bridges`, an older host's,
  offers none.
- The UI calls `host.bridge(name).call(op, args)`. A call of a bridge the
  handshake didn't declare rejects in the frame with code `unoffered`
  and is never sent; one that comes over the port all the same is
  answered `unoffered` before any handler runs. `host.bridges()` names
  those offered. A call's name (`op`) is lower-case words joined by dots,
  dashes or underscores, at most 64 characters (`prx.CheckBridgeCall`);
  `args` is the UI's own, which the host checks as it checks any input.
- A bridge's call is the host's own, as a host call is, and the host
  MUST treat it as it treats a request of the viewer's that names the
  plugin:
  - it MUST check, on every call, that the plugin was granted what the
    call needs (the capabilities and accesses its describe declared and
    an admin granted), and that the viewer may make it, in the host's own
    request context;
  - a bridge MUST NOT widen what the plugin declared or was granted: the
    call does no more than both the plugin and the viewer may, whatever
    the bridge's name or the handler's own rights;
  - it MUST NOT hand the UI a token or any credential, as for `call`;
  - a refusal is a `BridgeError` with code `refused` (`prx.BridgeRefused`)
    and words the viewer can act on; a failure is `failed`. A handler
    MUST throw `BridgeError` with words meant for the viewer and MUST NOT
    let an internal error's message through: anything else it throws
    reaches the UI, the plugin's own code, as `failed` with its message.
- A host MAY offer every UI the same bridges, or fewer to an untrusted
  plugin. Offering a bridge grants nothing: every call is checked as
  above.
- A host documents its bridges, their calls, what each takes and answers,
  and what each needs, where it documents its host calls; prx names none.

## Page error codes

Every refusal of an event and every end of a page names one of five
codes, the same over every transport:

| Code | Means |
|---|---|
| `signed_out` | the viewer isn't signed in, or no longer is |
| `forbidden` | the viewer lacks the access the page or action needs, or an interceptor refused |
| `gone` | the page, its plugin or its pin is no longer there |
| `invalid` | the host couldn't read what the page sent, or the event's element or action isn't on the page |
| `failed` | anything else: the plugin or the host failed |

- A host MUST send one of these codes, and no other, with each refusal
  and end. A client reads a code it doesn't know as `failed`.
- A page shows the code in its reader's language; a host's own words, when
  it sends some, are for a log.
- A request-first host closes a page's socket with 4401 (`signed_out`),
  4403 (`forbidden`) or 4404 (`gone`); a socket-first host sends
  `{"type": "error", "code": …}` and then closes. Either carries `seq`
  on its patches (see "Page lifetime"). The plugin's own
  refusal is not an error: it carries the plugin's words.

## What install and approval screens show

Before an admin installs or approves a plugin, the host MUST show, in the
admin's language:

- its name, version, source and pin (the checksum);
- what it adds: its pages and where they mount, its routes, its
  interceptors, its tools (each with its access, its place, whether it
  writes and its scopes) where the host offers operations, and the
  accesses it declares with their default roles;
- each egress host and private address it asks for;
- each secret it asks for, with why and whether it writes;
- each write scope it asks for, with why;
- whether it ships its own code in the browser (a bundle, elements, a
  module). When it does, the host MUST say the code draws in a framed box
  and needs approval, and SHOULD show the bundle scan (`prx/lint/bundlescan`)
  as advice: which browser APIs the code uses (network, storage, cookies,
  code from strings, dynamic imports, messages outside the bridge,
  service workers). The scan is advice, never a verdict: code can hide
  what it uses, and a clean scan proves nothing;
- that its process runs sandboxed. Danger mode is never offered at
  install.

The approval of own code says the plugin may draw its own pixels in a box
on the host's pages. The trust step, where a host offers it, says the
plugin's code then runs as each viewer, with their access. The danger
mode dialog names the plugin and its source and says what the process
can then reach.

## Roles

A plugin's manifest declares its permissions, each with the lowest role
that holds it by default:

```yaml
permissions:
  - {name: reports:read, description: Read the reports, default: viewer}
  - {name: reports:board, description: Show the reports on a wall board, default: display}
```

prx gives a role's name no meaning. The host passes its own roles to
`plugmanifest.Read`: `Order`, the roles it grants, lowest first, and `As`,
the other names it takes, each mapped to one of its roles or to none.
A default in neither is refused:

```go
var roles = plugmanifest.Roles{
	Order: []string{"viewer", "developer", "maintainer", "admin"},
	As:    map[string]string{"display": ""},
}

v, err := plugmanifest.Read(m.Kind, m.Extra, roles)
```

`roles.Holds(role, permission)` says whether a role holds a permission by
default: the default is that role or one below it. A default mapped to
none is held by no role. `plugmanifest.Extensions` checks a default's form
alone (lower-case words joined by dashes), so a plugin's own release
checks pass without knowing where it will run.

A plugin written for another host may name a role this host doesn't
grant, such as `display` above: a token kind for wall boards that reads
only the boards it names, not a person's role. A host without such a
token maps the name to none, so no one holds it by default and an admin
grants it by hand, or maps it to its own board token.

## Sources

An effect watches a `prx.Source`: a kind the host offers and what it
names. The host holds the subscription while the page is open, checks it
as the viewer, refusing and logging what the viewer may not see, and
sends the changes in a `notify` call. Which kinds exist is up to the
host. Its client package makes the sources, so a plugin never spells a
kind by hand.

## The browser

`@sideways-works/prx`, in `js/`, is the browser's side of this contract,
and imports no UI library: the page socket (`PageClient`), the patch
applier, the worker and its bootstrap (`worker.js`), and a renderer
(`mount`) that draws each element kind through an adapter of the host's
look (`setAdapter({components, tokens, theme})`), plain HTML where the
adapter has none. Its README lists the routes the host serves for it: a
page's first render, its events, and its socket. The rest of this section
is what it does, for a host that writes its own.

A field's `input` names its kind: text when empty, `number`, `multiline`,
`markdown` or `search`. A host SHOULD draw a `markdown` field with its own
markdown input, an editor with its preview, or else as a `multiline`
field; either way the form sends the Markdown text as the field's value.

A plugin's WebAssembly build runs in a worker with no network. The host
loads it with Go's `wasm_exec.js` and:

- MUST serve the worker's script from its own origin with the policy
  `default-src 'none'; script-src 'self' 'wasm-unsafe-eval'`;
- defines `prxPush(pageID, json)` before it starts the program: a page's
  own changes arrive there;
- defines `prxReady()`, which the program calls once it can take calls;
- calls `prxPlugin.call(json)` with a `prx.WorkerIn` and the page's id
  (`page_id`), and gets a `prx.WorkerOut` back.

The worker starts from the server's first render (`start`) and takes the
page over once its tree matches the server's. Tabs, filters and paging
then answer in the browser. A read the worker lacks comes back in
`needs`, and the host answers it with a `read` call, checked against the
read's access and run read-only. An event that needs the server comes
back in `send`, and the host sends it to the plugin's process as a `ui`
call, through "Event order".

## A plugin's own UI: the frame

Every frame a host mounts a plugin's own code in (a bundle, an element, a
module) MUST be:

- sandboxed with `allow-scripts` alone: no `allow-same-origin`, no top
  navigation, no forms, no modals, no popups that escape it;
- on the plugin's UI origin (below), never the host's;
- under `prx.FramePolicyFor(<that origin>, <the host's origins>)`, with no
  inline script or style: the code styles itself with constructed style
  sheets or the CSSOM;
- holding no token, reaching the host through the bridge alone;
- drawn inside the host's border with the plugin's name (see "Two axes of
  trust").

## The plugin's UI origin

The frame reaches its own UI origin (`connect-src`) and nothing else, so
that origin MUST be safe to reach. A host MUST keep it so:

- one origin per plugin pin, never shared with another plugin, another
  pin of the same plugin, the host or anything else: a host name of its
  own, with a label that starts the bundle's digest (32 hex digits or
  more), so an address on it can't reach another pin's files;
- it serves only the pinned bundle's listed files and module, each from
  the verified release's bytes, by checksum, and the frame document;
- `GET` and `HEAD` alone: every other method is refused (405), and
  nothing on it changes state;
- no cookies, no credentials: it sets no cookie and reads none, answers no
  `Access-Control-Allow-Credentials`, and takes no `Authorization`;
- no redirects: a path it doesn't serve answers 404, never a 3xx;
- no plugin routes and no proxying: a plugin's routes are on the host's
  own origin, reached through the bridge alone, and the UI origin forwards
  nothing anywhere.

## Embedded elements

`prx.Embed(element, label, data)` draws one of the plugin's own custom
elements. The script that defines them is a file of the plugin's release,
which the plugin names with `plugin.Module("web/graph.js")` and describe
says as `ui.module`. describe never carries a script's source, and the
plugin's manifest ships the file (`files`, `include` or `assets`).

The host:

- MUST check the path with `prx.CheckModule(release, path)` against the
  release it pinned and verified by checksum, as it unpacked it: a
  relative path inside the release, with no `.` or `..` element, ending
  in `.js` or `.mjs`, a regular file reached through no symbolic link. A
  plugin whose module fails it is refused at install. Pass the unpacked
  release as an `fs.ReadLinkFS`, such as `os.DirFS`: on another file
  system the check can't see links.
- MUST serve that one file, on the plugin's UI origin, and no other file
  of the release, as
  `text/javascript` with `X-Content-Type-Options: nosniff`, from the
  pinned release's bytes, never from describe or the plugin's process.
  The module is one bundled file: its imports are not served.
- loads it into a frame as above. Such a frame's origin is opaque, so a
  `<script type="module">` fetches the module in CORS mode: the host
  answers it with `Access-Control-Allow-Origin: *` (the file is no secret:
  the frame may load it), or loads it as a classic `<script src>`, which
  needs none. A module script without the header fails without a word.
- hands `data` to the element as its `data` attribute, drawing it anew
  with each `data`. Only where the host offers trust and
  `trust.Place(plugmanifest.OwnModule)` places the plugin in the page does
  the host mount the element in the page instead, and pass its
  `prx-change` events to the action the node names.

## A plugin's own UI: the bundle

A plugin ships its own UI, such as an editor with its chunks, a worker
and WebAssembly, as a bundle its manifest lists:

```yaml
ui:
  bundle:
    entry: web/main.js
    files:
      - {path: web/main.js, sha256: 9f86d0…}
      - {path: web/chunk-3a1f.js, sha256: …}
      - {path: web/worker.js, sha256: …}
      - {path: web/locales/en.json, sha256: …}
```

Each path is relative and inside the release, with no `.` or `..`
element; the entry is a script among the files. The files go into the
plugin's zip. A `locales/<lang>.json` beside the entry ships the UI's
words in that language, and describe lists the languages
(`ui.bundle.languages`).

At install the host MUST:

- read the bundle with `plugmanifest.Read` (`Values.UI.Bundle`) and
  check it against the release it unpacked and verified by checksum with
  `plugmanifest.CheckBundle(release, bundle)`: each listed file a regular
  file reached through no symbolic link, of its listed SHA-256. Pass the
  release as an `fs.ReadLinkFS`, such as `os.DirFS`;
- check that describe names the same bundle with
  `bundle.Agrees(describe's entry, describe's languages)`;
- refuse the plugin when either fails.

The host MUST serve the bundle:

- on the plugin's UI origin (see "The plugin's UI origin"), under an
  address of its digest (`bundle.Digest()`), such as
  `https://<the digest's first 32 hex digits>.plugins.example.com/` (a
  host name's label holds at most 63 characters, the digest 64). A new
  release is a new
  address, so every answer is `Cache-Control: public, max-age=31536000,
  immutable`;
- the listed files alone, from the verified release's bytes, each with the
  type of its extension and `X-Content-Type-Options: nosniff`. Every other
  path answers 404, the release's other files included;
- the frame document, `prx.FrameDocument(entry)`, at the bundle's root;
- every answer with the policy `prx.FramePolicyFor(<the UI's origin>,
  <the host's origins>)`: prx's `FramePolicy`, the UI's origin beside
  each `'self'`, and `frame-ancestors`. `FramePolicy` allows scripts,
  workers and fetches from the UI's own origin alone, WebAssembly
  compiled there, and workers from blobs, and nothing else. WebKit
  matches `'self'` in a sandboxed frame against the frame's opaque
  origin, so without the UI's origin named it refuses the UI's fetches
  and workers;
- every answer with `Access-Control-Allow-Origin: *`: a sandboxed frame's
  origin is opaque, so its module scripts, chunks and fetches load in CORS
  mode. The files are no secret.

The bundle is always framed (see "Two axes of trust"): a host MUST NOT
mount it in its page or on its page's origin, trusted or not.

## The plugin's own element in a page

`prx.Element(tag, label, fields)` is a node of a described page that holds
one of the plugin's own custom elements: the page owns the layout and the
data, the element its canvas (an editor, a graph). describe lists the
elements the plugin declares (`ui.elements: [{tag, props, events}]`).

- At install, a host MUST check `described.CheckElements(name)`: each
  tag in the plugin's namespace (`<name>-…`), never `piperun-*`, with
  props that are no DOM property. Before keeping a tree, `prx.Validate`
  and `described.CheckTree(tree)` (see "Tree checks").
- The element is an opaque leaf. The host never draws, diffs or touches
  its children or shadow root. A patch sets its changed fields as
  properties on the same instance, found by its key, or replaces or
  removes the whole node. Nothing around it may move it: a frame that
  moves loads again. The browser client's `mount` keeps to this.
- Its events (`prx-event` with `{name, value}`) go to the plugin as the
  node's action, with `values.event` the name and `value` its JSON. State
  goes up only that way, and comes down only as fields.
- It always runs in a frame on the bundle's origin, approved or not
  trusted: the frame document loads the entry, which calls
  `mountElement(connect())`, and new fields reach it as a new context
  (`framedElements` in `@sideways-works/prx/bridge`). Until its code is
  approved, the host draws a placeholder in its place.

## The plugin's own element at a mount point

An element can also be mounted by the host itself, like a page, at one of
its extension points: a file view's editor, a record's panel. The plugin
declares where and with what access:

```go
plugin.Elements(
	prx.DefineElement("acme-editor-file", "repo", "path", "readOnly").
		Needs("editor:read").
		Mount("file.editor", "", "Editor", map[string]string{"de": "Editor"}),
)
```

describe lists the mount in `ui.mounts` with `element` in place of `page`
(`{"point": "file.editor", "element": "acme-editor-file", "title":
"Editor", "props": ["path", "readOnly", "repo"]}`), its `props` the
element's own, and the element's `access` in `ui.elements`.

- At install, `described.CheckElements(name)` also checks each element's
  mount: an element it declares, with an access of the form
  `topic:action`, a point's name, a title, and the element's props.
- At a point, a host MUST mount the element only for a viewer who holds
  its access, and hand it the props the element declares that the point
  knows, dropping the others (`mount.Pass(known)`). Point props are
  strings named as in "Page context (props)"; a prop the point doesn't
  know, such as `readOnly` above, is the host's to set or leave out.
- It runs framed as in a page: the host calls `framedElements({src,
  handlers, context})` with the point in `context.point` and the passed
  props in `context.props`, and mounts `(tag, fields, send)` with the same
  props as its fields. New props at the same point are set on the same
  instance.

`examples/editor` is a whole plugin built this way, a CodeMirror editor
mounted at a file view's point; its README says what a host does for it.

## Conformance

A host MUST run `hosttest.Run` in its own tests, in CI, against its real
API, with the reference plugin installed as any plugin is, and, when it
answers `Operations` or `Rounds`, the tools plugin beside it (below). The
README lists the checks. A check that needs a method the host doesn't
answer (an optional part of `hosttest`: `Again`, `Approvals`, `Bridges`,
`Operations`, `Pins`, `Rounds`, `Session`, `UIRequests`) is skipped,
naming the MUST it covers and the method; a host that conforms answers
them all, `Operations` where it offers operations and `Bridges` where it
offers named bridges. A host whose bridges have a call that the writer may
make and the reader may not answers `Bridges.Forbidden`, and one with a
call that needs an access or capability beyond the two the kit grants
answers `Bridges.Ungranted`. A host whose bridges need what the reference
plugin doesn't describe answers `Bridges` for a plugin of its own for
tests, installed as any plugin, with the reference plugin's own UI and the
same two accesses, granted alike. A host with more than one path that runs
a plugin's own calls (over the socket and on the command line, or one per
kind of call) runs `Rounds` through each of them. The host approves the
reference plugin's own code and grants it no trust; `Approvals` looks at
the unapproved and the trusted plugin on its own.

The reference plugin (`hosttest.Name`, of kind `extension`) has the
pages, the elements and the UI of its own, and no tools. Its twin, the
tools plugin (`hosttest.ToolsName`, run as `hosttest.ToolsMain`), has the
kit's two tools and its own call (`hosttest.CallRounds`), and no pages,
mounts, UI of its own or release files. It is of kind `operation`
(`hosttest.ToolsKind`), so a host that offers tools on plugins of that
kind alone installs it; a host that offers tools on a plugin of any kind
installs it as it is, or, when it has no kind `operation`, as a kind of
its own that may have tools, such as `extension`
(`hosttest.ToolsOptionsOfKind`, run as `hosttest.ToolsMainOfKind`). A
host that answers `Operations` or `Rounds` installs the tools plugin
beside the reference plugin, as any plugin is, its manifest declaring the
same two permissions, which it grants to the kit's viewers as it grants
the reference plugin's. A host that offers operations offers the tools
plugin's two tools at `instance`; neither names a write scope, so the
plugin asks for none. The tools plugin, as the reference plugin, is for
tests alone.

These MUSTs are out of the kit's reach, so each host's own tests and
review keep them:

- the process sandbox, danger mode and the operator's switch: what a
  process can reach is the host's machine's, not its API's;
- served processes (deadlines, idle stop, restart back-off, keying by
  secrets): their effects are timings and memory, not answers;
- the 30-second drop and how often a page asks `again`: time, which a
  kit would have to wait out (`hosttest.Again` checks the answer);
- each distinct host call made once per `ui` call: the plugin sees the
  same answers whether the host asked once or twice;
- secrets as files, their masking, and a writing secret kept from
  unreviewed code: they are the process's environment and the host's
  logs;
- egress and private addresses: the network around the process;
- one UI origin per pin, never shared: the kit installs one pin with a
  UI of its own;
- builds: the host's background work;
- writes and scopes: every write call is the host's own, so the kit can't
  name one;
- interceptors, routes, audit records and the "why" query: their shapes
  are each host's own;
- of operations: the install checks of a plugin's tools (the kit installs
  one plugin with tools), the unreviewed-change rules, the order of a call's checks
  beyond what refusing it before the plugin runs shows, how long a key is
  kept, a key held while its call runs and freed when its node is gone,
  a write without an id refused (the kit's tools give each an id), how
  long a write's record is kept, a write's record
  refusing another body under its id (the kit names one write,
  `Operations.Write`, and so asks no other body), a write and its record
  committing together, a validator's bound on its work, and what a
  call's audit record holds;
- of named bridges: what each offers and what its calls need are the
  host's own, so the kit makes the calls the host names (`Bridges.Probe`,
  `Bridges.Forbidden`, `Bridges.Ungranted`), and prx's own tests check
  the frame's side; a host that keeps a decision per viewer across a
  grant's change is out of its reach;
- what install and approval screens show.
