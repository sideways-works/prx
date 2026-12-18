# Changelog

prx's three modules (`prx`, `prx/lint`, `prx/plugmanifest`) share one
version line.

## v0.2.0 (unreleased)

### Roles are the host's

- `plugmanifest.Roles` is a host's ordered role list, lowest first.
  `plugmanifest.Read` takes it and refuses a permission whose default it
  doesn't list. prx gives role names no meaning.
- `plugmanifest.Roles.Holds(role, permission)` says whether a role holds a
  permission by default.
- `plugmanifest.Extensions` and `Permission.Check` check a default's form
  alone: lower-case words joined by dashes.
- Breaking: `plugmanifest.Roles` was a fixed list of shipped roles
  (`display`, `viewer`, `developer`, `operator`, `maintainer`, `admin`).
  It is now the type of the list the host passes in.

Migrating a host:

- Pass your roles to `plugmanifest.Read(kind, extra, roles)`, lowest
  first. A nil list refuses every default.
- List every role name you take from manifests, including names you grant
  to no one. A host with no wall-board token lists `display` and maps it to
  nothing, or maps it to its own board token.
- If you checked a permission's default against `plugmanifest.Roles`, use
  `Roles.Holds` with your own list.
