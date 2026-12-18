# Changelog

prx's three modules (`prx`, `prx/lint`, `prx/plugmanifest`) share one
version line.

## v0.2.0 (unreleased)

### Roles are the host's

- `plugmanifest.Roles` is how a host reads a permission's default:
  `Order`, the roles it grants, lowest first, and `As`, other names it
  takes, each mapped to one of its roles or to "" for none. prx gives role
  names no meaning.
- `plugmanifest.Read(kind, extra, roles)` refuses a default the host
  doesn't take. The zero `Roles` refuses every default.
- `Roles.Holds(role, permission)` says whether a role holds a permission
  by default; `Roles.Role(name)` is the host's role a default names.
- `plugmanifest.Extensions` and `Permission.Check` check a default's form
  alone: lower-case words joined by dashes.
- Breaking: `plugmanifest.Roles` was a fixed list of shipped roles
  (`display`, `viewer`, `developer`, `operator`, `maintainer`, `admin`).

Migrating a host:

- Pass your roles to `plugmanifest.Read(kind, extra, roles)`, `Order`
  lowest first.
- Map each name you take that isn't a role of yours in `As`: a host
  without a wall-board token maps `display` to "" (held by no one), or to
  its own board token's role.
- If you checked a permission's default against the old list, use
  `roles.Holds` with your own.
