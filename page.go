package prx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// PageDef is a page an app has: its name, the access it needs to open,
// its component, the actions its elements send that need more than the
// page's access or write, and where it mounts.
type PageDef struct {
	Name    string
	Access  string
	Comp    Component
	Actions []*ActionDef
	Mounts  []MountInfo
	// Props are the props the page takes from where it mounts ([PageDef.Takes]).
	Props []string
	// PrefetchReads and PrefetchBytes bound what the browser reads ahead
	// for each tab the page doesn't show; zero is the default.
	PrefetchReads int
	PrefetchBytes int

	shows func(ctx context.Context, props map[string]string) Future[bool]
}

// What the browser reads ahead for a hidden tab by default: what its first
// view needs, up to PrefetchReads reads or PrefetchBytes of answers,
// whichever comes first. The rest is read when it shows.
const (
	PrefetchReads = 50
	PrefetchBytes = 256 << 10
)

// Prefetch sets how much the browser reads ahead for each hidden tab.
func (p PageDef) Prefetch(reads, bytes int) PageDef {
	p.PrefetchReads, p.PrefetchBytes = reads, bytes

	return p
}

func (p PageDef) prefetch() (int, int) {
	reads, size := p.PrefetchReads, p.PrefetchBytes
	if reads <= 0 {
		reads = PrefetchReads
	}

	if size <= 0 {
		size = PrefetchBytes
	}

	return reads, size
}

// Page is a page of the app: name, the access it needs, its component and
// the actions it declares ([Action], [WriteAction]).
func Page(name, access string, comp Component, actions ...*ActionDef) PageDef {
	return PageDef{Name: name, Access: access, Comp: comp, Actions: actions}
}

// Mount places the page at one of the host's extension points, such as
// nav (a page of its own) or a tab of one of the host's records; the host
// names its points and the props each passes. Slot names a fixed slot,
// title the words its link or tab shows, titles the same by language
// where they differ. A mount takes the page's props ([PageDef.Takes]).
func (p PageDef) Mount(point, slot, title string, titles map[string]string) PageDef {
	p.Mounts = append(slices.Clone(p.Mounts), MountInfo{Point: point, Page: p.Name, Slot: slot, Title: title, Titles: titles})

	return p
}

// Takes declares the props the page takes from its mounts, such as the
// repository or the build it shows. The host passes these alone: a call
// that carries any other is refused. A name is lower-case letters, digits
// and underscores, starting with a letter, such as repo_id.
func (p PageDef) Takes(props ...string) PageDef {
	p.Props = append(slices.Clone(p.Props), props...)

	return p
}

// ErrProp is a prop a page doesn't take, or a name no prop may have.
var ErrProp = errors.New("prx: prop")

var propRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// CheckProps says which of props p doesn't take, or nil.
func (p PageDef) CheckProps(props map[string]string) error {
	var bad []string

	for _, k := range slices.Sorted(maps.Keys(props)) {
		if !slices.Contains(p.Props, k) {
			bad = append(bad, k)
		}
	}

	if len(bad) > 0 {
		return fmt.Errorf("%w: the page %q takes %s, not %s", ErrProp, p.Name, takes(p.Props), strings.Join(bad, ", "))
	}

	return nil
}

func takes(props []string) string {
	if len(props) == 0 {
		return "no props"
	}

	return strings.Join(props, ", ")
}

// checkPropNames says whether p's props are names, each once.
func (p PageDef) checkPropNames() error {
	for i, k := range p.Props {
		if !propRE.MatchString(k) || slices.Contains(p.Props[:i], k) {
			return fmt.Errorf("%w: the page %q takes %q: a name of lower-case letters, digits and underscores, once", ErrProp, p.Name, k)
		}
	}

	return nil
}

// Shows sets the question the host asks before it draws the page's link or
// tab: whether there is anything to show for the mount's props. fn is a
// server function, run as the viewer; until it answers true, the link or
// tab stays out. A page drawn in place (build.panel, settings) answers by
// rendering [None] at its root instead, and its mount follows each render.
func (p PageDef) Shows(fn func(ctx context.Context, props map[string]string) Future[bool]) PageDef {
	p.shows = fn

	return p
}

