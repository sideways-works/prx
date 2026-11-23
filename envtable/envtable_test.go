package envtable_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/sideways-works/piperun/prx/envtable"
)

var rows = []envtable.Row{
	{Vars: []string{"AWS_ACCESS_KEY_ID"}, Name: "access_key", What: "A key for this step only", Secret: true, Writes: envtable.WritesWithWrite},
	{Vars: []string{"AWS_ENDPOINT_URL", "AWS_ENDPOINT_URL_S3"}, Name: "endpoint", What: "The address"},
	{Vars: []string{"NPM_CONFIG_USERCONFIG"}, Name: "npmrc", What: "An .npmrc", File: true, Secret: true, Writes: envtable.WritesAlways},
}

const want = "| Variable | What it holds | Secret | Writes |\n|---|---|---|---|\n" +
	"| `AWS_ACCESS_KEY_ID` | access_key: a key for this step only | yes | with write access |\n" +
	"| `AWS_ENDPOINT_URL`, `AWS_ENDPOINT_URL_S3` | endpoint: the address | no | no |\n" +
	"| `NPM_CONFIG_USERCONFIG` | a file: npmrc: an .npmrc | yes | yes |\n"

func TestATableHasARowPerValue(t *testing.T) {
	t.Parallel()

	if got := envtable.Table(rows); got != want {
		t.Fatalf("the table:\n%s\nwant\n%s", got, want)
	}
}

func TestACheckSaysWhatDiffers(t *testing.T) {
	t.Parallel()

	readme := "# s3\n\n" + envtable.Begin + "\n" + want + envtable.End + "\n\nmore\n"

	if err := envtable.Check(readme, rows); err != nil {
		t.Fatalf("a README as made: %v", err)
	}

	for name, c := range map[string]struct {
		readme string
		rows   []envtable.Row
		says   string
	}{
		"an edited row":    {strings.Replace(readme, "the address", "the URL", 1), rows, "row 4"},
		"no end marker":    {strings.Replace(readme, envtable.End, "", 1), rows, "no " + envtable.End},
		"no markers":       {"# s3\n", rows, "no " + envtable.Begin},
		"a variable twice": {readme, append(rows[:1:1], envtable.Row{Vars: []string{"AWS_ACCESS_KEY_ID"}, Name: "again"}), "AWS_ACCESS_KEY_ID is set by two values"},
	} {
		err := envtable.Check(c.readme, c.rows)
		if !errors.Is(err, envtable.ErrTable) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}

	out, err := envtable.Replace("a\n"+envtable.Begin+"\nold\n"+envtable.End+"\nb\n", rows)
	if err != nil || out != "a\n"+envtable.Begin+"\n"+want+envtable.End+"\nb\n" {
		t.Fatalf("replacing: %q %v", out, err)
	}
}
