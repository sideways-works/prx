// Package prx (patch-render-exchange) describes a plugin's UI in Go, for
// the host that runs the plugin to draw with its own components.
//
// A page is a [Component]: a function of its hooks that answers its tree.
// The app's root answers its pages ([Pages], [Page]); a plugin's main hands
// it to plugin.Init, which reads describe off it.
//
//	func counter(c *prx.Ctx) prx.Node {
//		count := prx.UseState(c, 0)
//		save := prx.UseServer(c, func(ctx context.Context) error {
//			return store.From(ctx).Put(ctx, "count", count.Get())
//		}, prx.Requires("counter:write"))
//
//		return prx.Stack(
//			prx.Heading(prx.T("counter.title")),
//			prx.Text(count), // follows the state: a change patches it alone
//			prx.Button(prx.T("counter.add"), prx.OnClick(func() { count.Set(count.Get() + 1) })).Keyed("add"),
//			prx.Button(prx.T("counter.save"), prx.OnClick(save)).Keyed("save"),
//		)
//	}
//
// Here store stands for a host's client package: server code reads and
// writes the host's data through it, and it asks the host through
// [Transport].
//
// Events are closures ([OnClick], [OnChange], [OnSubmit], [OnPage],
// [OnClose]) that run where the component runs. Server work runs in the
// plugin's process alone:
//   - [UseServer] with fn(ctx) is a source: it may hold external
//     connections ([UseDependency]); what it sets reaches every page
//     showing it as state;
//   - [UseServer] with fn(ctx) error is a server function to call or hand
//     to an element, checked against what it [Requires];
//   - a function whose body starts with // prx:use-server is a server
//     function that answers a [Future]: in the browser, a call to the
//     plugin's process, pending until it answers.
//
// The other hooks: [UseState], a cell of the page's state, which formats
// itself; [UseEffect], which runs where the component runs, with a
// context that ends with the page, on the server once when it mounts and
// again for the changes its watches ([Watch]) saw; [UseDeferred], a value
// behind by a moment while it changes. [Suspense] and [Skeleton] hold the
// room of what comes on a first load; any later change keeps what shows,
// the parts depending on it marked stale, until it is ready.
//
// Hooks are named by the component's place ([Mount]) and their order, so a
// component calls the same hooks in the same order on every render; a
// render whose hooks changed fails.
//
// The same components run in two places. In the plugin's server process,
// the [Runtime] answers each call from the cells and reads the host
// keeps for the page: a render, an event, an effect's run, a read, or a
// server run that lasts as long as the page. Compiled to WebAssembly, they
// run in the browser's worker ([StartPage]), which takes over from the
// server's first render with the same tree, renders tabs, filters and
// paging locally, asks the server what its server functions answer, and
// sends it the events that reach server code.
//
// The elements are a fixed set that the host maps to its own: layout
// ([Stack], [Row], [Grid], [Section], [Heading], [Text]), [Link], [Button],
// forms ([Form], [Field], [Select], [Checkbox], [Submit]), tables and lists
// with paging ([Table], [TableRow], [List], [Item]), [Status] chips,
// time-series [Chart]s, [Empty] and [Loading] states, [Dialog]s, [Tabs],
// [Image]s, [Download]s and plugins' [Logo]s. There is no raw HTML, no
// script and no style: the host gives every page its theme, phone layout,
// right-to-left reading and accessibility.
//
// Words are the extension's translation keys ([T]), which it ships in
// en.json, de.json, fr.json and he.json, or plain values ([Plain]).
package prx