// Pages is an app's root: its pages. describe reads them off it.
func Pages(pages ...PageDef) Node {
	n := el(TypeStack, Props{})
	n.pages = pages

	return n
}

// PageInfo is a page as describe names it.
type PageInfo struct {
	Name    string            `json:"name"`
	Access  string            `json:"access"`
	Actions map[string]string `json:"actions,omitempty"`
	Writes  []string          `json:"writes,omitempty"`
	// Asks says the page answers whether it has anything to show ([PageDef.Shows]).
	Asks bool `json:"asks,omitempty"`
	// Props are the props the page takes; the host passes no other.
	Props []string `json:"props,omitempty"`
}

// MayWrite says whether an action's handler may make host calls that
// write; a render (no action) never may.
func (p PageInfo) MayWrite(action string) bool {
	return action != "" && slices.Contains(p.Writes, action)
}

// Needs is the access an action needs: its own, else the page's.
func (p PageInfo) Needs(action string) string {
	if a, ok := p.Actions[action]; ok {
		return a
	}

	return p.Access
}

// MountInfo places a described page, or one of the plugin's own elements,
// at one of the host's extension points.
type MountInfo struct {
	Point string `json:"point"`
	// Page names the page the mount shows; Element, in its place, the
	// plugin's own element ([ElementDef.Mount]).
	Page    string            `json:"page,omitempty"`
	Element string            `json:"element,omitempty"`
	Title   string            `json:"title"`
	Slot    string            `json:"slot,omitempty"`
	Titles  map[string]string `json:"titles,omitempty"`
	// Asks says the host asks the page whether it has anything to show
	// before it draws the mount.
	Asks bool `json:"asks,omitempty"`
	// Props are the props the mount passes the page or element, its own:
	// the host fills each from its point and passes no other.
	Props []string `json:"props,omitempty"`
}

// Pass is what the host passes at the mount, of the props its point
// knows: the ones the mount takes, the others dropped.
func (m MountInfo) Pass(known map[string]string) map[string]string {
	out := map[string]string{}

	for k, v := range known {
		if slices.Contains(m.Props, k) {
			out[k] = v
		}
	}

	return out
}

// Protocol is the version of the contract between a plugin and its host
// that this prx speaks: 2 from v0.2.0, where a page declares its props; 3
// from v0.3.0, where a page may hold the plugin's own elements
// ([TypeElement]). A describe without one is an older prx's, whose pages
// declare none.
const Protocol = 3

// Described is the ui part of a plugin's describe answer.
type Described struct {
	// Protocol is the plugin's [Protocol].
	Protocol int               `json:"protocol"`
	Pages    []PageInfo        `json:"pages"`
	Mounts   []MountInfo       `json:"mounts,omitempty"`
	Reads    map[string]string `json:"reads,omitempty"`
	// Functions are the server functions the browser may call, each with
	// the access it requires beyond the page's own, "" for none.
	Functions map[string]string `json:"functions,omitempty"`
	// Requires are the accesses the extension's server functions require
	// beyond a page's own.
	Requires []string `json:"requires,omitempty"`
	// Module is the path, inside the plugin's release, of the script that
	// defines its own elements ([Embed]); the host serves it from the
	// release it pinned, never from describe.
	Module string `json:"module,omitempty"`
	// Bundle is the plugin's own UI bundle: its entry and the languages it
	// ships, as the manifest's ui.bundle lists its files. A plugin with one
	// runs its own code in the browser, and a host frames it unless an
	// admin trusts the plugin.
	Bundle *BundleInfo `json:"bundle,omitempty"`
	// Elements are the plugin's own elements its bundle defines, each
	// with the props it takes ([Element]).
	Elements []ElementInfo `json:"elements,omitempty"`
}

// Languages are the languages the host reads, each a locale file an
// extension ships.
var Languages = []string{"en", "de", "fr", "he"}

