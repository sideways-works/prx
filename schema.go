package prx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// SchemaDialect is the one JSON Schema dialect a tool's schemas are
// written in, draft 2020-12. A schema's $schema, where it has one, names
// it, at the schema's root alone.
const SchemaDialect = "https://json-schema.org/draft/2020-12/schema"

// The bounds on a schema: its size as JSON, and how deep its JSON nests.
const (
	MaxSchemaBytes = 64 << 10
	MaxSchemaDepth = 32
)

var (
	// ErrSchema is a schema prx doesn't read.
	ErrSchema = errors.New("prx: schema")
	// ErrFit is a value that doesn't fit its schema.
	ErrFit = errors.New("prx: doesn't fit its schema")
)

// Schema is a JSON Schema as prx reads it: a closed part of draft
// 2020-12, so that prx's check and every host's validator agree on what
// fits. It takes
//
//   - type, enum and const;
//   - for numbers, minimum, maximum, exclusiveMinimum, exclusiveMaximum
//     and multipleOf;
//   - for strings, minLength and maxLength, in characters;
//   - for arrays, items, prefixItems, minItems, maxItems and uniqueItems;
//   - for objects, properties, required, additionalProperties,
//     minProperties and maxProperties;
//   - allOf, anyOf, oneOf and not;
//   - $defs, and $ref to a schema of the same document as a JSON pointer
//     ("#", "#/$defs/name");
//   - the annotations title, description, $comment, default, examples,
//     deprecated, readOnly, writeOnly and format, which constrain nothing.
//
// Any other keyword is refused. Among them are $id, $anchor,
// $dynamicRef, $dynamicAnchor and $vocabulary, so a schema never names
// another document and checking it never fetches anything; and pattern,
// whose regular expressions differ between validators.
type Schema struct {
	root  *schemaNode
	nodes map[string]*schemaNode
}

// schemaNode is one schema of a document, its keywords read. A count
// that isn't set is -1.
type schemaNode struct {
	always *bool

	types    []string
	enum     map[string]bool
	hasConst bool
	cnst     string

	minimum, maximum, exclMin, exclMax, multipleOf *big.Rat

	minLength, maxLength, minItems, maxItems, minProps, maxProps int

	unique     bool
	required   []string
	props      map[string]*schemaNode
	additional *schemaNode
	items      *schemaNode
	prefix     []*schemaNode

	allOf, anyOf, oneOf []*schemaNode
	not                 *schemaNode

	ref    string
	target *schemaNode
}

// typeObject is the type of a JSON object.
const typeObject = "object"

// jsonTypes are the types a schema's type names.
var jsonTypes = []string{"null", "boolean", typeObject, "array", "number", "string", "integer"}

// maxExponent bounds a number's decimal exponent, and maxDigits how long
// it is written: a number past either is out of the range prx reads, so
// reading one costs little.
const (
	maxExponent = 400
	maxDigits   = 1000
)

var (
	errTrailing   = errors.New("more after the JSON value")
	errOutOfRange = errors.New("a number out of range")
)

// ParseSchema reads a schema, refusing one prx doesn't read: one over
// [MaxSchemaBytes] or nested deeper than [MaxSchemaDepth], of another
// dialect, with a keyword prx doesn't take, or a $ref that doesn't name
// a schema of the same document.
func ParseSchema(raw json.RawMessage) (*Schema, error) {
	if len(raw) > MaxSchemaBytes {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrSchema, len(raw), MaxSchemaBytes)
	}

	v, err := decodeJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSchema, err)
	}

	if d := depthOf(v); d > MaxSchemaDepth {
		return nil, fmt.Errorf("%w: nested %d deep, at most %d", ErrSchema, d, MaxSchemaDepth)
	}

	p := schemaParser{s: &Schema{nodes: map[string]*schemaNode{}}}

	root, err := p.node(v, "", true)
	if err != nil {
		return nil, err
	}

	for _, n := range p.refs {
		target, ok := p.s.nodes[n.ref]
		if !ok {
			return nil, fmt.Errorf("%w: $ref %q names no schema of the document", ErrSchema, "#"+n.ref)
		}

		n.target = target
	}

	p.s.root = root

	return p.s, nil
}

// Object says whether the schema's root takes objects alone: its type is
// "object".
func (s *Schema) Object() bool {
	return s.root.always == nil && len(s.root.types) == 1 && s.root.types[0] == typeObject
}

// Fits says why value doesn't fit the schema, or nil.
func (s *Schema) Fits(value json.RawMessage) error {
	v, err := decodeJSON(value)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFit, err)
	}

	var f fitter

	return f.fit(s.root, v, "", 0)
}

