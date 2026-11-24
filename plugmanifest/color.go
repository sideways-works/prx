package plugmanifest

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Color is the fill a plugin's nodes draw their icon on, for a light and a
// dark color scheme, each #rrggbb, either alone standing in for both; or
// Transparent, the string transparent, for none. Its JSON keys are the
// field names, as kept listings and installs hold them.
type Color struct {
	Light       string `json:"Light"`       //nolint:tagliatelle // kept listings' keys
	Dark        string `json:"Dark"`        //nolint:tagliatelle // kept listings' keys
	Transparent bool   `json:"Transparent"` //nolint:tagliatelle // kept listings' keys
}

// The themes' inks a node's fill must hold its text and icon against.
const (
	InkLight = "#15110d"
	InkDark  = "#fff4e2"
	// MinContrast is what a fill holds against its theme's ink.
	MinContrast = 4.5
)

const colorTransparent = "transparent"

// The color schemes a logo and a color name.
const (
	light = "light"
	dark  = "dark"
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const colorTakes = `the string transparent, or a mapping of light and dark, each "#rrggbb"`

func colorOf(n *yaml.Node) (Color, error) {
	if n.Kind == yaml.ScalarNode {
		if n.Value != colorTransparent {
			return Color{}, fmt.Errorf("line %d: %s", n.Line, colorTakes) //nolint:err113 // says what it takes
		}

		return Color{Transparent: true}, nil
	}

	var c Color

	err := fields(n, colorTakes, []string{light, dark}, func(k string, v *yaml.Node) error {
		s, err := scalar(v, k+`: a color as "#rrggbb"`)
		if err != nil {
			return err
		}

		if !hexColor.MatchString(s) {
			return fmt.Errorf("%s %q: a color as #rrggbb, six hex digits", k, s) //nolint:err113 // says what it takes
		}

		if k == light {
			c.Light = s
		} else {
			c.Dark = s
		}

		return nil
	})
	if err != nil {
		return Color{}, err
	}

	if c.IsZero() {
		return Color{}, fmt.Errorf("line %d: %s, not empty", n.Line, colorTakes) //nolint:err113 // says what it takes
	}

	return c, nil
}

// UnmarshalYAML reads a color as the manifest's color key takes it.
func (c *Color) UnmarshalYAML(n *yaml.Node) error {
	v, err := colorOf(n)
	if err != nil {
		return err
	}

	*c = v

	return nil
}

// IsZero tells whether it names no color.
func (c Color) IsZero() bool { return c == Color{} }

// ForLight is the color for a light color scheme: Light, or else Dark.
func (c Color) ForLight() string {
	if c.Light != "" {
		return c.Light
	}

	return c.Dark
}

// ForDark is the color for a dark color scheme: Dark, or else Light.
func (c Color) ForDark() string {
	if c.Dark != "" {
		return c.Dark
	}

	return c.Light
}

// Refusal says why c can't fill its nodes' tiles, or "": each theme's must
// hold that theme's ink at MinContrast; transparent and none hold nothing.
func (c Color) Refusal() string {
	if c.IsZero() || c.Transparent {
		return ""
	}

	for _, t := range []struct{ theme, fill, ink string }{{light, c.ForLight(), InkLight}, {dark, c.ForDark(), InkDark}} {
		if !hexColor.MatchString(t.fill) {
			return fmt.Sprintf("the %s theme's %q is no #rrggbb color", t.theme, t.fill)
		}

		if r := Contrast(t.fill, t.ink); r < MinContrast {
			return fmt.Sprintf("the %s theme's %s shows its nodes' text and icon at %.1f:1 against %s; at least %.1f:1", t.theme, t.fill, r, t.ink, MinContrast)
		}
	}

	return ""
}

// Luminance is WCAG's relative luminance of a #rrggbb color.
func Luminance(hex string) float64 {
	var c [3]float64

	for i := range 3 {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8) //nolint:errcheck // a #rrggbb color
		c[i] = float64(v) / 255

		if c[i] <= 0.03928 {
			c[i] /= 12.92
		} else {
			c[i] = math.Pow((c[i]+0.055)/1.055, 2.4)
		}
	}

	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

// Contrast is WCAG's contrast ratio of two #rrggbb colors.
func Contrast(a, b string) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}

	return (la + 0.05) / (lb + 0.05)
}
