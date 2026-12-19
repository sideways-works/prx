# Writing pages

A page is a component: a function of its hooks that answers a tree of
elements. The README has a worked example; this guide covers the rest.

## Hooks

Hooks are named by the component's place and their order, so a component
calls the same hooks in the same order every time; one whose hooks changed
fails, naming the component. `prx.Mount(c, key, child)` puts a child
component under `key`, with hooks of its own.

| Hook | What it is | Where it runs |
|---|---|---|
| `prx.UseState(c, init)` | a cell of the page's state; it formats itself (`fmt`, `%v`, `%03d`), and an element given the state itself (`prx.Text(n)`) follows it, so a change patches that value alone | wherever the component runs |
| `prx.UseDeferred(c, value)` | the value, behind by a moment while it changes | the browser |
| `prx.UseEffect(c, fn)` | runs once the component is on the page, with a context that ends with the page; `prx.Watch(ctx, source)` ranges over the host's changes | on the server once when it mounts and again for each batch of changes; in the browser for as long as the component |
| `prx.UseServer(c, func(ctx))` | your process's own sources: databases, external APIs, queues; what it sets reaches the page as state | your process alone, never the browser |
| `prx.UseServer(c, func(ctx) error, prx.Requires(access))` | a server function the component makes: call it (`fn.Call()`) or hand it to an element; `fn.Pending()` says it is on its way | your process alone, after the host checked the access |
| `prx.UseDependency[T](ctx)` | a dependency `plugin.Provide` gives, a host's client among them | server code alone |

Every cell goes to the page and back, so keep secrets out of the state,
and never trust a cell for access: a server function checks what it does.

## Where a page mounts, and its props

A page mounts at the host's extension points, and the point tells it which
record it is about through props. A page declares the props it takes;
the host passes those and no other:

```go
prx.Page("flaky", "flaky:read", flaky).
	Takes("repo", "build").
	Mount("build.tab", "", "Flaky tests", nil)

func flaky(c *prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Text(prx.Plain(c.Prop("build")))
}
```