// decodeJSON reads one JSON value, its numbers as written.
func decodeJSON(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errTrailing
	}

	return v, nil
}

// depthOf is how deep a JSON value nests: 1 for a scalar.
func depthOf(v any) int {
	deepest := 0

	switch t := v.(type) {
	case map[string]any:
		for _, e := range t {
			deepest = max(deepest, depthOf(e))
		}
	case []any:
		for _, e := range t {
			deepest = max(deepest, depthOf(e))
		}
	}

	return deepest + 1
}

// ratOf is a JSON number's exact value.
func ratOf(n json.Number) (*big.Rat, error) {
	s := string(n)
	if len(s) > maxDigits {
		return nil, errOutOfRange
	}

	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, err := strconv.Atoi(strings.TrimPrefix(s[i+1:], "+"))
		if err != nil || exp > maxExponent || exp < -maxExponent {
			return nil, errOutOfRange
		}
	}

	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, errOutOfRange
	}

	return r, nil
}

// canon is a JSON value written so that two equal values, as JSON Schema
// compares them, are written alike: numbers by their value, objects with
// their keys sorted.
func canon(v any) string {
	var b strings.Builder

	writeCanon(&b, v)

	return b.String()
}

func writeCanon(b *strings.Builder, v any) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case json.Number:
		if r, err := ratOf(t); err == nil {
			b.WriteString(r.RatString())
		} else {
			b.WriteString("~" + string(t))
		}
	case string:
		b.WriteString(strconv.Quote(t))
	case []any:
		b.WriteByte('[')

		for i, e := range t {
			if i > 0 {
				b.WriteByte(',')
			}

			writeCanon(b, e)
		}

		b.WriteByte(']')
	case map[string]any:
		b.WriteByte('{')

		for i, k := range slices.Sorted(maps.Keys(t)) {
			if i > 0 {
				b.WriteByte(',')
			}

			b.WriteString(strconv.Quote(k) + ":")
			writeCanon(b, t[k])
		}

		b.WriteByte('}')
	}
}

// pointer is the JSON pointer of token under at.
func pointer(at, token string) string {
	return at + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}

// where is a JSON pointer as an error names it.
func where(at string) string {
	if at == "" {
		return "/"
	}

	return at
}

// schemaParser reads a document's schemas, keeping each by its JSON
// pointer for the $refs, which it resolves once it read them all.
type schemaParser struct {
	s    *Schema
	refs []*schemaNode
}

func (p *schemaParser) node(v any, at string, root bool) (*schemaNode, error) {
	n := &schemaNode{minLength: -1, maxLength: -1, minItems: -1, maxItems: -1, minProps: -1, maxProps: -1}

	switch t := v.(type) {
	case bool:
		n.always = &t
		p.s.nodes[at] = n

		return n, nil
	case map[string]any:
		p.s.nodes[at] = n

		for _, k := range slices.Sorted(maps.Keys(t)) {
			if err := p.keyword(n, k, t[k], at, root); err != nil {
				return nil, err
			}
		}

		return n, nil
	}

	return nil, fmt.Errorf("%w: at %s: a schema is an object or a boolean", ErrSchema, where(at))
}

func (p *schemaParser) keyword(n *schemaNode, k string, v any, at string, root bool) error {
	switch k {
	case "title", "description", "$comment", "format":
		return want[string](k, v, at)
	case "deprecated", "readOnly", "writeOnly":
		return want[bool](k, v, at)
	case "examples":
		return want[[]any](k, v, at)
	case "default":
		return nil
	case "$schema":
		if !root || v != SchemaDialect {
			return fmt.Errorf("%w: at %s: $schema is %q, at the root alone", ErrSchema, where(at), SchemaDialect)
		}

		return nil
	case "$ref":
		return p.reference(n, v, at)
	case "$defs":
		_, err := p.schemaMap(k, v, at)

		return err
	case "type", "enum", "const", "required", "uniqueItems":
		return value(n, k, v, at)
	case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf":
		return bound(n, k, v, at)
	case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
		return count(n, k, v, at)
	case "properties":
		props, err := p.schemaMap(k, v, at)
		n.props = props

		return err
	case "additionalProperties", "items", "not":
		return p.one(n, k, v, at)
	case "prefixItems", "allOf", "anyOf", "oneOf":
		return p.list(n, k, v, at)
	}

	return fmt.Errorf("%w: at %s: prx reads no keyword %q", ErrSchema, where(at), k)
}

