# tools-common

The shared CLI foundation for the [.tools](https://subaud.tools) family
(kempt, muster, galley, tackle). It factors the three things every family
binary hand-rolls: **version reporting**, **self-update** from the family
`/dl` download standard, and **command dispatch**.

One module, **stdlib-only** (no external dependencies): the root package `tools`
(CLI foundation and small helpers) plus focused subpackages, each importable on
its own. Subpackages never import each other, except `pageserve`, which is the
shell built on `channelmcp`, `harness`, `localweb` and `skills`, and
`splitpage`, built on `localweb` and `pageserve`; `localweb`
imports only the root, and `localweb/page` imports nothing from the module.

A tool's server and page follow [`PAGE-STANDARD.md`](PAGE-STANDARD.md): each rule and the part that delivers it.

| Import | What |
|---|---|
| `tools-common` (package `tools`) | CLI foundation (`App`, `Command`, help/man/`commands --json`, `ExitError`, version, self-update); `WriteFileAtomic`, `PIDAlive`, `ConfigDir`/`StateDir`/`CacheDir`/`DataDir`/`EnsureDir` |
| `tools-common/channelmcp` | claude/channel stdio server (newline-delimited JSON-RPC 2.0); `Pusher`, and `Lines`, which prints each event as a JSON line for `<tool> watch`; `Handler.OnReport` receives a harness's held/landed/turn_ended reports (`notifications/channels/report`) for the token in an event's `report` meta key, its activity, and its pending wake-ups (`wakeups`, read back with `ParseWakeups`), and `ReportCommand(deliver)` is the `<tool> report held <token>` / `report landed <token>` / `report turn-ended` command the plugin runs, delivering to the tool's server through the tool's own callback; `Schema`, `Pretty` and `OneLine`, a tool's input schema, indented JSON answer and one-line error; `ReplyTool(tool)` is a Send tool's `<tool>_reply` (cull's and sift's description and `ReplySchema`), and `Reply(ctx, tool, do, session, ids, state, text)` its handler, posting to serve's `/api/agent/reply` through `do` (`pageserve.Client.Do`) and passing a 409's reason on alone |
| `tools-common/harness` | session identity: the family resolution rule over `CLAUDE_CODE_SESSION_ID`, `AGENT_SESSION_ID`, `AGENT_SESSION_CHILD`; `Capture.IsClaude` |
| `tools-common/msgstate` | the page-message lifecycle: `State` (seven states, `Values()` for a wire generator's union), `Label`, `Final`, `Allowed(from, to)` |
| `tools-common/guide` | the family guide's text, embedded in every binary: a section per tool, how they fit together, the getting-started walks and the three family skills; see [The family guide](#the-family-guide-guide) |
| `tools-common/claudeplugin` | renders a tool's Claude Code plugin (manifest, `.mcp.json`, the mod that runs `<tool> watch` and reports back with `<tool> report`) from one template; `AssertCurrent` keeps a repo's copy equal to it; `Spec.NoMod` leaves the mod out, for a tool with tools and no events, and `Spec.NoServer` the server too, for one with only skills; `Tools` lists the family's plugins and `Published` the marketplace's; `ToolPlugin` adds a tool's skills to its plugin for its release, and `WithoutPlugin` takes what the plugin brings out of that release's setup |
| `tools-common/localweb` | loopback local-page server: per-launch token, rebinding/CSRF guards, remembered port, `OpenBrowser`, `CanShare`/`PutFile` (a file on the macOS clipboard); `PublicDomain`, `PublicHome`, `PublicOrigin(tool)` and `PublicTool(address)` read `PAGE_PUBLIC_DOMAIN`, which on a hosted workspace puts each tool's page at `https://<tool>.<domain>`, and `PAGE_PUBLIC_HOME`, the one tool whose page is the bare `https://<domain>` (unset, nothing changes) |
| `tools-common/localweb/page` | the galley-style page kit: tokens, bar, list panel, reading-column components, keyboard layer, API and live clients, served under `/_kit/` |
| `tools-common/pageserve` | the server behind a tool's page, found and driven by its channel: `Live` entries (one JSON file per open page, with `Claim` by an owner session, session presence, `Inspect`'s problems; a one-page tool's `serve.json` through `Running`/`Advertise`/`Withdraw`), an entry's `Loopback()` the address every caller on the machine uses (`Local`; `URL` and `Base` are the public page when `PAGE_PUBLIC_DOMAIN` is set, and `PageURL(tool, url)` turns a loopback page URL into the one a tool hands out), the `Events` log behind `/api/events` and `/api/poll`, `Run` (the serve process, `/api/stop` by token header only, the server defaults, `OnStop`), `Show` (a page in the session's Chrome window, else a tab), `Process.Start`/`Ensure` and `Stop`, the channel's `Client` and `Channel` (presence, the event stream and the claim, reports), `WaitOne` (one Send, for a `wait` command) from a tool's `Spec`, and the `serve`, `channel`, `watch`, `report` and `skills` commands. `pageserve/conformance` is the test a tool's CI runs against its server |
| `tools-common/hookconfig` | exact owned Claude command-hook reconciliation: `Removal{Event, Matcher, Commands}`, `Remove(document, rules)` and read-only `Count(document, rule)`; no shell/path normalization |
| `tools-common/skills` | shared skill installation and ownership: `Owns(name, body)` and `OwnsWithMarkers(name, body, markers)` for exact additional frontmatter string markers (for muda, `muda-owned: <skill name>`); adoption checks both current and desired assets |
| `tools-common/setupbundle` | a release's setup bundle, `<tool>_setup.tar.gz`: `Build` writes `setup.json` (format, tool, version), `setup.toml` and the files it references under `files/`, deterministically; `BuildSource` also carries the tool's Claude Code plugin at `files/plugin/` (format 2); `Read` validates one and returns its `Bundle` |
| `tools-common/cast` | the shared cast client: the JSON types cast's commands print (`Session` with every field a caller reads, `List`, `Started`, `Defaults`/`ModelChoice`, `Switched`/`HeldSwitch`, `LiveSession`, `Restored`), the rules `FindSession`, `SameSocket` (both sides cleaned), `SessionName` and `ModelName`, the exit codes `ExitUsage` (2: cast needs updating) and `ExitRunning` (3, `ErrRunning`), and a function per command (`ListSessions`, `New`, `Split`, `Stop`, `ReadDefaults`, `FindWorkspace`, `SwitchModel` with a `Watch`, answering a refusal as `Refused`, `CancelModel`, `Live`, `Restore`) over a `Command` seam that builds the command, so each caller starts cast its own way; each returns its typed answer and cast's stdout, a failed run is an `*Error` (args, exit code, stdout, stderr) for the caller to word, and an answer that isn't JSON an `*AnswerError` |
| `tools-common/peercred` | the process on the other end of a unix socket, from the kernel: `UID(conn)` (SO_PEERCRED on Linux, LOCAL_PEERCRED on macOS, an error elsewhere) and `Login(conn)`, its login and whether it is root (uid 0 is `root` without a lookup); a tool whose shared mode is Linux-only keeps its own flag for it |
| `tools-common/gitenv` | runs git for the tools: `Selectors` (the variables that point git at a repository other than the one `-C` names; a git hook exports some of them) and `Pathspecs`; `Clean(env)` drops both and turns the prompt off (`GIT_TERMINAL_PROMPT=0`), `CleanAll(env)` drops every `GIT_*` but `GIT_CONFIG*` and turns it off; `Run(ctx, dir, opts, args...)` runs git with `Options{Env, Stdin}` (a nil `Env` is `os.Environ()`, as given otherwise) in a process group of its own killed with its context, returning stdout less its trailing newlines or an `*Error{Args, Stderr, Code, Err}`; `OwnerRepo(url)`, `PushURL` (refusing a URL an insteadOf rule rewrites again: `*Rewritten`, `*NoOrigin`), `RemoteHead`, `DefaultBranch`, `PushBranch` (`--no-verify`, never forced) and `WorktreeOf` |
| `tools-common/tmuxenv` | the one way to run tmux: `Run(ctx, socket, args...)` (`-S` for a socket path, `-L` for a server name, neither for ""; one trailing newline trimmed; a failure is an `*Error` carrying tmux's stderr), through the `Exec` seam tests replace; `Query`, `SocketFromEnv`/`SocketFrom` and `CanonicalSocketPath` (symlinks resolved), `SocketDir(uid)` (honours `TMUX_TMPDIR`), `LabelOption` (`$MUSTER_LABEL_OPTION`, default `@claude_task`), `SessionLabel`, `CurrentSessionName`, `CurrentSessionOption`/`SessionOption`, `SetSessionOption`/`UnsetSessionOption`/`SetSessionOptionOn`, `IsSessionAlive`, `SessionAttached`, and `PaneAlive` with `IsNoServer`, which read a missing server, socket or pane as ended |
| `tools-common/testenv` | keeps a test run out of the live setup: `Main(m)`, which every test package's `TestMain` calls, runs the tests with `HOME`, the `XDG_*` folders, `BILLET_HOME`, `SUBAUD_HOME`, `MUSTER_HOME` and `TMUX_TMPDIR` in a temp folder, the git selectors, `TMUX`, `SUBAUD_TOKEN`, `PAGE_PUBLIC_DOMAIN`, the tools' `_HOME` variables and the settings that name an agent's or a tool's live files (`CLAUDE_CONFIG_DIR`, `PI_CODING_AGENT_DIR` and the rest of `blanked`) gone, `MUSTER_NO_AUTOSPAWN=1` and the Go caches kept, then stops its tmux servers by socket; `Env(base, home)` is the same list for a child process; `GitRepo(t)` and `AssertGitDirIn(t, dir)` fail a test whose git would use another repository; `CheckEveryPackage(t, root, skip...)` fails naming each test package whose `TestMain` doesn't call `Main` |
| `tools-common/wiregen` | the Go↔TypeScript wire contract: `Generate` writes a `.d.ts` from a tool's Go view types (a named string type with `Values()` becomes a union; two types with one TypeScript name are refused), and `CheckCommitted` is the drift test that fails when the committed file is stale |
| `localweb/page/build` | files a page tool's build copies from the pinned module, with a check that fails on drift: `eslint.base.mjs` (the family's lint rules), `probe.mjs` (a browser probe's scaffolding: `check`, `until`, `launchOrSkip`, cleanup, geometry helpers), `mermaid-entry.ts` (the mermaid bundle's entry), `test-kit.mjs` (a node loader, `node --import ./build/test-kit.mjs`, that resolves each `/_kit/<file>` import to the kit in the pinned module, for a tool's node tests and probes) and `record-bundle.mjs` (`recordBundle`: a tool's Record entry bundled with the kit inlined, and its stylesheet after the kit's, for a record file that opens from disk) |

**Separate modules:** these packages have their own `go.mod` and tags, because
they need dependencies the root module doesn't take. Importing the root or any
package above never pulls them in.

- `github.com/subaud-tools/tools-common/sqlitedb` (`sqlitedb/vX.Y.Z`) needs the
  SQLite driver (`modernc.org/sqlite`). See [SQLite databases](#sqlite-databases-sqlitedb).
- `github.com/subaud-tools/tools-common/threadstore` (`threadstore/vX.Y.Z`) is the
  conversation store a page's server keeps its threads, Sends and deliveries in,
  on `sqlitedb`; see `PAGE-STANDARD.md`. Its `threadstore/agentapi` is the
  agent side of such a serve: `Sessions` (each session's harness and label over
  `pageserve.Delivery`'s presence) and `API`'s presence, report and reply
  routes, which run the tool's threadstore work through its `ReportTx` and
  `ReplyTx` hooks (cull, sift).
- `github.com/subaud-tools/tools-common/mermaidkit` (`mermaidkit/vX.Y.Z`) has two
  packages, each linking only its own dependency: `mermaidkit` (goldmark),
  where `Render(md, Theme, Bundle, dir)` turns markdown into a themed,
  self-contained page whose diagrams the browser draws (galley), and
  `mermaidkit/check` (goja), where `NewParser(Bundle).Check` checks a mermaid
  diagram's syntax on the server (diazo). `mermaidkit.Bundle` and
  `check.Bundle` are one type.
- `github.com/subaud-tools/tools-common/store` (`store/vX.Y.Z`) is the store
  every shared-state tool writes against, over local SQLite or billet; see
  [The shared store](#the-shared-store-store).
  Its `store/toolkeys` is the one place a person's keys are kept: billet's
  vault with billet (the secrets socket on a workspace, `billet secret` on a
  joined laptop), creel's `keys.env` on this computer without, with no
  fallback between them (`Here`, `Read`, `ReadFor`, `Write`, `Line`, `Name`).

## Usage

```go
package main

import (
	"os"

	tools "github.com/subaud-tools/tools-common"
)

// Stamped by CI via `-ldflags -X`.
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func main() {
	app := tools.New(tools.Config{
		Name:    "kempt",
		Domain:  "kempt.subaud.tools",
		Version: tools.Version{Number: version, Commit: commit, Date: date},
	})

	app.Register(tools.Command{
		Name:    "sync",
		Summary: "converge to the desired state",
		Run:     runSync,
	})

	os.Exit(app.Dispatch(os.Args[1:], os.Stdout, os.Stderr))
}
```

`New` auto-registers seven built-in commands:

- `version` — prints `"<Name> <Version>"` (e.g. `kempt 0.1.0 (abc, 2026-08-30)`).
- `help` — prints usage, or `help <command>` for one command.
- `update` — self-updates via the `/dl` contract below.
- `login` — signs nothing in. It checks only that a token is there, not that it still works: with one it says this machine is signed in, without one it says where to get the setup line and exits 1. The setup line saves the machine's token at `ConfigDir("subaud")/token` (mode 600), shared by every tool; `$SUBAUD_TOKEN` wins over it.
- `logout` — removes this machine from the account and deletes its token.
- `man` — prints a roff man page.
- `commands` — lists commands; `commands --json` is the machine-readable index.

`Dispatch` answers `<command> -h` and `--help` itself for every command with a
`Run`, with or without help text, so asking for help never runs it.
`app.HasBuiltin(word)` says whether a word is one of these seven.

A tool can override any built-in by registering a command with the same `Name`
(e.g. wrap `update` with domain-specific convergence).

`Config.Gated` marks a tool whose `/dl` is closed to anyone: `update` then
fetches `latest`, the tarball, its `.sha256` and its receipt through five-minute signed
links (`auth.Link`, `POST /links` with the machine's token) instead of from
`https://<domain>/dl`. With no token, or one the service refuses, it points to
the setup line on the account page (`auth.ErrNotSignedIn`,
`auth.ErrSignInRefused`); for a tool the account doesn't own it names the
account page. An ungated tool never asks for links. The links are asked for
`Config.Product`, or `Name` when it is empty: set it when one product covers
several tools (`Product: "tackle"` for each of tackle's six).

`Config.About` is an optional overview: `help` prints it above the command
list and `man` uses it as the DESCRIPTION.

`Command.Subcommands` names a command's own sub-verbs: `<cmd> -h` shows the
command's help, and `<cmd> <sub> ... -h` goes to the sub-verb.

`Command.Aliases` lists extra words that run the same command (muster accepts
its MCP tool names, e.g. `muster get_inbox` = `muster inbox`). Aliases work in
dispatch, `help <alias>` and `<alias> -h`; help shows an `aliases:` line and
`commands --json` an `aliases` array, but usage and `man` list only the
canonical name. `Register` panics if a name or alias is already taken by a
different command; re-registering a `Name` replaces its aliases.

### Exit codes (family-wide)

- `0` ok
- `1` runtime error
- `2` usage error (return `tools.UsageError{Msg: "..."}` from a command's `Run`)

`--version`/`-v` alias the `version` command; `--help`/`-h` alias `help`.

## Self-update — the `/dl` family download contract

`<tool> update` means the same thing everywhere. `SelfUpdate`:

1. GET `https://<domain>/dl/<tool>/latest` → bare semver (leading `v` tolerated).
2. If it equals the current version → no-op. If it is older than the current
   version (`receipt.Older`: `X.Y.Z` or `X.Y.Z-rc.N`, an rc older than its
   final version), as for an rc or a local build ahead of the latest release,
   nothing is downloaded or replaced either: `update` prints `<tool> <version>
   is newer than the latest release <latest>; nothing to do` and exits 0, so
   an old release offered as the latest rolls nobody back. A build whose
   version is not one of those forms, such as a dev build, always updates.
3. Otherwise download
   `https://<domain>/dl/<tool>/<version>/<tool>_<os>_<arch>.tar.gz` and its
   `.sha256` sidecar.
4. **Fail-closed** sha256 verify against the sidecar.
5. Download `<file>.receipt` and `<file>.receipt.sig`. The receipt is
   `{"tool":"<tool>","version":"<version>","file":"<file>","sha256":"<hex>"}`,
   signed with Ed25519 by the release; it must verify against one of the two
   public keys in `receipt` (the release key, or the offline backup key) and
   name this tool, this version, this file and its sha256 (`receipt.Check`).
6. Extract the `<tool>` binary from the tar.gz (`receipt.Extract`: only a
   regular, non-empty file named exactly `<tool>`, as every release packs it;
   a file of that name in a directory or a link is not taken) and stage it
   beside the running binary (`.<tool>.new.<pid>`).
7. On macOS, the staged file must carry a valid signature by the family's
   Apple Developer ID team (`receipt.CheckSigner`, which runs
   `/usr/bin/codesign`). Linux has no such check.
8. Atomically replace the running binary (`os.Rename`), so a running process
   keeps its inode.

When 5, 6 or 7 fails, `update` prints one line,
`<tool> update: update refused: <which check failed>`, exits 1 and leaves the
running binary as it was. No flag, environment variable or config skips a
check.

`SelfUpdateFrom("early", …)` does the same from
`https://<domain>/dl/<tool>/early`, which names the newest version of either
sort, `X.Y.Z` or `X.Y.Z-rc.N`. `SelfUpdate` and the built-in `update` read
`latest`.

A gated tool (`Config.Gated`) asks for each of the five files as a signed
link instead of a fixed URL.

## Version format

`Version.String()` renders `"<Number> (<Commit>, <Date>)"`, eliding gracefully:

| Number | Commit | Date | Output |
|---|---|---|---|
| `0.1.0` | `abc` | `2026-08-30` | `0.1.0 (abc, 2026-08-30)` |
| `0.1.0` | `abc` | — | `0.1.0 (abc)` |
| `0.1.0` | — | — | `0.1.0` |
| — | — | — | `dev` |

## Local page kit (`localweb/page`)

The family's galley-style page: one stylesheet (`kit.css`, the only place the
`--kit-*` tokens are declared) and vanilla ES modules, embedded and served
under `/_kit/` beside a tool's own page. No build step, no node.

```go
srv, err := localweb.Start(ctx, localweb.Config{
	Tool:   "cull",
	Assets: page.With(webFS), // your files at /, the kit at /_kit/
	API:    api,
})
```

```html
<script src="/_kit/boot.js" data-tool="cull"></script>  <!-- remembered theme, before paint -->
<link rel="stylesheet" href="/_kit/kit.css">
<!-- optional: the tool's colours (defaults are tackle rust and wire) -->
<style>:root { --tool-signal-light: #a4512a; --tool-signal-dark: #d98f66; }</style>
<div class="kit-page" id="app"></div>
<script type="module">
  import { bar, list, createKeys, createApi, live, h } from '/_kit/kit.js';
  const b = bar({ brand: { name: 'cull' }, sections: [{ id: 'label', label: 'label', count: '0/150' }],
                  active: 'label', primary: { label: 'Next unlabeled', run: next } });
  const l = list({ label: 'label', row: t => ({ key: `go · ${t.file}`, title: t.name }), openOnMove: true, onOpen: show });
  const keys = createKeys({ list: l });                 // j/k/o/↵/x/⇧x/?/Esc
  keys.register({ keys: '1', label: 'keep', run: () => label('keep') });
  document.getElementById('app').append(b.el, h('div', { class: 'kit-main' }, l.el, read));
</script>
```

- **Guide** (`guide.js`): every `bar` has a Guide button that opens
  `openGuide()`, the family guide over the page from `GET /api/kit/guide`
  (every `pageserve.Run` answers it from the `guide` package), on the tool the
  page is; `guideView(data)` draws it, and `/_kit/guide/` is the same as a page.
- **Show me around** (`tour.js`): `tour(steps, { seenKey })` registers the
  page's tour (each step `{ id, target, note, before }`); `startOnce()` shows it
  the first time, Esc skips, → goes on, and the Guide offers it on the page's
  own section.
- **Components** (`dom.js`): `bar`, `list`, `facts`, `card`, `buttons`,
  `codeBlock`, `fold`, `noteField`, and `h`. The `.kit-*` classes are the
  contract and work from static HTML too.
- **Message pill** (`dom.js`, labels in `msgstate.js`): `messagePill(state,
  line)` is where a message the user sent stands: a `.kit-pill[data-state]` in the
  state's colour, its label, and the line under it. `msgstate.js`
  (`MESSAGE_STATES`) is generated from the `msgstate` package by
  `go test ./localweb/page -run TestMessageStatesFile -update`, and that test
  fails when the two drift.
- **Keyboard** (`keys.js`): family defaults plus `register`. A clash throws at
  registration. While a text field has focus, only `Esc` and `inField` keys fire.
  `esc: [{label, close}]` are the page's Esc closers: on Esc, in a field too,
  each `close()` is tried in order and the first that returns true takes the
  key; with none, Esc leaves the field. `search: fn` binds `/` without a list.
- **API** (`api.js`): `createApi()` sends JSON with the page's cookie. Pass
  `{token}` to send `X-Local-Token` instead (non-browser callers).
- **Stale session:** when the tool's server no longer knows the page's token
  (a `pageserve` server keeps it across restarts, so only its file going does
  this), every call returns 401. `ApiError.isStale` is true, `createApi({onStale})`
  runs once, and `live()` reports `stale` and stops. Show the tool's own words
  with `bar({staleText})` and `setLive('stale')`.
- **New build:** every API response carries `X-Tool-Build` (`pageserve`). `createApi({onNewBuild})`
  runs once when it differs from the first this page saw. Pass `api.newBuild` as `live()`'s
  `onNewBuild`, so the `stale` event after a new install reaches the same callback.
- **Layout:** `.kit-app` is the page grid: the bar across the top, then
  `.kit-list` | `.kit-read` | an optional `.kit-rail` (360px, the tool's own
  dock). `.kit-page` + `.kit-main` is the same without a rail. On its own it is a desktop
  layout: below about 992px wide, where the columns no longer fit, it scrolls sideways
  rather than squeezing the reading column. A page that turns on `narrowMode` gets the
  kit's three layouts at `KIT_WIDTHS` instead: one column at a time at 999px or less, two
  from 1000px to 1319px, all three from 1320px.
- **Selection:** by row `id`, so it covers rows that aren't rendered.
  `selectedIds()`, `selectAll(ids)`, `deselect(ids)`, `clearSelection()`.
  `selected()` is the rendered selected items. Lists are tested to 500 rendered
  rows; paginate beyond that, and selection survives paging.
- **Status:** `setStatus(text, {tone: 'muted'|'signal'|'danger'})`.
- **Shared selection** (`selection.js`): `createSelection()` is a store of row
  ids; `list({selection})` binds to it (a list creates its own otherwise), so a
  flat list and a board of the same items show one selection. Other views use
  the store directly: `ids()`, `has`, `toggle`, `range(anchorId, id, orderedIds)`,
  `all`, `deselect`, `clear`, `onChange(cb)`. Call `list.destroy()` when a list
  bound to a shared store is discarded.
- **Search:** `list({search: {placeholder, value, onInput}})` puts a search
  field in the list header, and `setSearch(text)` sets it without calling
  `onInput`. `onInput` runs on every input, with no debounce (debounce in the
  page if its query is costly). `/` focuses the field: a family default only
  when the list has search, so a page's own `/` then clashes. In the field,
  Esc clears the text first, then leaves.
- **Sheets** (`sheet.js`): `sheet({title, body, actions, onClose})` returns
  `{el, close()}`: a small modal over a backdrop. Esc or a backdrop click closes
  it, focus stays inside and returns on close, and page keys wait while one is
  open (`sheetOpen()`). The `?` overlay is a sheet.
- **Share menu** (`share.js`, styled by `share.css`): `shareMenu(button, items,
  onPick)` builds a Share ▾ button's menu from `{label, act}` items, opens it
  right-aligned under the button, and closes it on a pick (calling
  `onPick(act, item)`), an outside click, Esc or a resize. The tool picks the
  items and does each one; the labels (`SHARE_*`), `sharedLine(path)` and
  `SHARE_REPLY_MS` are the kit's. It imports nothing else from the kit: a page
  without `kit.css` links `share.css` and sets `--share-ground`, `-ink`,
  `-line`, `-hover`, `-lift` and `-font`.
- **Live** (`live.js`): SSE with a 2 s poll fallback. The wire, which the tool's
  Go handlers implement:
  - `GET <events>?since=<cursor>`: `text/event-stream`, with headers flushed
    on connect. Every message is the default event, `id:` is the cursor after it, and `data:` is JSON
    `{"type", "data"}`.
  - `GET <poll>?since=<cursor>`: `{"cursor": "...", "events": [{"type", "data"}]}`.

  The client reopens a broken stream itself with the newest cursor.

**TypeScript** consumers keep the kit external and type it from `kit.d.ts`:

```sh
esbuild app.ts --bundle --format=esm --external:/_kit/*
```
```jsonc
// tsconfig.json; <dir> is `go list -m -f '{{.Dir}}' github.com/subaud-tools/tools-common`
{ "compilerOptions": { "moduleResolution": "bundler",
    "paths": { "/_kit/kit.js": ["<dir>/localweb/page/assets/kit.d.ts"] } } }
```

`just kit-tests` (part of `just verify`) tests the kit's rules about a person's
words, secrets, sign-in and questions before deleting in node, with no page:
`localweb/page/testdata/*.test.mjs`. How a page looks, and typing, focus and
presses on it, are checked by hand: `just demo` serves the kit's parts.
`localweb/page/demo/` rebuilds the approved casebook mock and a cull-shaped page
for visual review.

## The family guide (`guide`)

The words a person reads about the family live once, in `guide/`, and every
binary built on tools-common embeds them. Setting a device up with the setup line
opens a cast session where the walks below start by themselves, and saying "Get
me started with subaud." runs them again. After that, the Guide button on any
tool's page says when to reach for each tool and what to ask.

- **Tool sections** (`guide/tools/<name>.md`, one per name in `Family`):
  front matter with the tool's `summary`, `weight` (core or light) and `asks`,
  then When to reach for it, When to skip it, Where it sits and Pointers.
  `fit.md` is how the tools hand off, and `words.md` the words a person would
  look up (`PAGE-WORDS.md` has every word, for whoever builds a page).
  `Data(tool, installed)` is what the Guide draws: the installed tools'
  sections, the page's own tool first, and the public guide page where one
  exists.
- **The Guide tab**: `pageserve.Run` answers `GET /api/kit/guide` from
  `Data`, and the page kit's Guide button (`guide.js`, above) draws it over
  the page.
- **Walks** (`guide/walks/<tool>.md`, `walk.go`): the getting-started walks
  for the tools in `WalkTools` (cast, diazo, galley, kempt, in the order
  "Get me started with subaud." runs them; "Show me around ‹tool›." runs one). Each
  has an intro card, its steps (the control a page lights, the agent's work,
  a preparing note, the note once the control is there and, where the click
  opens something to see, a note after it) and an end card.
  cast runs them (`cast guide start`) and the kit's spotlight draws them.
- **Family skills** (`guide/templates/*.md.tmpl`, `Skills()`):
  `using-the-tools`, the agent's map of which tool a request calls for, from
  the tool sections and `fit.md`; `getting-started-with-subaud`, how the
  agent runs the walks, from `walks/`; and `laying-out-a-page`, how to lay
  out a tool's page. All three carry `owner: family`. cast's
  plugin brings them, and no other tool's release does.

Every ask in the guide is something the person says to their agent; `load`
refuses text that tells them to type a family command, naming the file and
the part.

## Session identity rule (`harness`)

1. `AGENT_SESSION_CHILD=1` with a non-empty `AGENT_SESSION_ID` → the agent id
   (a parent declared this process part of its session; today pi-claude-bridge).
2. else `CLAUDE_CODE_SESSION_ID` (or a hook payload's `session_id`).
3. else `AGENT_SESSION_ID`.
4. else no session.

Only a parent that runs a process as part of its own session may set
`AGENT_SESSION_CHILD`. Tools never read these variables directly.

## SQLite databases (`sqlitedb`)

```
go get github.com/subaud-tools/tools-common/sqlitedb@sqlitedb/v0.2.0
```

One way to open a tool's local database: modernc.org/sqlite, WAL, a 5 s busy
timeout, one connection, foreign keys on, the database and its `-wal`/`-shm`
files `0600` (parent directory created `0700`), and schema changes as an
append-only list of steps tracked in `PRAGMA user_version`.

```go
db, err := sqlitedb.Open(ctx, filepath.Join(tools.StateDir("casebook"), "casebook.db"), sqlitedb.Options{
	Migrations: []sqlitedb.Step{
		sqlitedb.SQL(`CREATE TABLE sessions (id TEXT PRIMARY KEY, ...);`), // 0 -> 1
		backfillLabels, // 1 -> 2: func(ctx context.Context, tx *sql.Tx) error
	},
})
err = db.Tx(ctx, func(tx *sql.Tx) error { ... }) // commit on nil; roll back on error or panic
```

- Each step runs in its own transaction with the `user_version` bump inside
  it: a failed step leaves the database at the previous version.
- A database newer than the list is refused with `*sqlitedb.NewerError`
  (both versions in the message).
- Steps are append-only; fix a mistake with a new step.
- `NoForeignKeys` leaves enforcement off, for a schema that was never written
  for it (muster).
- **Adopting an existing unversioned database** (muster's case: tables but
  `user_version` 0): make step 1 idempotent (the old schema as `CREATE TABLE
  IF NOT EXISTS`, `ALTER`s that tolerate `duplicate column name`, re-runnable
  backfills) and set `AdoptUnversioned: true`. Step 1 then runs once over the
  existing tables and the database is at version 1. Without the flag, such a
  database is refused with `ErrUnversioned` rather than meet a first step
  written for an empty file. Nothing checks that the unversioned database is
  your tool's own: set the flag only for a path that can only ever hold it.
- The package decides nothing about schemas: no table helpers, no ORM.

**One driver version for the family:** sqlitedb pins `modernc.org/sqlite`
v1.59.0. muster and galley are on v1.53.0 today; adopting the module moves
them to v1.59.0.

## The shared store (`store`)

```
go get github.com/subaud-tools/tools-common/store@store/vX.Y.Z
```

One store for every tool whose state is shared across machines or people
(diazo, muster), written against once and run over local SQLite or billet's
state API. A store is one tool's, in one scope (a billet workspace, or the
machine).

- `store/wire`: the state API's JSON bodies, the limits (98 ops and 3,000,000
  bytes of data per write, 350,000 bytes per item, partition keys 960 bytes
  and sort keys 1,024 bytes of UTF-8, files 4,000,000 bytes), the 30-day
  tombstone lifetime, the server's rules for changes and reload
  (`wire.ChangesRequest`) and the list of shared-state tools. billet's state service imports
  it, so both sides agree field for field.
- `store.Store`: `Get` by key; `Query` a partition by sort-key prefix or range,
  ascending or descending, on the table or either generic index (`Index1`,
  `Index2`, which an item fills with its own keys), a page at a time; `Write`
  puts and deletes all or nothing, each with an optional condition (absent, or
  still at the sequence the tool read), every item given the write's one
  sequence (a delete always leaves a tombstone); `Changes` from a cursor,
  ranged over until closed, one whole batch per write (`wire.Batch`, its
  `Seq` the next cursor). Cursor 0 is the complete snapshot. `Send` makes a
  change that answers at once (joined, it waits in the copy and goes to
  billet behind; elsewhere it is `Write`), `Waiting` says what waits, and
  `OnRefused` takes back the changes billet refused.
- Errors are matched with `errors.Is`: `ErrNotFound`, `ErrConditionFailed`
  (the `*wire.Error`'s `Op` names the op), `ErrTooLarge`, `ErrBadRequest`, and
  `ErrReload` when a cursor is before a purged tombstone or past the newest
  sequence: read everything (`Changes` from 0), then follow changes after the
  error's `From`.

- `store/local`: the backend over `sqlitedb`, one tool's store in a database
  file, `local.Open(ctx, path, wire.Diazo, local.Options{})`. One process owns
  it, and its `Changes` feeds get each write as it commits: a feed reads its
  backlog and then live writes with nothing missed and nothing twice, each
  write's changes in key order.
- `store/billet`: billet's sign-in and signed call, shared with billet's CLI:
  `session.json` in billet's config folder, `Auth{}.StartSignIn(ctx, address,
  email)` then `Finish(ctx, code)`, `SignOut`, `WhoAmI`, and a `*Client` whose
  `Call(ctx, method, path, body)` signs as the person (`Auth.Person`) or as a
  workspace machine (`Machine(url, sign, nil)`, through the `Signer` it is
  given), or on a workspace machine `ViaAgent(socket)`, whose calls go over
  billet-agent's state socket for the agent to sign with the machine's role.
  It links no AWS SDK. `billet.Open(client, workspace, wire.Diazo,
  billet.StoreOptions{})` is the billet backend: a `store.Store` over billet's
  state API, whose routes and refusal statuses are `wire.StatePath`,
  `wire.StatusOf` and `wire.CodeOf`; `wire.CheckFilePath` is the file path
  check. Its `Changes` follows the state API's
  websocket (a new one-use ticket per connect, a ping every 5 minutes, the
  changes after its cursor read on every reconnect so nothing is missed or
  repeated, a late push caught up, a silent socket replaced) and ends with
  `store.ErrReload` when billet says to reload, or with `billet.ErrSignIn`
  when the person must sign in again.
- `store/localcopy`: a joined tool's store, a local copy of the workspace's state in the database at the tool's own path (`local.Store.Follow` names the billet address and workspace it follows). Reads and `Changes` come from the copy and never call billet. `Send` writes into the copy as a waiting change, kept on disk, and returns at once; a sender forwards waiting changes to billet in order, and `Waiting` says how many billet hasn't answered. A change billet refuses leaves the copy, with the later changes that rested on it, and is handed to `OnRefused`'s function once the copy holds billet's version. `Write` (for a write that needs one winner) and `PutFile` go to billet once every earlier `Send` is answered, and return once billet's feed has brought the change into the copy, or `store.ErrUnavailable` when billet can't be reached or the context ends first. The copy numbers its items with its own sequence, billet's kept beside it, so a sequence a tool holds never goes backwards. One follower applies billet's batches (`local.Store.Apply`, a printed file's bytes with its pointer), catches up from its saved cursor after a restart or a dropped connection, and fills a fresh copy beside the old one when billet says to reload, carrying the waiting changes into it.
- `store/join`: `join.Open(ctx, wire.Diazo, localPath, join.Options{})` opens the tool's store where the machine's join setting (`join.json` beside `session.json`, written by `billet join` and `billet eject`) says: the local database, or, joined, the copy of billet's workspace at `localPath`. The first joined open copies the local database into billet, printed files with their bytes and commits (absent items only), renames it to `<localPath>.joined-<date>`, and returns once the copy is filled (`Options.Progress` reports the items applied); later opens answer from the copy at once. A copy of another workspace is set aside the same way and filled afresh. While the machine ejects, the next open keeps the copy as the tool's local database, filling one first if there is none; nothing is copied out of billet. Each joined open adds the tool, once, to the setting's `joined` list, the tools an eject waits on. The store holds the tool's lock until it is closed: a second open of the tool on the machine is refused ("diazo is already running on this machine").
- `store/workspace`: `workspace.For(folder) (string, error)` is the folder's workspace, the one name cast, muster, diazo and billet use: the workspace of the join whose folder holds it (`billet.Joins.For`), else its name from cast's roots file; a folder in neither is an error matching `workspace.ErrNoWorkspace`.
- `store/castroots`: cast's roots file (`~/.config/cast/roots`): `Load()` (expanded, existing folders), `Parse(data)`/`ParseLine` (as written, for a reader in another environment), `Roots.NameFor(dir)`, `DirFor(name)`, `Folders()`. A bare path is a root whose folders are workspaces; `workspace:<path>` names one (a line in the older word is read the same, so cast can rewrite it).
- `store/storetest`: the conformance suite every backend passes,
  `storetest.Run(t, func(t *testing.T) store.Store { ... })`; give the store
  `storetest.Clock(t).Now` as its clock so the suite can expire tombstones.
  `storetest.NewServer(t)` serves the state API and its websocket over the
  local backend, for a billet backend to run the suite against; a test can
  drop its sockets, push a frame, or fail a changes page or a ticket. `storetest.NewServer(t, storetest.Delay(50*time.Millisecond))` answers each call and sends each push as slowly as billet over the internet, `Calls` counts state calls by kind, and `Offline` cuts the network.

```go
seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{
	{Put: &wire.Item{Key: wire.Key{PK: "plan", SK: id}, Data: data}, If: &wire.Condition{Seq: read.Seq}},
}})
if errors.Is(err, store.ErrConditionFailed) { /* someone changed it: read again */ }
```

## Tests

What the tests hold, and how many each promise keeps, is in [docs/promises.md](docs/promises.md): a new test serves one of them.

## License

[Apache-2.0](LICENSE) © 2026 Court Schuett. tools-common is permissively
licensed so every family binary — MIT or source-available — can import it.
