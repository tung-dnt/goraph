# goraph lint

A golangci-lint v2 module plugin with goraph's per-package rules. It reports, only in leaf packages (`internal/<domain>/commands`, `internal/<domain>/queries`):

- `ARC-021`: an `init` function, or a `//go:linkname` directive.
- `CON-008`: package-level `var` declarations. Constants, local variables and methods named `init` are fine.

Test files and generated files are skipped.

## Use

`.custom-gcl.yml`:

```yaml
version: v2.14.0
name: golangci-lint-goraph
destination: ./tmp
plugins:
  - module: github.com/tung-dnt/goraph/lint
    import: github.com/tung-dnt/goraph/lint
    version: v0.1.0
```

Build with `golangci-lint custom`, then enable it in `.golangci.yml`:

```yaml
version: "2"
linters:
  enable: [goraph]
  settings:
    custom:
      goraph:
        type: module
        description: goraph leaf-package rules
        settings:
          leaf_packages:
            - /internal/[^/]+/(commands|queries)$
```

## Settings

`leaf_packages`: regexes matched against the package import path. A package matching any of them is a leaf. Default: `/internal/[^/]+/(commands|queries)$`. An invalid regex or an unknown setting is an error.
