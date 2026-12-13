# Versioning Policy

This project follows [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).

- **Source of truth:** the [`VERSION`](./VERSION) file holds `MAJOR.MINOR.PATCH`.
- **Git tags:** prefix the version with `v`, for example `v0.1.0`.
- **Changelog:** every release moves its entries from `Unreleased` to a dated
  version section in [`CHANGELOG.md`](./CHANGELOG.md).

## What the numbers mean

| Bump | When |
|---|---|
| **MAJOR** | An incompatible change to the public Go API (exported types, functions, or semantics consumers rely on). |
| **MINOR** | New backward-compatible functionality (new functions, options, or packages). |
| **PATCH** | Backward-compatible bug fixes, performance work, or documentation. |

While the project is **pre-1.0** (`0.y.z`), the public API is deliberately
unstable: a MINOR bump may include an incompatible change, and the changelog
must call it out. `1.0.0` is the first stable-API release.

Pre-releases use SemVer pre-release identifiers: `v1.0.0-rc.1`,
`v1.0.0-beta.1`. They sort before the final release and are opt-in for
consumers.

## Go module tags

The module path is `github.com/The-A-Suite/calc-go-engine`.

- `v0.x.y` and `v1.x.y` tags are valid for this module path.
- A **major version 2 or later requires a `/v2` (or higher) suffix in the module
  path**, per the Go modules rule. We therefore treat a `2.0.0` bump as a
  deliberate, coordinated change: update the module path, imports, and tag.
- Tag the repository root (where `go.mod` lives); do not tag subdirectories.
- Annotated tags are preferred: `git tag -a vX.Y.Z -m "vX.Y.Z"`.

## Mapping to the engine roadmap

The internal roadmap uses capability levels named **v1–v5** (compute core,
function parity, dynamic arrays, concurrency, file fidelity). Those names are
**not** module major versions; they map onto backward-compatible MINOR releases:

| Roadmap capability level | First module release |
|---|---|
| Pre-v1 development | `0.x.y` (current: `0.1.0`) |
| v1 — compute core gate | `1.0.0` |
| v2 — reference breadth & function parity | `1.1.0` |
| v3 — dynamic arrays & modern Excel | `1.2.0` |
| v4 — concurrency & performance | `1.3.0` |
| v5 — file fidelity, structure & what-if | `1.4.0` |
| Production-readiness hardening | `1.5.0` |

If a release must break the public API, it becomes `2.0.0` (with the module-path
change described above) rather than being hidden inside a MINOR bump.

## Release checklist

1. `go vet ./...`
2. `go test ./...`
3. `go test -race ./...`
4. Update `VERSION` and move the changelog's `Unreleased` entries into a dated
   version section.
5. Commit the release state.
6. Create the annotated tag: `git tag -a vX.Y.Z -m "vX.Y.Z"`.
7. Push the commit and tag: `git push origin main --tags`.
8. Optionally verify consumption:
   `go get github.com/The-A-Suite/calc-go-engine@vX.Y.Z`.