// want refuses a keyword's value that isn't a T.
func want[T any](k string, v any, at string) error {
	if _, ok := v.(T); !ok {
		return fmt.Errorf("%w: at %s: %s's value is of another type", ErrSchema, where(at), k)
	}

	return nil
}

func (p *schemaParser) reference(n *schemaNode, v any, at string) error {
	ref, ok := v.(string)
	if !ok || !strings.HasPrefix(ref, "#") {
		return fmt.Errorf("%w: at %s: a $ref names a schema of the same document, #/…", ErrSchema, where(at))
	}

	frag, err := url.PathUnescape(ref[1:])
	if err != nil || (frag != "" && !strings.HasPrefix(frag, "/")) {
		return fmt.Errorf("%w: at %s: $ref %q is no JSON pointer", ErrSchema, where(at), ref)
	}

	n.ref = frag
	p.refs = append(p.refs, n)

	return nil
}

func (p *schemaParser) schemaMap(k string, v any, at string) (map[string]*schemaNode, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: at %s: %s is an object of schemas", ErrSchema, where(at), k)
	}

	out := make(map[string]*schemaNode, len(m))

	for _, name := range slices.Sorted(maps.Keys(m)) {
		n, err := p.node(m[name], pointer(pointer(at, k), name), false)
		if err != nil {
			return nil, err
		}

		out[name] = n
	}

	return out, nil
}

func (p *schemaParser) one(n *schemaNode, k string, v any, at string) error {
	sub, err := p.node(v, pointer(at, k), false)
	if err != nil {
		return err
	}

	switch k {
	case "additionalProperties":
		n.additional = sub
	case "items":
		n.items = sub
	default:
		n.not = sub
	}

	return nil
}

func (p *schemaParser) list(n *schemaNode, k string, v any, at string) error {
	vs, ok := v.([]any)
	if !ok || len(vs) == 0 {
		return fmt.Errorf("%w: at %s: %s is a list of schemas, not empty", ErrSchema, where(at), k)
	}

	subs := make([]*schemaNode, 0, len(vs))

	for i, e := range vs {
		sub, err := p.node(e, pointer(at, k)+"/"+strconv.Itoa(i), false)
		if err != nil {
			return err
		}

		subs = append(subs, sub)
	}

	switch k {
	case "prefixItems":
		n.prefix = subs
	case "allOf":
		n.allOf = subs
	case "anyOf":
		n.anyOf = subs
	default:
		n.oneOf = subs
	}

	return nil
}

// value reads the keywords that name values: type, enum, const,
// required and uniqueItems.
func value(n *schemaNode, k string, v any, at string) error {
	bad := fmt.Errorf("%w: at %s: %s's value is of another form", ErrSchema, where(at), k)

	switch k {
	case "type":
		types, ok := typesOf(v)
		if !ok {
			return bad
		}

		n.types = types
	case "enum":
		vs, ok := v.([]any)
		if !ok || len(vs) == 0 {
			return bad
		}

		n.enum = map[string]bool{}
		for _, e := range vs {
			n.enum[canon(e)] = true
		}
	case "const":
		n.hasConst, n.cnst = true, canon(v)
	case "required":
		names, ok := uniqueStrings(v)
		if !ok {
			return bad
		}

		n.required = names
	default:
		u, ok := v.(bool)
		if !ok {
			return bad
		}

		n.unique = u
	}

	return nil
}

// typesOf reads type: a type's name, or a list of them, not empty and
// each once.
func typesOf(v any) ([]string, bool) {
	if s, ok := v.(string); ok {
		v = []any{s}
	}

	names, ok := uniqueStrings(v)
	if !ok || len(names) == 0 {
		return nil, false
	}

	for _, t := range names {
		if !slices.Contains(jsonTypes, t) {
			return nil, false
		}
	}

	return names, true
}

func uniqueStrings(v any) ([]string, bool) {
	vs, ok := v.([]any)
	if !ok {
		return nil, false
	}

	out := make([]string, 0, len(vs))

	for _, e := range vs {
		s, ok := e.(string)
		if !ok || slices.Contains(out, s) {
			return nil, false
		}

		out = append(out, s)
	}

	return out, true
}

