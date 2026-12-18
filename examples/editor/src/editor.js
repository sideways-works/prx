// prx-editor-file, the plugin's own element: a CodeMirror 6 editor of one
// file of a repository. It reads the file with host.call("files/read") and
// saves it with host.call("files/write") on Mod-s, tells the host whether
// it holds changes (the dirty emit and event) and the file's name (the
// title emit), and follows the host's theme and language as they change.
//
// Its props are set as properties, each on the same instance: a new
// fontSize or readOnly leaves the document, the cursor and the undo
// history as they are; a new path reads another file.
//
// It draws into a shadow root, so CodeMirror's styles go into constructed
// style sheets there (adoptedStyleSheets): a sandboxed frame's policy
// refuses <style> elements and style attributes, and allows the CSSOM.
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import {
  bracketMatching,
  HighlightStyle,
  indentOnInput,
  syntaxHighlighting,
} from "@codemirror/language";
import { Compartment, EditorState } from "@codemirror/state";
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers,
} from "@codemirror/view";
import { tags } from "@lezer/highlight";
import { connect, frameWorker } from "@sideways-works/prx/bridge";
import { languageFor } from "./languages.js";
import { load } from "./words.js";

export const tag = "prx-editor-file";

// The host's design tokens the editor reads, each with a fallback for a
// host that sends none.
const look = (dark) => ({
  ink: `var(--ink, ${dark ? "#e8e8ea" : "#1d1d1f"})`,
  muted: `var(--muted, ${dark ? "#a0a3aa" : "#5f6368"})`,
  surface: `var(--surface, ${dark ? "#16181c" : "#ffffff"})`,
  raised: `var(--surface-2, ${dark ? "#202329" : "#f4f5f7"})`,
  line: `var(--line, ${dark ? "#33363d" : "#dcdfe4"})`,
  accent: `var(--accent, ${dark ? "#8ab4ff" : "#2357d9"})`,
  selection: `var(--selection, ${dark ? "#2f4370" : "#cfe0ff"})`,
});

// themeFor is the editor's look in a light or dark theme: CodeMirror's
// theme and its highlighting, in one compartment that a new context
// reconfigures.
function themeFor(dark) {
  const c = look(dark);
  return [
    EditorView.theme(
      {
        "&": {
          color: c.ink,
          backgroundColor: c.surface,
          fontSize: "var(--editor-font-size, 14px)",
          height: "24rem",
        },
        "&.cm-focused": { outline: `2px solid ${c.accent}`, outlineOffset: "-2px" },
        ".cm-scroller": {
          fontFamily: "var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace)",
          lineHeight: "1.5",
        },
        ".cm-content": { caretColor: c.accent },
        ".cm-cursor, .cm-dropCursor": { borderLeftColor: c.accent },
        ".cm-gutters": {
          backgroundColor: c.surface,
          color: c.muted,
          borderInlineEnd: `1px solid ${c.line}`,
        },
        ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: c.raised },
        "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection":
          { backgroundColor: c.selection },
      },
      { dark },
    ),
    syntaxHighlighting(
      HighlightStyle.define([
        { tag: tags.heading, fontWeight: "bold", color: c.accent },
        { tag: [tags.emphasis], fontStyle: "italic" },
        { tag: [tags.strong], fontWeight: "bold" },
        { tag: [tags.link, tags.url], color: c.accent, textDecoration: "underline" },
        { tag: [tags.keyword, tags.operatorKeyword], color: dark ? "#ff9ac1" : "#a3135a" },
        { tag: [tags.string, tags.special(tags.string)], color: dark ? "#a5e3a0" : "#1d6b2c" },
        { tag: [tags.number, tags.bool, tags.null], color: dark ? "#f5c26b" : "#8a4b00" },
        { tag: [tags.comment, tags.meta], color: c.muted, fontStyle: "italic" },
        {
          tag: [tags.definition(tags.variableName), tags.function(tags.variableName)],
          color: c.ink,
        },
      ]),
    ),
  ];
}