A page with no `Takes` gets no props. When the address changes, the page
draws anew from the new props, its state starting over. Each host lists
its points and the props each passes; [hosting.md](hosting.md#page-context-props)
has the convention.

## Events are closures

An element takes what it does when it is used: a closure, which runs
wherever the component runs, or a server function.

| Handler | Elements | Gets |
|---|---|---|
| `prx.OnClick(fn)` | a button, a row's check, a data table's select-all box | nothing; `fn` is `func()`, `func() error` or a server function |
| `prx.OnChange(fn)` | tabs, segments (`.OnPress`), a check | the chosen tab's key, the pressed choice, the check's value |
| `prx.OnSubmit(fn)` | a form, filters | the controls' values by name (`prx.Values`, with `.Bool(name)` for a checkbox); or a server function |
| `prx.OnPage(fn)` | a table's or a list's pager (`.Paged`) | the new page, from 1 |
| `prx.OnClose(fn)` | a dialog | nothing |

A closure that answers an error keeps the state as it was and shows its
words: `prx.Refuse(prx.T("why"))`. A closure that calls a server function
runs whole on the server when it runs in the browser: the browser sends
the event, and your process runs the closure, the server function with
it. Give the closure what it needs as its own variables; the element's
key and the handler's place name it in both runtimes, so nothing about it
travels but the event.

```go
prx.Form(prx.OnSubmit(func(v prx.Values) error {
	why.Set(v["why"]) // the server function reads it
	return remove.Call()
}), prx.Field("why", prx.T("why")).Required(), prx.Submit(prx.T("remove")))
```

## Server code

Server code runs in your process alone: a `UseServer` body, a server
function, a `plugin.Provide` constructor and what only those call. The
browser's build holds none of it.

### Server functions

A function whose body starts with `// prx:use-server` is a server
function, `// prx:use-server requires=<access>` one that needs an
access beyond the page's own. It must:

- take a `context.Context` first;
- answer `prx.Future[T]`;
- take arguments and answer a `T` that JSON carries: no funcs, chans or
  interface values (`any` and `error` among them);
- be a plain function, or a method of a type that holds nothing.

Anything else fails the build, naming the file and the line. A component
calls one with its `*prx.Ctx`, which is a context:

```go
rows := server.ListOrders(c, tab.Get(), shown)
switch {
case rows.Pending(): // in the browser, while the answer is on its way
case rows.Err() != nil:
default:
	show(rows.Value())
}
```

`prx.Resolve(v)`, `prx.Reject[T](err)` and `prx.Settle(v, err)` make a
future; `Await()` answers its value and error. In your process a server
function runs and its future is settled; the page keeps its answer, so the
browser's worker starts from the same. In the browser it asks your process
and is pending meanwhile: what depends on it shows stale and the rest
stays as it is. The host checks the person viewing holds what it
requires before your process runs it; a refusal is the future's error.
Your plugin's build wraps each server function so it checks what it
requires and registers it by name; in your own tests, a server function
is a plain call.

A server function the page calls as it draws only reads; one an event
calls may write. the host refuses a write from anywhere else.

### Server functions a component makes

`prx.UseServer(c, func(ctx context.Context) error {...}, prx.Requires(access))`
answers a server function made by the component, closing over its state.
Hand it to an element (`prx.OnClick(cancel)`) and the host checks the
access against the element before the event reaches your process; call it
from a closure (`cancel.Call()`) and the host is asked as it runs. In
the browser either goes to your process, once while it is on its way, and
`cancel.Pending()` says so meanwhile: hide or dim what it changes.
Whatever it sets reaches the page; what the page read before it wrote is
read anew.


## How to lay out the code

Lay it out as you would a React app: one Go package per folder, named
after the folder, and one component per file.

```
extension/<name>/
  main.go           plugin.Init(app.App, plugin.Provide...) and nothing else
  plugin.go         the embedded locales/, the version a release sets
  manifest.yaml  logo.svg  locales/  testdata/
  app/              the root component, the navigation, which page shows
  pages/<page>/     a page and the components only it uses
    <tab>/          a tab with several components of its own
  components/<group>/
                    components two or more pages share, grouped by what
                    they show: build/, version/, table/
  hooks/            custom hooks, one per file: UseSelection, UseBrowse
  server/           server functions and reads through a host's client
  lib/              plain helpers: formatting, sizes, paths, words
```

Imports flow one way: `app` imports pages, pages import components,
components import hooks, hooks import `server`, and `server` imports
`lib`. Nothing imports a page but `app`, and `lib` imports nothing of the
extension. Go refuses a cycle, so once you keep the direction the
compiler keeps it with you.

- **One component per file**, named after it, and exported when another
  package uses it. The package says the rest: the versions tab is
  `versions.Tab` in `pages/pack/versions/versions_tab.go`, a page
  `version.Page` in `pages/version/version_page.go`. A component is a
  function that takes `*prx.Ctx` or its props and answers a `prx.Node`.
- **A component moves to `components/`** only once a second page uses
  it. Until then it stays in its page's folder.
- **Small components, composed.** A page is a tree of them; a component
  that grows past one screen splits into children.
- **Hooks first.** A component calls its hooks at the top, in the same
  order every time, and builds its tree after them. A hook that holds a
  page's state (where it is, what it read, what its events do) lives in
  `hooks/`, so every page under it can take it.
- **Server code in `server/`.** Server functions may live in any package,
  a page's own too, but their names are the extension's: two `Count`
  server functions in two packages fail the build. What only server code
  uses may be exported from `server/` and use a host's client, the
  secrets or a database: a `plugin.Provide` constructor, the type it
  builds, a helper the server functions share. The rules then check the
  packages that import it, and refuse client code there that calls it.
- **Helpers in `lib/`**, small and tested on their own. A helper that
  needs a type of `server/` lives beside that type.
- **`main.go` holds `plugin.Init` alone.** The embedded `locales/` and the
  `version` a release sets with `-X main.version` stay in the root
  package, in a second file.
- **Tests sit next to what they test.** The ones that cover the whole
  extension, its parity, the rules and the kit's, stay at the root.
- **A folder of one file** is fine for `hooks/` and `server/`; avoid it
  elsewhere.

The reference plugin of the conformance kit, under `hosttest`, is a small
example of a plugin in one package.


## Changes never flash

There is nothing to write for this. Whenever state changes or a server
function's answer is on its way, the control that was used moves at once
and only what depends on the change waits, dimmed, until the new content
swaps in at one go. prx knows what each part of your page uses, so it
never needs a hint from you. A skeleton shows only on a first load, when
there is nothing to show yet.

In the browser, the first page of each tab's data is fetched as the page
loads (at most 50 calls and 256 KiB a tab), so most switches need no
request at all. `Prefetch(calls, bytes)` on a page changes that bound.

## Where it runs

The host keeps each open page's cells and the answers it showed in its
memory, and your program stays stateless between calls. A page whose
host went away connects again and starts over, so keep in the state
only what the page can lose.

The host keeps your program running, so a click costs no process
start: it runs `<program> serve <socket>` and sends calls over the
socket, many at once, each in a goroutine of its own. A host may share one
process between pages, so keep nothing in globals or in `/tmp` between
calls except what `plugin.Provide` builds. The host decides when the
process stops (unused for a while, a new pin, a call past its time); the
next call starts another, and what it built is closed, the last first.
Where it runs, its network and its secrets are the host's to say.

In the browser, once your plugin's WebAssembly has loaded (cached by its
checksum), the worker takes the page over when its first tree is the
server's, byte for byte, from the same cells and answers; until then
every click goes to your process. Tabs, filters, sorting and paging then
answer in the browser without the network; a server function's call goes
to the host, which checks it and asks your process. Nothing in between
ever shows: while an answer is on its way the old content stays, what is
about to change dimmed, and a skeleton shows only on a first load, fading
in after 150 ms.


