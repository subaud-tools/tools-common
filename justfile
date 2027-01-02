# ---- .tools family standard: identical in every family repo ----------------
# `just verify` is what CI runs, but for the race check: this tool's `prepare` (files the build
# needs, e.g. an embedded asset), the family gate (tools-actions go-ci, at the
# version .github/workflows/ci.yml pins), then this tool's `verify-extra`.
# The pre-push hook (lefthook.yml) runs it too. The race check about doubles the
# work, so it runs in CI; `RACE=true just gate` runs it here.
set shell := ["bash", "-euo", "pipefail", "-c"]

default: verify

verify: prepare gate verify-extra

# Everything: verify plus this tool's slow checks (browser, containers), which
# CI runs as their own required jobs.
verify-all: verify verify-slow

# The family Go gate: gofmt, vet, golangci-lint (family config), tests,
# cross-build. Fetched once per tools-actions version into ~/.cache.
gate:
    #!/usr/bin/env bash
    set -euo pipefail
    v="$(grep -oE 'go-ci@v[0-9]+\.[0-9]+\.[0-9]+' .github/workflows/ci.yml | head -1 | cut -d@ -f2)"
    f="${XDG_CACHE_HOME:-$HOME/.cache}/tools-actions/$v/go-ci/local.sh"
    [ -f "$f" ] || { mkdir -p "$(dirname "$f")"; curl -fsSL "https://raw.githubusercontent.com/subaud-tools/tools-actions/$v/go-ci/local.sh" -o "$f"; }
    bash "$f"

fmt:
    gofmt -w $(git ls-files '*.go')

# ---- tools-common ----
# The browser tests use chrome-headless-shell on macOS: the full Chrome app
# registers with macOS on every launch and flickers in the Dock while they run.
# An explicit KIT_CHROME wins; elsewhere the tests find Chrome on PATH.
headless_shell := env_var_or_default("XDG_CACHE_HOME", home_directory() / ".cache") / "tools-common" / "chrome-headless-shell"
export KIT_CHROME := env_var_or_default("KIT_CHROME", if os() == "macos" { headless_shell / "chrome-headless-shell" } else { "" })

# What the gate needs that is not committed (built before the gate): on macOS,
# chrome-headless-shell, installed once into the cache behind a fixed-path
# wrapper. Not a symlink: Chrome finds its data files from the path it was
# started by, and through a link it exits at once (icudtl.dat not found).
prepare:
    #!/usr/bin/env bash
    set -euo pipefail
    [ "$(uname)" = Darwin ] || exit 0
    d="{{headless_shell}}"
    [ -x "$d/chrome-headless-shell" ] && exit 0
    bin="$(npx -y @puppeteer/browsers install chrome-headless-shell@stable --path "$d/browsers" | tail -1 | cut -d' ' -f2-)"
    printf '#!/bin/sh\nexec "%s" "$@"\n' "$bin" > "$d/chrome-headless-shell"
    chmod +x "$d/chrome-headless-shell"

# Slow checks CI runs as their own job: the localweb/page kit's JS suites, run
# in headless Chrome (KIT_BROWSER=required fails if no browser is found), and
# localweb/page/build's files in a scratch tool (npm ci, eslint, its probe).
# The root gate's `go test` skips them, and splitpage's browser suite, because
# KIT_BROWSER is unset there. Then splitpage's page: its TypeScript checks and
# tests, its committed assets equal to a fresh build of splitpage/web (nothing
# at runtime needs node), and its browser suite.
verify-slow:
    #!/usr/bin/env bash
    set -euo pipefail
    (cd localweb/page && KIT_BROWSER=required go test ./...)
    (cd splitpage/web && npm ci && npm run typecheck && npm test && npm run build)
    if ! git diff --quiet -- splitpage/assets || [ -n "$(git ls-files --others --exclude-standard -- splitpage/assets)" ]; then
        echo "splitpage/assets differs from a build of splitpage/web; run npm run build there and commit it."
        git diff -- splitpage/assets | head -40
        exit 1
    fi
    KIT_BROWSER=required go test ./splitpage/...

# The kit's parts to look at, with its files read from this checkout at every
# load: prints the address and runs until Ctrl-C.
demo:
    SUBAUD_KIT_DIR="$PWD/localweb/page/assets" go run ./localweb/page/demo

# The kit's rules about a person's words, secrets, sign-in and questions before
# deleting, tested in node with no page (no npm install).
kit-tests:
    node --test 'localweb/page/testdata/*.test.mjs'

# Checks beyond the root Go gate (CI runs this too): the root module must stay
# stdlib-only, and the separate sqlitedb, threadstore, mermaidkit and store modules (own
# go.mod and <module>/vX.Y.Z tags, so the gate's ./... never reaches them) get
# the family gate's Go checks.
verify-extra:
    #!/usr/bin/env bash
    set -euo pipefail
    # A tool that imports tools-common must never pull in a third-party module.
    deps="$(go list -m all | tail -n +2)"
    if [ -n "$deps" ]; then echo "root module gained dependencies:"; echo "$deps"; exit 1; fi
    just kit-tests
    # sqlitedb, threadstore, mermaidkit and store are their own modules: gofmt, vet, race tests, build.
    for m in sqlitedb threadstore mermaidkit store; do
        (
            cd "$m"
            test -z "$(gofmt -l .)" || { gofmt -l .; echo "gofmt needed in $m; run just fmt"; exit 1; }
            go vet ./...
            go test -race ./...
            go build ./...
        )
    done
