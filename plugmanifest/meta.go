package plugmanifest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Schema is a meta plugin's message: the JSON Schema files of the message
// and of its answer, each a file of the plugin's directory.
type Schema struct {
	Message string
	Answer  string
}

// MaxAckTimeout bounds a meta plugin's ack_timeout.
const MaxAckTimeout = 15 * time.Minute

// Permission is one thing a plugin lets people do: its name (topic:action),
// what it allows, and the lowest of the host's roles that holds it, empty
// for none. prx gives the role's name no meaning: the host's [Roles] do.
type Permission struct {
	Name        string
	Description string
	Default     string
}

// Roles are how a host reads a permission's default. Order is the roles
// it grants, lowest first; a role holds what its own default names and
// every default below it. As maps the other names a manifest may give to
// one of Order, or to "" for none: a plugin written for another host may
// name a role this host doesn't grant, such as a token kind rather than a
// person's role. The names are the host's own, opaque to prx. A default
// that is in neither is refused; the zero Roles refuses every default.
type Roles struct {
	Order []string
	As    map[string]string
}

// Role is the host's role a default names: itself when Order holds it,
// else what As maps it to, "" for none. ok is false for a name the host
// doesn't take.
func (r Roles) Role(name string) (role string, ok bool) {
	if slices.Contains(r.Order, name) {
		return name, true
	}

	role, ok = r.As[name]
	if ok && role != "" && !slices.Contains(r.Order, role) {
		return "", false
	}

	return role, ok
}

// Refusal says which permissions' defaults r doesn't take, or nil.
func (r Roles) Refusal(perms []Permission) error {
	var bad []string

	for _, p := range perms {
		if _, ok := r.Role(p.Default); p.Default != "" && !ok {
			bad = append(bad, fmt.Sprintf("%q: its default %q is none of the host's roles (%s)", p.Name, p.Default, strings.Join(r.Order, ", ")))
		}
	}

	if len(bad) > 0 {
		return fmt.Errorf("%w: %s", ErrPermission, strings.Join(bad, "; "))
	}

	return nil
}

// Holds says whether role, one of Order, holds p by default: p's default
// names a role of the host's, and role is it or above it. A default
// mapped to none is held by no role.
func (r Roles) Holds(role string, p Permission) bool {
	def, ok := r.Role(p.Default)
	if !ok || def == "" {
		return false
	}

	have, need := slices.Index(r.Order, role), slices.Index(r.Order, def)

	return have >= 0 && have >= need
}

// MaxPermissionDescription bounds a permission's description.
const MaxPermissionDescription = 200

// ErrPermission is a permission declaration refused.
var ErrPermission = errors.New("permission")

var (
	nameRE       = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	permissionRE = regexp.MustCompile(`^[a-z-]+:[a-z-]+$`)
)

func schemasOf(n *yaml.Node) (map[string]Schema, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: a mapping of messages by name, each {message, answer}", n.Line) //nolint:err113 // says what it takes
	}

	out := map[string]Schema{}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		if _, ok := out[k.Value]; ok || !nameRE.MatchString(k.Value) {
			return nil, fmt.Errorf("line %d: %q: a message's name, lower-case words joined by dashes, once", k.Line, k.Value) //nolint:err113 // says what it takes
		}

		var s Schema

		err := fields(v, k.Value+": a mapping of message and answer", []string{"message", "answer"}, func(f string, fv *yaml.Node) error {
			p, err := scalar(fv, f+": a file of the plugin's directory")
			if f == "message" {
				s.Message = p
			} else {
				s.Answer = p
			}

			return err
		})
		if err != nil {
			return nil, err
		}

		if !LocalPath(s.Message) || !LocalPath(s.Answer) {
			return nil, fmt.Errorf("line %d: %s: its message and answer, each a file of the plugin's directory", k.Line, k.Value) //nolint:err113 // says what it takes
		}

		out[k.Value] = s
	}

	return out, nil
}

func ackTimeoutOf(n *yaml.Node) (string, error) {
	s, err := scalar(n, "a Go duration, such as 30s")
	if err != nil {
		return "", err
	}

	if d, err := time.ParseDuration(s); err != nil || d <= 0 || d > MaxAckTimeout {
		return "", fmt.Errorf("%q: a Go duration above zero and up to %s, such as 30s", s, MaxAckTimeout) //nolint:err113 // says what it takes
	}

	return s, nil
}

func permissionsOf(n *yaml.Node) ([]Permission, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("line %d: a list of {name, description, default}", n.Line) //nolint:err113 // says what it takes
	}

	out := make([]Permission, 0, len(n.Content))

	for i, item := range n.Content {
		var p Permission

		err := fields(item, "a mapping of name, description and default", []string{"name", "description", "default"}, func(k string, v *yaml.Node) error {
			s, err := scalar(v, k+": a string")

			switch k {
			case "name":
				p.Name = s
			case "description":
				p.Description = s
			default:
				p.Default = s
			}

			return err
		})
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}

		if err := p.Check(); err != nil {
			return nil, fmt.Errorf("line %d: [%d]: %w", item.Line, i, err)
		}

		if slices.ContainsFunc(out, func(o Permission) bool { return o.Name == p.Name }) {
			return nil, fmt.Errorf("line %d: [%d]: %w: %q is named twice", item.Line, i, ErrPermission, p.Name)
		}

		out = append(out, p)
	}

	return out, nil
}

// Check says what's wrong with a permission declaration on its own, or
// nil. A default is checked for its form alone, since only a host knows
// its roles: [Read] checks it against them.
func (p Permission) Check() error {
	switch {
	case !permissionRE.MatchString(p.Name):
		return fmt.Errorf("%w: %q: written topic:action, lower-case letters and hyphens", ErrPermission, p.Name)
	case strings.TrimSpace(p.Description) == "" || len(p.Description) > MaxPermissionDescription:
		return fmt.Errorf("%w: %q needs a description of at most %d characters", ErrPermission, p.Name, MaxPermissionDescription)
	case p.Default != "" && !nameRE.MatchString(p.Default):
		return fmt.Errorf("%w: %q: its default %q is a role's name, lower-case words joined by dashes", ErrPermission, p.Name, p.Default)
	default:
		return nil
	}
}