func bound(n *schemaNode, k string, v any, at string) error {
	num, ok := v.(json.Number)
	if !ok {
		return fmt.Errorf("%w: at %s: %s is a number", ErrSchema, where(at), k)
	}

	r, err := ratOf(num)
	if err != nil {
		return fmt.Errorf("%w: at %s: %s: %w", ErrSchema, where(at), k, err)
	}

	switch k {
	case "minimum":
		n.minimum = r
	case "maximum":
		n.maximum = r
	case "exclusiveMinimum":
		n.exclMin = r
	case "exclusiveMaximum":
		n.exclMax = r
	default:
		if r.Sign() <= 0 {
			return fmt.Errorf("%w: at %s: multipleOf is above 0", ErrSchema, where(at))
		}

		n.multipleOf = r
	}

	return nil
}

func count(n *schemaNode, k string, v any, at string) error {
	num, ok := v.(json.Number)
	r, err := ratOf(num)

	if !ok || err != nil || !r.IsInt() || r.Sign() < 0 || r.Num().BitLen() > 31 {
		return fmt.Errorf("%w: at %s: %s is a whole number, 0 or more", ErrSchema, where(at), k)
	}

	c := int(r.Num().Int64())

	switch k {
	case "minLength":
		n.minLength = c
	case "maxLength":
		n.maxLength = c
	case "minItems":
		n.minItems = c
	case "maxItems":
		n.maxItems = c
	case "minProperties":
		n.minProps = c
	default:
		n.maxProps = c
	}

	return nil
}

// The bounds on checking one value: how deep the schemas nest, $refs
// included, and how many it applies in all. A value past either doesn't
// fit, whatever a combination of schemas around it says.
const (
	maxFitDepth = 128
	maxFitSteps = 1 << 20
)

var errCostly = errors.New("checking it against its schema costs too much")

// fitter checks one value against a schema.
type fitter struct{ steps int }

func misfit(at, why string, args ...any) error {
	return fmt.Errorf("%w: at %s: %s", ErrFit, where(at), fmt.Sprintf(why, args...))
}

func (f *fitter) fit(n *schemaNode, v any, at string, depth int) error {
	f.steps++
	if f.steps > maxFitSteps || depth > maxFitDepth {
		return fmt.Errorf("%w: %w", ErrFit, errCostly)
	}

	if n.always != nil {
		if *n.always {
			return nil
		}

		return misfit(at, "the schema takes nothing here")
	}

	if n.target != nil {
		if err := f.fit(n.target, v, at, depth+1); err != nil {
			return err
		}
	}

	if err := f.fitKind(n, v, at); err != nil {
		return err
	}

	var err error

	switch t := v.(type) {
	case json.Number:
		err = n.fitNumber(t, at)
	case string:
		err = n.fitString(t, at)
	case []any:
		err = f.fitArray(n, t, at, depth)
	case map[string]any:
		err = f.fitObject(n, t, at, depth)
	}

	if err != nil {
		return err
	}

	return f.fitCombined(n, v, at, depth)
}

// fitKind checks type, enum and const.
func (f *fitter) fitKind(n *schemaNode, v any, at string) error {
	if len(n.types) > 0 && !slices.ContainsFunc(n.types, func(t string) bool { return isType(v, t) }) {
		return misfit(at, "of another type than %s", strings.Join(n.types, " or "))
	}

	if n.enum == nil && !n.hasConst {
		return nil
	}

	c, err := f.canon(v)
	if err != nil {
		return err
	}

	if n.enum != nil && !n.enum[c] {
		return misfit(at, "none of the values enum lists")
	}

	if n.hasConst && c != n.cnst {
		return misfit(at, "not the value const names")
	}

	return nil
}

// canon is canon(v), its length charged against the check's steps.
func (f *fitter) canon(v any) (string, error) {
	c := canon(v)

	f.steps += len(c) / 64
	if f.steps > maxFitSteps {
		return "", fmt.Errorf("%w: %w", ErrFit, errCostly)
	}

	return c, nil
}

func isType(v any, t string) bool {
	switch v := v.(type) {
	case nil:
		return t == "null"
	case bool:
		return t == "boolean"
	case string:
		return t == "string"
	case []any:
		return t == "array"
	case map[string]any:
		return t == typeObject
	case json.Number:
		if t == "number" {
			return true
		}

		r, err := ratOf(v)

		return t == "integer" && err == nil && r.IsInt()
	}

	return false
}