const sheet = new CSSStyleSheet();
sheet.replaceSync(`
:host { display: block; color: var(--ink, CanvasText); }
.status {
  display: flex; flex-wrap: wrap; gap: 0.25rem 1rem; margin: 0; padding: 0.375rem 0.75rem;
  font: 0.8125rem/1.4 var(--font-sans, system-ui, sans-serif); color: var(--muted, GrayText);
  border-top: 1px solid var(--line, #dcdfe4);
}
.status:empty { display: none; }
.status .state[data-dirty] { color: var(--ink, CanvasText); font-weight: 600; }
`);

const editable = (readOnly) => [
  EditorState.readOnly.of(readOnly),
  EditorView.editable.of(!readOnly),
];
const basename = (path) => path.split("/").at(-1) ?? path;

export class EditorFile extends HTMLElement {
  #repo = "";
  #path = "";
  #readOnly = false;
  #fontSize = 14;

  #host;
  #view;
  #status;
  #worker;
  #t = (key) => key;
  #lang = "";
  #dark = false;
  #tokens = new Set();
  #theme = new Compartment();
  #language = new Compartment();
  #editable = new Compartment();
  #label = new Compartment();
  #saved;
  #dirty = false;
  #loads = 0;
  #state = "";
  #counts;
  #asked = 0;
  #timer;

  // repo names the file's repository, in the title the host shows
  set repo(v) {
    this.#repo = String(v ?? "");
    this.#title();
  }
  get repo() {
    return this.#repo;
  }

  // path is the file's path in the repository; a new one reads that file
  set path(v) {
    const path = String(v ?? "");
    if (path === this.#path) return;
    this.#path = path;
    void this.#load();
  }
  get path() {
    return this.#path;
  }

  set readOnly(v) {
    this.#readOnly = v === true || v === "true";
    this.#view?.dispatch({ effects: this.#editable.reconfigure(editable(this.#readOnly)) });
    this.#show();
  }
  get readOnly() {
    return this.#readOnly;
  }

  // fontSize is the text's size in CSS pixels, from 8 to 48
  set fontSize(v) {
    const n = Number(v);
    this.#fontSize = Number.isFinite(n) && n >= 8 && n <= 48 ? n : 14;
    this.style.setProperty("--editor-font-size", `${this.#fontSize}px`);
    this.#view?.requestMeasure();
  }
  get fontSize() {
    return this.#fontSize;
  }

  // view is the element's CodeMirror view, for a host or a test that
  // reads what it holds
  get view() {
    return this.#view;
  }

  connectedCallback() {
    if (this.#view) return;
    const shadow = this.attachShadow({ mode: "open" });
    shadow.adoptedStyleSheets = [sheet];
    const box = document.createElement("div");
    this.#status = document.createElement("p");
    this.#status.className = "status";
    this.#status.setAttribute("aria-live", "polite");
    shadow.append(box, this.#status);
    this.#view = new EditorView({ parent: box, root: shadow, state: this.#stateFor("", []) });
    try {
      this.#host = connect(this);
    } catch {
      this.#state = "unreachable";
      this.#show();
      return;
    }
    this.#host.onContext((c) => void this.#context(c));
    this.#host.context().then(
      (c) => this.#context(c),
      () => {},
    );
    void this.#load();
    void this.#startWorker();
  }

  // save writes the document to the file, unless it is read only.
  async save() {
    if (!this.#host || !this.#path || this.#readOnly || !this.#saved) return;
    const doc = this.#view.state.doc;
    this.#state = "saving";
    this.#show();
    try {
      await this.#host.call("files/write", { path: this.#path, text: doc.toString() });
      this.#saved = doc;
      this.#state = "";
    } catch {
      this.#state = "saveFailed";
    }
    this.#changed();
  }

  #stateFor(doc, language) {
    return EditorState.create({
      doc,
      extensions: [
        lineNumbers(),
        highlightActiveLineGutter(),
        history(),
        drawSelection(),
        highlightActiveLine(),
        indentOnInput(),
        bracketMatching(),
        keymap.of([
          {
            key: "Mod-s",
            preventDefault: true,
            run: () => {
              void this.save();
              return true;
            },
          },
          ...defaultKeymap,
          ...historyKeymap,
        ]),
        this.#language.of(language),
        this.#theme.of(themeFor(this.#dark)),
        this.#editable.of(editable(this.#readOnly)),
        this.#label.of(EditorView.contentAttributes.of({ "aria-label": this.#path })),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) this.#changed();
        }),
      ],
    });
  }

