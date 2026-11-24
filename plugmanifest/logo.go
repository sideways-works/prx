package plugmanifest

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Logo is the image a listing shows of a plugin, for a light and a dark
// color scheme: each a file of the plugin's directory or an https URL.
// The string form sets Light alone; either alone stands in for both.
type Logo struct {
	Light string
	Dark  string
}

// MaxLogoURL bounds a logo's URL.
const MaxLogoURL = 2048

var relPath = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)

// LocalPath tells whether p is a path within a directory: relative, without
// .. or . parts.
func LocalPath(p string) bool {
	if !relPath.MatchString(p) {
		return false
	}

	return !slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return s == ".." || s == "." })
}

// LogoURL tells whether logo is an https URL rather than a file.
func LogoURL(logo string) bool {
	u, err := url.Parse(logo)

	return err == nil && len(logo) <= MaxLogoURL && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Opaque == ""
}

const logoTakes = `a string, such as "logo.svg", or a mapping of light and dark`

// logoForm reads a logo's form alone: a string, or a mapping of light and dark.
func logoForm(n *yaml.Node) (Logo, error) {
	var l Logo

	if n.Kind == yaml.ScalarNode {
		s, err := scalar(n, logoTakes)
		l.Light = s

		return l, err
	}

	err := fields(n, logoTakes, []string{light, dark}, func(k string, v *yaml.Node) error {
		s, err := scalar(v, k+": a file or an https URL")
		if k == light {
			l.Light = s
		} else {
			l.Dark = s
		}

		return err
	})

	return l, err
}

// logoOf reads the manifest's logo: its form, and each a file of the
// plugin's directory or an https URL.
func logoOf(n *yaml.Node) (Logo, error) {
	l, err := logoForm(n)
	if err != nil {
		return Logo{}, err
	}

	for _, f := range []struct{ key, logo string }{{light, l.Light}, {dark, l.Dark}} {
		switch {
		case f.logo == "" || LocalPath(f.logo):
		case strings.Contains(f.logo, "://"):
			if !LogoURL(f.logo) {
				return Logo{}, fmt.Errorf("%s %q: an https URL with a host and no user or password, at most %d bytes", f.key, f.logo, MaxLogoURL) //nolint:err113 // says what it takes
			}
		default:
			return Logo{}, fmt.Errorf("%s %q: a file of the plugin's directory, without .. or ., or an https URL", f.key, f.logo) //nolint:err113 // says what it takes
		}
	}

	if l.IsZero() {
		return Logo{}, fmt.Errorf("line %d: %s, not empty", n.Line, logoTakes) //nolint:err113 // says what it takes
	}

	return l, nil
}

// UnmarshalYAML reads a logo's form, a string or a mapping of light and
// dark; where each may point is its reader's to check.
func (l *Logo) UnmarshalYAML(n *yaml.Node) error {
	v, err := logoForm(n)
	if err != nil {
		return err
	}

	*l = v

	return nil
}

// IsZero tells whether there is no logo.
func (l Logo) IsZero() bool { return l == Logo{} }

// ForLight is the logo for a light color scheme: Light, or else Dark.
func (l Logo) ForLight() string {
	if l.Light != "" {
		return l.Light
	}

	return l.Dark
}

// ForDark is the logo for a dark color scheme: Dark, or else Light.
func (l Logo) ForDark() string {
	if l.Dark != "" {
		return l.Dark
	}

	return l.Light
}

// Files are the logos named, each once.
func (l Logo) Files() []string {
	var out []string

	for _, f := range []string{l.Light, l.Dark} {
		if f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}

	return out
}