var (
	errNoPage    = errors.New("no such page")
	errNoPages   = errors.New("prx: the app's root is no prx.Pages")
	errSamePage  = errors.New("prx: two pages have one name")
	errNoLocales = errors.New("the extension ships no locale files")
	errLocales   = errors.New("the locale files don't match")
)

// pagesOf reads an app's pages off its root.
func pagesOf(app Component) ([]PageDef, error) {
	p := newPass(newSession(context.Background(), PageDef{Comp: app}, Server, Env{}))

	n, err := p.run()
	if err != nil {
		return nil, err
	}

	if n.pages == nil {
		return nil, errNoPages
	}

	seen := map[string]bool{}
	for _, pg := range n.pages {
		if seen[pg.Name] {
			return nil, fmt.Errorf("%w: %q", errSamePage, pg.Name)
		}

		seen[pg.Name] = true

		if err := pg.checkPropNames(); err != nil {
			return nil, err
		}
	}

	return n.pages, nil
}

// describe is what describe says of an app's pages.
func describe(pages []PageDef) Described {
	d := Described{Protocol: Protocol, Reads: Reads(), Functions: Functions(), Requires: Required()}

	for _, p := range pages {
		info := PageInfo{Name: p.Name, Access: p.Access, Actions: map[string]string{}, Asks: p.shows != nil, Props: p.Props}

		for _, a := range p.Actions {
			info.Actions[a.Name] = a.Access
			if a.Writes {
				info.Writes = append(info.Writes, a.Name)
			}
		}

		if len(info.Actions) == 0 {
			info.Actions = nil
		}

		d.Pages = append(d.Pages, info)

		for _, m := range p.Mounts {
			m.Asks, m.Props = info.Asks, p.Props
			d.Mounts = append(d.Mounts, m)
		}
	}

	return d
}

func pageNamed(pages []PageDef, name string) (PageDef, error) {
	i := slices.IndexFunc(pages, func(p PageDef) bool { return p.Name == name })
	if i < 0 {
		return PageDef{}, fmt.Errorf("%w: %q", errNoPage, name)
	}

	return pages[i], nil
}

// messages are the words in lang, from <lang>.json, or English's for a
// language the extension doesn't ship.
func messages(locales fs.FS, lang string) (map[string]any, error) {
	if locales == nil {
		return nil, nil //nolint:nilnil // an extension of plain values only has no words
	}

	if !slices.Contains(Languages, lang) {
		lang = "en"
	}

	data, err := fs.ReadFile(locales, lang+".json")
	if errors.Is(err, fs.ErrNotExist) && lang != "en" {
		data, err = fs.ReadFile(locales, "en.json")
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLocales, err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("prx: %s.json: %w", lang, err)
	}

	return m, nil
}

// CheckLocales says whether every language's file has the keys English's
// has, a plural's forms aside: an extension's own tests call it.
func CheckLocales(locales fs.FS) error {
	en, err := messages(locales, "en")
	if err != nil {
		return err
	}

	want := keys(en, "")

	for _, lang := range Languages[1:] {
		data, err := fs.ReadFile(locales, lang+".json")
		if err != nil {
			return fmt.Errorf("%w: %w", errLocales, err)
		}

		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("%w: %s.json: %w", errLocales, lang, err)
		}

		got := keys(m, "")
		for k := range maps.Keys(want) {
			if !got[k] {
				return fmt.Errorf("%w: %s.json lacks %s", errLocales, lang, k)
			}
		}
	}

	return nil
}

// pluralForms are i18next's plural endings; a key with one counts as its
// stem, since languages need different forms.
var pluralForms = []string{"_zero", "_one", "_two", "_few", "_many", "_other"}

func keys(m map[string]any, prefix string) map[string]bool {
	out := map[string]bool{}

	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			maps.Copy(out, keys(sub, prefix+k+"."))

			continue
		}

		for _, f := range pluralForms {
			if stem, ok := strings.CutSuffix(k, f); ok && stem != "" {
				k = stem

				break
			}
		}

		out[prefix+k] = true
	}

	return out
}