  // load reads the file at path into a new document, with its language
  // and an undo history of its own.
  async #load() {
    if (!this.#host || !this.#view || !this.#path) return;
    const load = ++this.#loads;
    const path = this.#path;
    this.#state = "loading";
    this.#show();
    try {
      const [file, language] = await Promise.all([
        this.#host.call("files/read", { path }),
        languageFor(path),
      ]);
      if (load !== this.#loads) return;
      if (typeof file?.text !== "string") throw new Error("files/read answered no text");
      this.#view.setState(this.#stateFor(file.text, language));
      this.#saved = this.#view.state.doc;
      this.#state = "";
      this.#title();
    } catch {
      if (load !== this.#loads) return;
      this.#state = "failed";
    }
    this.#changed();
  }

  // context follows the host's theme, tokens and language. In a frame the
  // document is the element's own, so the tokens go on its root; in a
  // page that trusts the plugin the page has them already.
  async #context(c) {
    if (this.#host?.mode === "bridged") {
      const root = document.documentElement;
      for (const name of this.#tokens) if (!(name in c.tokens)) root.style.removeProperty(name);
      for (const [name, value] of Object.entries(c.tokens))
        root.style.setProperty(name.startsWith("--") ? name : `--${name}`, value);
      this.#tokens = new Set(Object.keys(c.tokens));
      root.dataset.theme = c.theme;
      root.lang = c.lang;
      root.dir = c.dir;
    }
    const dark = c.theme === "dark";
    if (dark !== this.#dark) {
      this.#dark = dark;
      this.#view.dispatch({ effects: this.#theme.reconfigure(themeFor(dark)) });
    }
    if (c.lang !== this.#lang) {
      this.#lang = c.lang;
      try {
        const t = await load(c.lang);
        if (this.#lang === c.lang) this.#t = t;
      } catch {}
      this.#show();
    }
  }

  // changed tells the host when the document's dirtiness changes, and
  // counts it again.
  #changed() {
    const dirty = !!this.#saved && !this.#view.state.doc.eq(this.#saved);
    if (dirty !== this.#dirty) {
      this.#dirty = dirty;
      this.#host?.emit("dirty", dirty);
      this.dispatchEvent(
        new CustomEvent("prx-event", { bubbles: true, detail: { name: "dirty", value: dirty } }),
      );
    }
    this.#count();
    this.#show();
  }

  #title() {
    if (this.#path && this.#host) this.#host.emit("title", basename(this.#path).slice(0, 200));
  }

  async #startWorker() {
    try {
      this.#worker = await frameWorker(new URL("./worker.js", import.meta.url));
    } catch {
      return;
    }
    this.#worker.onmessage = (e) => {
      if (e.data?.id !== this.#asked) return;
      this.#counts = e.data;
      this.#show();
    };
    this.#count();
  }

  // count asks the worker for the document's counts once typing pauses.
  #count() {
    if (!this.#worker) return;
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => {
      this.#asked++;
      this.#worker.postMessage({ id: this.#asked, text: this.#view.state.doc.toString() });
    }, 150);
  }

  // show writes the status line: the counts, and whether the file is
  // saved, read only, or failed.
  #show() {
    if (!this.#status) return;
    const t = this.#t;
    const parts = [];
    if (this.#counts && !this.#state) {
      parts.push(t("lines", { n: this.#counts.lines }), t("words", { n: this.#counts.words }));
    }
    const state =
      this.#state ||
      (this.#readOnly ? "readOnly" : this.#dirty ? "unsaved" : this.#saved ? "saved" : "");
    const spans = parts.map((p) =>
      Object.assign(document.createElement("span"), { textContent: p }),
    );
    if (state) {
      const s = Object.assign(document.createElement("span"), {
        className: "state",
        textContent: t(state),
      });
      if (this.#dirty) s.dataset.dirty = "";
      spans.push(s);
    }
    this.#status.replaceChildren(...spans);
  }
}