func (n *schemaNode) fitNumber(num json.Number, at string) error {
	if n.minimum == nil && n.maximum == nil && n.exclMin == nil && n.exclMax == nil && n.multipleOf == nil {
		return nil
	}

	r, err := ratOf(num)
	if err != nil {
		return misfit(at, "%v", err)
	}

	switch {
	case n.minimum != nil && r.Cmp(n.minimum) < 0:
		return misfit(at, "below the minimum %s", n.minimum.RatString())
	case n.maximum != nil && r.Cmp(n.maximum) > 0:
		return misfit(at, "above the maximum %s", n.maximum.RatString())
	case n.exclMin != nil && r.Cmp(n.exclMin) <= 0:
		return misfit(at, "not above %s", n.exclMin.RatString())
	case n.exclMax != nil && r.Cmp(n.exclMax) >= 0:
		return misfit(at, "not below %s", n.exclMax.RatString())
	case n.multipleOf != nil && !new(big.Rat).Quo(r, n.multipleOf).IsInt():
		return misfit(at, "not a multiple of %s", n.multipleOf.RatString())
	}

	return nil
}

func (n *schemaNode) fitString(s string, at string) error {
	if n.minLength < 0 && n.maxLength < 0 {
		return nil
	}

	l := utf8.RuneCountInString(s)

	switch {
	case n.minLength >= 0 && l < n.minLength:
		return misfit(at, "shorter than %d characters", n.minLength)
	case n.maxLength >= 0 && l > n.maxLength:
		return misfit(at, "longer than %d characters", n.maxLength)
	}

	return nil
}

func (f *fitter) fitArray(n *schemaNode, vs []any, at string, depth int) error {
	switch {
	case n.minItems >= 0 && len(vs) < n.minItems:
		return misfit(at, "fewer than %d items", n.minItems)
	case n.maxItems >= 0 && len(vs) > n.maxItems:
		return misfit(at, "more than %d items", n.maxItems)
	}

	for i, e := range vs {
		sub := n.items
		if i < len(n.prefix) {
			sub = n.prefix[i]
		}

		if sub == nil {
			continue
		}

		if err := f.fit(sub, e, at+"/"+strconv.Itoa(i), depth+1); err != nil {
			return err
		}
	}

	if n.unique {
		seen := make(map[string]bool, len(vs))

		for i, e := range vs {
			c, err := f.canon(e)
			if err != nil {
				return err
			}

			if seen[c] {
				return misfit(at+"/"+strconv.Itoa(i), "an item twice, where uniqueItems holds")
			}

			seen[c] = true
		}
	}

	return nil
}

func (f *fitter) fitObject(n *schemaNode, obj map[string]any, at string, depth int) error {
	switch {
	case n.minProps >= 0 && len(obj) < n.minProps:
		return misfit(at, "fewer than %d properties", n.minProps)
	case n.maxProps >= 0 && len(obj) > n.maxProps:
		return misfit(at, "more than %d properties", n.maxProps)
	}

	for _, name := range n.required {
		if _, ok := obj[name]; !ok {
			return misfit(at, "no %q, which it requires", name)
		}
	}

	for _, k := range slices.Sorted(maps.Keys(obj)) {
		sub, ok := n.props[k]
		if !ok {
			sub = n.additional
		}

		if sub == nil {
			continue
		}

		if err := f.fit(sub, obj[k], pointer(at, k), depth+1); err != nil {
			return err
		}
	}

	return nil
}

// fitCombined checks allOf, anyOf, oneOf and not. A check that cost too
// much ends the whole check, so it never reads as a branch that doesn't
// fit.
func (f *fitter) fitCombined(n *schemaNode, v any, at string, depth int) error {
	for _, sub := range n.allOf {
		if err := f.fit(sub, v, at, depth+1); err != nil {
			return err
		}
	}

	if len(n.anyOf) > 0 {
		fits, err := f.fitting(n.anyOf, v, at, depth)
		if err != nil {
			return err
		}

		if fits == 0 {
			return misfit(at, "none of anyOf's schemas")
		}
	}

	if len(n.oneOf) > 0 {
		fits, err := f.fitting(n.oneOf, v, at, depth)
		if err != nil {
			return err
		}

		if fits != 1 {
			return misfit(at, "%d of oneOf's schemas, not one", fits)
		}
	}

	if n.not != nil {
		err := f.fit(n.not, v, at, depth+1)

		switch {
		case errors.Is(err, errCostly):
			return err
		case err == nil:
			return misfit(at, "the schema not refuses")
		}
	}

	return nil
}

// fitting counts the schemas of subs that v fits.
func (f *fitter) fitting(subs []*schemaNode, v any, at string, depth int) (int, error) {
	fits := 0

	for _, sub := range subs {
		err := f.fit(sub, v, at, depth+1)
		if errors.Is(err, errCostly) {
			return 0, err
		}

		if err == nil {
			fits++
		}
	}

	return fits, nil
}
