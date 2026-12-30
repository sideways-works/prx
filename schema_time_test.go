//go:build unix

package prx_test

import (
	"encoding/json"
	"math"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sideways-works/prx"
)

// worstCases are schemas of at most MaxSchemaBytes and values of at most
// MaxOperationInput that make a check do as much work as it can.
func worstCases(t *testing.T) map[string][2]string {
	t.Helper()

	many := func(schema string, size int) string {
		n := (size - 20) / (len(schema) + 1)

		return strings.Repeat(schema+",", n-1) + schema
	}
	fill := func(item string) string {
		n := (prx.MaxOperationInput - 2) / (len(item) + 1)

		return "[" + strings.Repeat(item+",", n-1) + item + "]"
	}

	keys := make([]string, 0, 70_000)
	for i := range 70_000 {
		keys = append(keys, `"k`+strconv.Itoa(i)+`":1`)
	}

	wide := "{" + strings.Join(keys, ",") + "}"
	names := make([]string, 0, 5000)

	for i := range 5000 {
		names = append(names, `"k`+strconv.Itoa(i)+`"`)
	}

	var defs strings.Builder

	defs.WriteString(`{"$defs":{`)

	for i := range 40 {
		next := strconv.Itoa(i + 1)
		defs.WriteString(`"d` + strconv.Itoa(i) + `":{"anyOf":[{"$ref":"#/$defs/d` + next + `"},{"$ref":"#/$defs/d` + next + `"}]},`)
	}

	defs.WriteString(`"d40":{"type":"null"}},"$ref":"#/$defs/d0"}`)

	return map[string][2]string{
		"branches over a wide object":     {`{"anyOf":[` + many(`{"additionalProperties":true}`, prx.MaxSchemaBytes) + `]}`, wide},
		"empty branches over one":         {`{"anyOf":[` + many(`{}`, prx.MaxSchemaBytes) + `]}`, wide},
		"required names in branches":      {`{"anyOf":[` + many(`{"required":[`+strings.Join(names[:20], ",")+`]}`, prx.MaxSchemaBytes) + `]}`, wide},
		"many required names":             {`{"required":[` + strings.Join(names, ",") + `]}`, wide},
		"branches of an exponential tree": {defs.String(), `null`},
		"unique items in branches":        {`{"anyOf":[` + many(`{"uniqueItems":true}`, prx.MaxSchemaBytes) + `]}`, fill(`[1,2]`)},
		"items in branches":               {`{"anyOf":[` + many(`{"items":{"minimum":0}}`, prx.MaxSchemaBytes) + `]}`, fill(`1`)},
		"a long string in branches":       {`{"anyOf":[` + many(`{"maxLength":1}`, prx.MaxSchemaBytes) + `]}`, `"` + strings.Repeat("x", prx.MaxOperationInput-2) + `"`},
		"a long string's const":           {`{"anyOf":[` + many(`{"const":"x"}`, prx.MaxSchemaBytes) + `]}`, `"` + strings.Repeat("x", prx.MaxOperationInput-2) + `"`},
		"long numbers in branches": {
			`{"items":{"anyOf":[` + many(`{"multipleOf":0.7}`, prx.MaxSchemaBytes-20) + `]}}`,
			fill(strings.Repeat("7", 990) + "e-400"),
		},
		"long integers in branches": {
			`{"items":{"anyOf":[` + many(`{"type":"integer"}`, prx.MaxSchemaBytes-20) + `]}}`,
			fill(strings.Repeat("7", 990) + "e400"),
		},
		"failing branches at a long key": {
			`{"anyOf":[` + many(`{"additionalProperties":{"type":"string"}}`, prx.MaxSchemaBytes) + `]}`,
			`{"` + strings.Repeat("k", prx.MaxOperationInput-8) + `":1}`,
		},
		"failing branches under deep long keys": {
			`{"$defs":{"n":{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/$defs/n"},` + many(`{"type":"string"}`, prx.MaxSchemaBytes-120) + `]}}},"$ref":"#/$defs/n"}`,
			strings.Repeat(`{"`+strings.Repeat("k", 12<<10)+`":`, 40) + `{}` + strings.Repeat("}", 40),
		},
		"a deep value": {`{"items":{"$ref":"#"}}`, strings.Repeat("[", 5000) + strings.Repeat("]", 5000)},
	}
}

// cpu is the process's CPU time so far.
func cpu(t *testing.T) time.Duration {
	t.Helper()

	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}

	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// cpuOf is the CPU time f takes, after a collection so that none of the
// garbage before it is counted.
func cpuOf(t *testing.T, f func()) time.Duration {
	t.Helper()

	runtime.GC()

	start := cpu(t)

	f()

	return cpu(t) - start
}

// reference is a fixed workload outside prx: decoding a value at
// MaxOperationInput with encoding/json. A machine that is slower, or
// loaded, takes longer over it in the same measure as over a check.
func reference(t *testing.T) func() {
	t.Helper()

	item := `{"k":[1,2.5,"x"]},`
	doc := []byte("[" + strings.Repeat(item, (prx.MaxOperationInput-2)/len(item)-1) + "{}]")

	return func() {
		var v any
		if err := json.Unmarshal(doc, &v); err != nil {
			t.Fatal(err)
		}
	}
}

// fitsBudget is how many references a check may take: the slowest case
// takes under two, so one three times slower fails on any machine.
const fitsBudget = 4

// However a schema and a value are made, within their bounds, checking
// one against the other takes at most fitsBudget references, timed beside
// it. A case over it is timed again, up to five times in all, and judged
// by the fastest of each, so a burst of other work doesn't fail it.
func TestSchemaFitsInLittleTime(t *testing.T) {
	cases := worstCases(t)
	for name, c := range largeValues() {
		cases["fitting: "+name] = c
	}

	ref := reference(t)

	for name, c := range cases {
		if len(c[0]) > prx.MaxSchemaBytes || len(c[1]) > prx.MaxOperationInput {
			t.Fatalf("%s: a schema of %d bytes, a value of %d", name, len(c[0]), len(c[1]))
		}

		s, err := prx.ParseSchema(json.RawMessage(c[0]))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		took, base := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)

		for try := 0; try < 5 && (try == 0 || took > fitsBudget*base); try++ {
			base = min(base, cpuOf(t, ref))
			took = min(took, cpuOf(t, func() {
				// the error written out, as a host logs it
				if err = s.Fits(json.RawMessage(c[1])); err != nil {
					_ = err.Error()
				}
			}))
		}

		t.Logf("%s: refused %v, %v of CPU, %.2f references of %v", name, err != nil, took, float64(took)/float64(base), base)

		if took > fitsBudget*base {
			t.Errorf("%s took %v of CPU, more than %d references of %v", name, took, fitsBudget, base)
		}
	}
}