## Dependencies

`plugin.Provide[T](constructor)` provides a type, a pointer or an
interface, keyed by that type. A constructor names what it needs by its
parameters: other provided types, `context.Context`, `plugin.Secrets` and
`*myhost.Client`. `plugin.Init` checks the whole graph when your program
starts, without building anything: a type nothing provides, one provided
twice and a cycle each fail there, naming the types. Each is built the
first time server code asks for it, once per process, shared by every
page; an `io.Closer` is closed, the last built first, when the process
ends. `plugin.NewKit` takes the same options in your tests, so a test
provides its own fakes. A kit runs your source as it is, no build having
wrapped its server functions, so a server function a page calls is a
plain call there, and what it asks of `prx.UseDependency` is served.


## Words

Text is a translation key (`prx.T("count", "count", count)`, a state given as an argument followed as the text is) or a
plain value (`prx.Plain("v1.2.0")`). Ship `en.json`, `de.json`, `fr.json`
and `he.json` at the root of `Locales`, in i18next's format: nested keys,
`{{name}}` placeholders, and plurals by suffix. French needs `_one`,
`_many` and `_other`; Hebrew `_one`, `_two` and `_other`; English and
German `_one` and `_other`. An argument named `count` picks the plural.
`prx.CheckLocales(words)` checks that every language has English's keys;
call it from your tests. Right to left, number formats and the phone
layout come from the host.

## Elements

There is no raw HTML, no script and no style: only these.

