// The editor's words in the host's language, from the bundle's
// locales/<lang>.json beside the entry, English's where it ships none.
// PRX_LANGUAGES, the languages it ships, is set by the build.
/* global PRX_LANGUAGES */
const shipped = PRX_LANGUAGES;

// load answers a function of a key and its values, such as
// t("lines", {n: 3}): a plural's form is picked for n.
export async function load(lang) {
  const base = lang.toLowerCase().split("-")[0];
  const pick = shipped.includes(lang) ? lang : shipped.includes(base) ? base : "en";
  const res = await fetch(new URL(`./locales/${pick}.json`, import.meta.url));
  if (!res.ok) throw new Error(`locales/${pick}.json: ${res.status}`);
  const words = await res.json();
  const plural = new Intl.PluralRules(pick);
  return (key, values = {}) => {
    let s = words[key];
    if (s && typeof s === "object") s = s[plural.select(values.n ?? 0)] ?? s.other;
    if (typeof s !== "string") return key;
    return s.replace(/\{(\w+)\}/g, (_, k) => String(values[k] ?? ""));
  };
}
