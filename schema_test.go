package prx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// A schema prx doesn't read is refused: another dialect, a keyword it
// doesn't take, a $ref to another document or to no schema, one too
// large or too deep.
func TestParseSchemaRefuses(t *testing.T) {
	deep := strings.Repeat(`{"items":`, prx.MaxSchemaDepth) + `{}` + strings.Repeat(`}`, prx.MaxSchemaDepth)

	for name, raw := range map[string]string{
		"another dialect":             `{"$schema":"http://json-schema.org/draft-07/schema#"}`,
		"$schema below the root":      `{"properties":{"a":{"$schema":"https://json-schema.org/draft/2020-12/schema"}}}`,
		"$id":                         `{"$id":"https://evil.example/s.json","$ref":"#/$defs/a","$defs":{"a":{}}}`,
		"a remote $ref":               `{"$ref":"https://evil.example/s.json"}`,
		"a relative $ref":             `{"$ref":"other.json#/a"}`,
		"an anchor $ref":              `{"$ref":"#a"}`,
		"a $ref to no schema":         `{"$ref":"#/$defs/none"}`,
		"a $ref into an enum's value": `{"enum":[{"type":"string"}],"$ref":"#/enum/0"}`,
		"$dynamicRef":                 `{"$dynamicRef":"#a"}`,
		"$anchor":                     `{"$anchor":"a"}`,
		"$vocabulary":                 `{"$vocabulary":{}}`,
		"pattern":                     `{"type":"string","pattern":"^a"}`,
		"unevaluatedProperties":       `{"unevaluatedProperties":false}`,
		"draft-07's definitions":      `{"definitions":{}}`,
		"an unknown keyword":          `{"nullable":true}`,
		"a schema that's a string":    `"object"`,
		"an unknown type":             `{"type":"float"}`,
		"a type twice":                `{"type":["string","string"]}`,
		"an empty enum":               `{"enum":[]}`,
		"a negative maxLength":        `{"maxLength":-1}`,
		"a fractional minItems":       `{"minItems":1.5}`,
		"multipleOf 0":                `{"multipleOf":0}`,
		"a huge exponent":             `{"maximum":1e100000}`,
		"an empty anyOf":              `{"anyOf":[]}`,
		"required twice":              `{"required":["a","a"]}`,
		"trailing data":               `{} {}`,
		"a keyword twice":             `{"type":"object","type":"string"}`,
		"too deep":                    deep,
		"too large":                   `{"description":"` + strings.Repeat("x", prx.MaxSchemaBytes) + `"}`,
	} {
		if _, err := prx.ParseSchema(json.RawMessage(raw)); !errors.Is(err, prx.ErrSchema) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Values fit a schema as JSON Schema 2020-12 says, for each keyword prx
// takes.
func TestSchemaFits(t *testing.T) {
	cases := []struct {
		schema string
		fits   []string
		not    []string
	}{
		{`{"type":"object"}`, []string{`{}`}, []string{`[]`, `null`, `"x"`}},
		{`{"type":"integer"}`, []string{`1`, `1.0`, `-3e2`}, []string{`1.5`, `"1"`, `1e1000`}},
		{`{"type":["string","null"]}`, []string{`"a"`, `null`}, []string{`1`}},
		{`{"enum":[1,"a",{"b":[true]}]}`, []string{`1.0`, `"a"`, `{"b":[true]}`}, []string{`2`, `{"b":[false]}`}},
		{`{"const":{"a":1,"b":2}}`, []string{`{"b":2,"a":1}`}, []string{`{"a":1}`}},
		{`{"minimum":1,"exclusiveMaximum":3}`, []string{`1`, `2.99`, `"x"`}, []string{`0.99`, `3`}},
		{`{"exclusiveMinimum":0,"maximum":10}`, []string{`10`}, []string{`0`, `10.01`}},
		{`{"multipleOf":0.1}`, []string{`0.3`, `7`}, []string{`0.35`}},
		{`{"minLength":2,"maxLength":3}`, []string{`"ab"`, `"äöü"`, `5`}, []string{`"a"`, `"abcd"`}},
		{`{"prefixItems":[{"type":"string"}],"items":{"type":"integer"},"minItems":1,"maxItems":3}`, []string{`["a"]`, `["a",1,2]`}, []string{`[]`, `[1]`, `["a","b"]`, `["a",1,2,3]`}},
		{`{"uniqueItems":true}`, []string{`[1,2]`, `[{"a":1},{"a":2}]`}, []string{`[1,1.0]`, `[{"a":1,"b":2},{"b":2,"a":1}]`}},
		{
			`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":false,"maxProperties":1}`,
			[]string{`{"a":"x"}`}, []string{`{}`, `{"a":1}`, `{"a":"x","b":1}`},
		},
		{`{"minProperties":1,"additionalProperties":{"type":"integer"}}`, []string{`{"a":1}`}, []string{`{}`, `{"a":"x"}`}},
		{`{"allOf":[{"minimum":1},{"maximum":2}]}`, []string{`1.5`}, []string{`3`}},
		{`{"anyOf":[{"type":"string"},{"type":"null"}]}`, []string{`"a"`, `null`}, []string{`1`}},
		{`{"oneOf":[{"type":"integer"},{"minimum":2}]}`, []string{`1`, `2.5`}, []string{`3`}},
		{`{"not":{"type":"null"}}`, []string{`1`}, []string{`null`}},
		{`{"$defs":{"name":{"type":"string","maxLength":3}},"properties":{"a":{"$ref":"#/$defs/name"}}}`, []string{`{"a":"abc"}`}, []string{`{"a":"abcd"}`}},
		{`{"$defs":{"a/b~":{"type":"null"}},"$ref":"#/$defs/a~1b~0"}`, []string{`null`}, []string{`1`}},
		{`{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#"}}}}`, []string{`{"kids":[{"kids":[]}]}`}, []string{`{"kids":[1]}`}},
		{`{"properties":{"a":false}}`, []string{`{}`}, []string{`{"a":1}`}},
		{`true`, []string{`1`}, nil},
		{`{"title":"t","description":"d","$comment":"c","default":1,"examples":[1],"format":"email","deprecated":false,"readOnly":true,"writeOnly":false}`, []string{`"not an email"`}, nil},
		{`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`, []string{`{}`}, nil},
	}

	for _, c := range cases {
		s, err := prx.ParseSchema(json.RawMessage(c.schema))
		if err != nil {
			t.Errorf("%s: %v", c.schema, err)

			continue
		}

		for _, v := range c.fits {
			if err := s.Fits(json.RawMessage(v)); err != nil {
				t.Errorf("%s doesn't take %s: %v", c.schema, v, err)
			}
		}

		for _, v := range c.not {
			if err := s.Fits(json.RawMessage(v)); !errors.Is(err, prx.ErrFit) {
				t.Errorf("%s takes %s: %v", c.schema, v, err)
			}
		}
	}
}

// A schema that refers to itself without end, or whose combinations cost
// too much, refuses a value rather than check it forever; a value that
// isn't JSON fits nothing.
func TestSchemaFitsWithinBounds(t *testing.T) {
	loop, err := prx.ParseSchema(json.RawMessage(`{"$ref":"#"}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := loop.Fits(json.RawMessage(`1`)); !errors.Is(err, prx.ErrFit) {
		t.Errorf("a $ref to itself: %v", err)
	}

	costly, err := prx.ParseSchema(json.RawMessage(`{"$defs":{"a":{"anyOf":[{"$ref":"#/$defs/b"},{"$ref":"#/$defs/b"}]},"b":{"anyOf":[{"$ref":"#/$defs/c"},{"$ref":"#/$defs/c"}]},"c":{"anyOf":[{"type":"null"},{"type":"null"}]}},"not":{"items":{"$ref":"#/$defs/a"}}}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := costly.Fits(json.RawMessage(`[1,1,1]`)); err != nil {
		t.Errorf("a few combinations: %v", err)
	}

	many := "[" + strings.Repeat("null,", 200_000) + "null]"
	if err := costly.Fits(json.RawMessage(many)); !errors.Is(err, prx.ErrFit) || !strings.Contains(err.Error(), "costs too much") {
		t.Errorf("a check that costs too much reads as not refused: %v", err)
	}

	big := `{"a":"` + strings.Repeat("x", 1<<20) + `"}`

	branches, err := prx.ParseSchema(json.RawMessage(`{"items":{"anyOf":[` + strings.Repeat(`{"const":1},`, 99) + `{"const":1}]}}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := branches.Fits(json.RawMessage(`[` + strings.Repeat(big+",", 9) + big + `]`)); !errors.Is(err, prx.ErrFit) {
		t.Errorf("large values compared in many branches: %v", err)
	}

	integer, err := prx.ParseSchema(json.RawMessage(`{"type":"integer"}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := integer.Fits(json.RawMessage(strings.Repeat("9", 1001))); !errors.Is(err, prx.ErrFit) {
		t.Errorf("a number of too many digits: %v", err)
	}

	if err := loop.Fits(json.RawMessage("\"\xff\"")); !errors.Is(err, prx.ErrFit) {
		t.Errorf("invalid UTF-8: %v", err)
	}

	for _, dup := range []string{`{"a":1,"a":2}`, `{"a":1,"\u0061":2}`, `[{"b":{"c":1,"c":1}}]`} {
		if err := loop.Fits(json.RawMessage(dup)); !errors.Is(err, prx.ErrFit) || !strings.Contains(err.Error(), "duplicate") {
			t.Errorf("a value that names a key twice, %s: %v", dup, err)
		}
	}

	if err := loop.Fits(json.RawMessage(`{`)); !errors.Is(err, prx.ErrFit) {
		t.Errorf("not JSON: %v", err)
	}
}

// largeValues are schemas applied once to each part of values of nearly
// MaxOperationInput, which fit.
func largeValues() map[string][2]string {
	list := func(item string) string {
		n := (prx.MaxOperationInput - 20) / (len(item) + 1)

		return "[" + strings.Repeat(item+",", n-1) + item + "]"
	}

	var wide strings.Builder

	wide.WriteString("{")

	for i := 0; wide.Len() < prx.MaxOperationInput-32; i++ {
		if i > 0 {
			wide.WriteString(",")
		}

		fmt.Fprintf(&wide, `"k%d":%d`, i, i)
	}

	wide.WriteString("}")

	distinct := make([]string, 0, 130_000)
	for i := range 130_000 {
		distinct = append(distinct, strconv.Itoa(100_000+i))
	}

	return map[string][2]string{
		"integers in an object": {`{"type":"object","properties":{"xs":{"type":"array","items":{"type":"integer"}}}}`, `{"xs":` + list(`1`) + `}`},
		"numbers":               {`{"type":"array","items":{"type":"number"}}`, list(`1.5`)},
		"integers from 0":       {`{"type":"array","items":{"type":"integer","minimum":0}}`, list(`1`)},
		"a wide object":         {`{"type":"object","additionalProperties":{"type":"integer"}}`, wide.String()},
		"records": {
			`{"type":"array","items":{"type":"object","properties":{"a":{"type":"string","maxLength":10},"b":{"type":"integer"}},"required":["a","b"],"additionalProperties":false}}`,
			list(`{"a":"x","b":1}`),
		},
		"short strings":     {`{"type":"array","items":{"type":"string","maxLength":100}}`, list(`"some words"`)},
		"distinct integers": {`{"type":"array","uniqueItems":true,"items":{"type":"integer"}}`, "[" + strings.Join(distinct, ",") + "]"},
		"a long string":     {`{"type":"string","maxLength":2000000}`, `"` + strings.Repeat("x", prx.MaxOperationInput-2) + `"`},
	}
}

// A value of nearly MaxOperationInput that a few schemas apply to once
// each fits: the bound on a check's work refuses no such value.
func TestSchemaFitsLargeValues(t *testing.T) {
	for name, c := range largeValues() {
		if len(c[1]) > prx.MaxOperationInput {
			t.Fatalf("%s: %d bytes", name, len(c[1]))
		}

		s, err := prx.ParseSchema(json.RawMessage(c[0]))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if err := s.Fits(json.RawMessage(c[1])); err != nil {
			t.Errorf("%s, %d bytes: %v", name, len(c[1]), err)
		}
	}
}

// An error names where the value doesn't fit, a long key by its start and
// its length.
func TestSchemaFitsNamesWhere(t *testing.T) {
	s, err := prx.ParseSchema(json.RawMessage(`{"properties":{"a":{"items":{"additionalProperties":{"type":"string"}}}}}`))
	if err != nil {
		t.Fatal(err)
	}

	long := strings.Repeat("k", 100)

	err = s.Fits(json.RawMessage(`{"a":[{"x":"y"},{"` + long + `":1}]}`))
	if want := "at /a/1/" + strings.Repeat("k", 32) + "…(100 bytes): of another type than string"; !errors.Is(err, prx.ErrFit) || !strings.Contains(err.Error(), want) {
		t.Errorf("%v, want %s", err, want)
	}
}