| Element | Go | Draws as |
|---|---|---|
| stack | `prx.Stack(children...)` | children one under the other |
| row | `prx.Row(children...)` | side by side, wrapping on a phone |
| grid | `prx.Grid(cols, children...)` | columns on a wide screen, one on a phone |
| section | `prx.Section(title, children...)` | a titled panel |
| heading | `prx.Heading(text)`, `prx.Subheading(text)` | a heading under the page's title |
| text | `prx.Text(text)`, `.Muted()`, `.Strong()`, `.Mono()` | a paragraph |
| link | `prx.Link(text, href)` | a path in the host, or an `https` address in a new tab |
| button | `prx.Button(text, prx.OnClick(fn))`, `.Primary()`, `.Danger()` | a button |
| form | `prx.Form(prx.OnSubmit(fn), children...)` | its controls' values by name, when sent |
| field | `prx.Field(name, label)`, `.Number()`, `.Multiline()`, `.Markdown()`, `.Required()`, `.WithHint(v)`, `.WithValue(v)` | a labelled input; `.Markdown()` draws the host's markdown input, an editor with its preview, and the form gets the Markdown text |
| select | `prx.Select(name, label, prx.Choice(value, label)...)` | a labelled choice |
| checkbox | `prx.Checkbox(name, label)` | a box; the form gets `"true"` or `"false"` |
| submit | `prx.Submit(text)` | the button that sends its form |
| table | `prx.Table(columns, rows...)`, `.Paged(page, pages, prx.OnPage(fn))` | a table, cards on a phone, with a pager |
| table row | `prx.TableRow(cells...)` | one row, an element per column |
| status | `prx.Status(status, text)` | a chip in a build's state (`passed`, `failed`, `running`, `waiting`, …) |
| chart | `prx.Chart(title, unit, prx.Series{...})` | a time series, the lines after the first dashed, its axis in days when it spans more than one; `unit` is `count`, `percent`, `bytes` or `seconds` |
| bars | `prx.Bars(label, unit, legend, marked, prx.Bar(label, note, start, prx.Part{Kind, Value}...)...)`, `.To(href)`, `.Current()` | bars on one scale, a row each, from each bar's start: how long things took and when. Parts `run`, `wait` and `lost` each have a pattern of their own; a marked bar (`.Current()`) is drawn strong with a sign the legend names; each row reads out its label and note |
| empty | `prx.Empty(text)`, `.WithHint(v)` | there is nothing to show |
| loading | `prx.Loading(text)` | something is on its way |
| dialog | `prx.Dialog(title, open, prx.OnClose(fn), children...)` | a modal while `open` is true |
| tabs | `prx.Tabs(selected, prx.OnChange(fn), prx.Tab(key, label, children...)...)` | tabs; choosing one gives its key |
| list | `prx.List(items...)`, `.Paged(page, pages, prx.OnPage(fn))` | entries one under the other, a line between them, with a pager |
| item | `prx.Item(children...)` | one entry of a list, side by side; a stack in it is its name and details, the first text its name |
| image | `prx.Image(alt, src)` | a thumbnail of a picture at a path in the host or an `https` address, opening it |
| download | `prx.Download(text, href)`, `.Muted()`, `.WithHint(v)` | a link that saves what it points at, drawn as a button |
| logo | `prx.Logo(plugin)`, `.Sized(rem)` | an installed plugin's logo, as its repository shows it |

For pages that browse what a plugin holds, such as the Artifacts page,
these lay a page out the way the host's own are:

| Element | Go | Draws as |
|---|---|---|
| shell | `prx.Shell(title, nav, content...)` | the title and a side tab beside the content; on a phone, the title over a row of chips |
| side tab | `prx.SideNav(label, ...)`, `prx.NavGroup(title, items...)`, `prx.NavItem(text, href, icon)`, `.Counted(v)`, `.Shortly(v)`, `.Current()` | items and groups of items, each with a glyph, a logo or a state's mark (`prx.Status`) and a number |
| chips | `prx.Chips(label, items...)` | navigation items side by side as boxes, as a store's images and charts |
| title | `prx.Title(text, note)`, `.Counted(v)`, `.Lesser()` | a heading with a number, and a note at the line's end |
| tiles | `prx.Tiles(label, prx.Tile(label, value, note)...)` | figures side by side, two on a phone |
| filters | `prx.Filters(prx.OnSubmit(fn), label, summary, grid, bar)`, `.Narrow()` | a form sent as soon as a control changes; on a phone all but the search wait behind one button |
| segments | `prx.Segments(name, label, value, choices...)`, `.OnPress(prx.OnChange(fn))` | joined buttons, one pressed |
| data table | `prx.Data(label, heads, rows...)`, `prx.Col`, `prx.EndCol`, `prx.QuietCol`, `.Selecting(prx.OnClick(fn), all)`, `.Paged(...)` | a table whose rows show as their cards on a phone, with a column of boxes when selecting |
| data row | `prx.DataRow(cells...)`, `.WithCard(prx.Card(head, lines...))`, `.Dim()` | one row; its card is how a phone shows it |
| check | `prx.Check(prx.OnClick(fn), value, label)`, `.Current()`, `.Disabled()` | a row's box |
| name | `prx.Name(href, logo, name, detail)` | a row's logo, name and what it is, as a link |
| tag | `prx.Tag(text)`, `.Strong()` | a version's tag in a small box |
| spark | `prx.Spark(label, values...)` | a small line of recent values, oldest first, the highest at the top; the label says what it shows, for a screen reader |
| command | `prx.Command(label, prx.Choice(command, label)...)` | a command to copy; several choices switch between them, as by tag or by digest |
| file | `prx.File(path, prx.Choice(content, label)...)` | a file's path above what it holds, to copy; its choices switch between forms, such as the content and a command that writes it |
| copy | `prx.Copy(value, label)` | a button that copies `value` |
| crumbs | `prx.Crumbs(links...)` | the way to the page shown |
| header | `prx.Header(logo, title, about, aside, extras...)` | a page's logo, title and a line about it, a command beside |
| facts | `prx.Facts(label, prx.Fact(label, value...)...)`, `.Side()`, `.Pairs()` | labelled values: a strip of boxes, a column, or labels beside values |
| panel | `prx.Panel(title, children...)`, `.Strong()`, `.Beside(note)`, `.Framed()` | a box; beside sets its title next to the content, framed reads it out as a notice |
| split | `prx.Split(main, side)`, `.Wide()` | main and side next to each other on a wide screen |
| markdown | `prx.Markdown(label, text)` | a README, rendered as GitHub renders it: see [Markdown](../reference/markdown.md); without a label, words of the page with no frame, inline in a `prx.Para` |
| radios | `prx.Radios(name, legend, value, prx.Explained(value, label, hint)...)` | choices in boxes, each explained |
| callout | `prx.Callout(children...)` | a line set off by a bar |
| pills | `prx.Pills(links...)` | links side by side in boxes |
| para | `prx.Para(children...)` | words, links, tags and chips flowing as one line |
| glyph | `prx.Glyph(name)`, `.Sized(rem)` | one of the host's glyphs, from `prx.Icons` |
| meter | `prx.Meter(label, fill, of)` | a share of a whole as a bar filled to `fill` of `of`; `label` reads it out |
| embed | `prx.Embed(element, label, data)`, `.OnPress(prx.OnChange(fn))` | one of your module's own [elements](hosting.md#embedded-elements) (the script your release ships, named with `plugin.Module(path)`), handed `data` as its `data` attribute: what a description can't draw, such as a graph to pan and zoom; trusted, it mounts in the page, keeps what it holds as `data` changes, and sends `fn` the detail of each `prx-change` event it dispatches (bubbling, composed); else it draws in its sandbox, drawn anew with each `data`, and its events reach no one, so it can only show what `data` holds |

`.Look(looks...)` styles an element's words with words from `prx.Looks`
(`mono`, `muted`, `sm`, `strike`, `nowrap`, `tight`, `grow` and the rest),
and `.Spaced(space)` keeps room above it, from `prx.Spaces`.

`.Keyed(key)` gives an element a key of its own, unique among its
siblings. Give one to anything that moves, such as a table's rows, so a
patch moves it instead of drawing it anew. An element without one is
keyed by its place.
