# Changelog

Root module releases are tagged `vX.Y.Z`; the separate `sqlitedb`,
`mermaidkit` and `store` modules are tagged `sqlitedb/vX.Y.Z`, `mermaidkit/vX.Y.Z` and `store/vX.Y.Z`. Releases before this file are described by their
tags and PRs.

## 0.232.0

### Fixed
- Page kit, `frame` with `narrowMode`: on a touch screen under 1000px wide, a side column that starts folded, or was left folded on a wide page, opens at its full width. It opened 44px wide, so what was in it couldn't be read: in casebook, Notes and Chat on a phone. Tools need no change.

## 0.231.0

### Added
- Page kit: `oneAnswer` and `notTwice`, the rules by which a question holds while its action runs and a button ignores the second press of a double press, each apart from what draws it.

### Changed

- The next versions of `sqlitedb`, `mermaidkit`, `store` and `threadstore` need root v0.229.0 or later, for their tests: a program that takes one gets what changed in the root since its own version with it.

### Fixed
- Page kit, `spotlight`: while the control a walk's step names is in a closed menu, the note says to open that menu first, by the name it shows ("Open Configured, then press Update."). It said "Press Update." beside a menu named Configured, and kempt's own Update button updates the device. Once the menu is open, the words are the step's own, as before. Tools need no change.
- Page kit, `spotlight`: the note's place no longer counts words hidden under an open side column. On a narrow cast page with its list open, "Press Sessions." lay on the buttons beside it while the corner below was free.
- `pageserve`: when a tool's serve ends before it started, the error of `Process.Start` and `Ensure` also carries the last lines that start logged, five at most, on the same line after the log's path. An agent's tool said only where the log is, so "casebook is not initialized on this device" stayed in it. Tools need no change.
- Page kit, `confirm`: a question holds while its action runs. Cancel is off, and Esc and a press outside do nothing, until it is done or refused; the caller's own `close()` still closes it. Before, they closed it, the action still happened, and a refusal was said nowhere: in billet a workspace was deleted after Cancel. After a refusal they are on again, with the reason shown. With no answer after 10 seconds it says "No answer yet" and lets go: Cancel, now reading Close, Esc and a press outside close it, and the action stays off. An answer that comes while it is open is taken as before; one after that is dropped.
- Page kit, `confirm`: `stoppable: true` keeps Cancel, Esc and a press outside working while the action runs. A `run` that stops when its sheet closes needs it: sift's and cull's Discard, which go draft by draft.
- Page kit, `confirm` with tone `danger`: when it ignores the second press of a double press, the focus goes back to Cancel, or to its field. It stayed on the red button, so an Enter after that answered. On a touch screen it also ignores a tap within half a second of opening, as each of two quick taps can count as one.
- Page kit, `draftList`: a double press on one draft's Discard no longer discards the next one too, which moved up under the pointer. On a touch screen a tap within half a second of a row above it going is ignored.
- Page kit, `sortedList` with columns: a folded group hides its rows, on a phone too. They stayed in view.
- The getting-started walk of galley finds Share at the top of the page, where galley 1.4.0 has it.

## 0.230.0

### Added
- Page kit, `bar`: the page's own tab icon (`<link rel="icon">`) stands before the tool's name, 18px square, in a Record opened from a file too. With no such link, or when the picture doesn't load, the name stands alone. A `brand.mark` still wins: a tool that gives one can take it out.
- Page kit: each tool's icon at `/_kit/icons/<tool>.svg`, for billet, casebook, cast, cull, diazo, galley, hail, kempt, muda, muster and sift. A page with no tab icon can link its own.
- Split page: the bar shows the icon of the tool in front beside its name, and changes it with the name. A tool the kit has no icon of shows its name alone. The page has cast's tab icon. Tools need no change beyond taking this version.

### Changed
- PAGE-STANDARD.md and the laying-out-a-page skill: each page has a tab icon, and the kit draws it beside the name; a tool draws none of its own.

### Fixed
- Page kit, `needsPill` and the bar's list of other pages: a long menu scrolls inside itself. Its end was below the window, out of reach.

## 0.229.0

### Added
- Page kit: `goesByItself`, `draftWords`, `askDiscard`, `pressPicked` and `safeHref`, the rules for leaving a page with typed text, unsaved words, the questions before drafts or ticked rows go, and which addresses may be a link, each apart from what draws it. Nothing on a page changes.
- `just demo` serves the kit's parts and the Guide to look at.
- Page kit, `sheet`: `start` says where its focus starts, and comes back to when it leaves. Left out, its first control, as before.

### Fixed
- Page kit, `confirm`: a question that takes something away (tone `danger`) starts on Cancel, or in the field its body has. It started on the action, so an Enter pressed again by habit deleted. The focus comes back there when it leaves the dialog, and after a refusal. Its action doesn't answer to the second press of a double press, which landed on it where it opened under the pointer. Any other question starts on its action, as before. Tools need no change.

### Changed
- `testenv`: `Main` and `Env` also drop the settings that name a person's live files and don't end in `_HOME`: `CLAUDE_CONFIG_DIR`, `PI_CODING_AGENT_DIR`, `PI_CODING_AGENT_SESSION_DIR`, `CASEBOOK_CONFIG`, `GALLEY_LEDGER_DIR`, `GALLEY_LIVE_DIR`, `SCRATCH_DIR` and `SCRATCH_FILE`. On a device that sets one, a test could reach the real files. A test that needs one sets it itself, after `Main` has started (`t.Setenv`), or adds it to what `Env` returns; a `TestMain` that sets one before it calls `Main` loses it. The server check in `pageserve/conformance` starts a tool with `Env`, so a tool that needs one there sets it in `Server.Env`, as before.

## 0.228.0

### Changed
- Page kit: one look for what every tool draws. No function changes its name or its arguments.
- Page kit, `card`: a card's name is bold and as typed, and a badge beside it is in small letters. Heads are no longer in capitals, so a tool that wrote one in small letters now shows it so: give it a capital first. A head made of nodes is bold where its name is in `.kit-card-crumb`, as `card` puts a head given as text.
- Page kit, `sheet` and `confirm`: 16px over the buttons of every dialog. It was 8px under a question alone and 12px under a line or a list.
- Page kit, `confirmBox`: 16px over its buttons, and 12px above and below the box, with none at a card's top or foot.
- Page kit, `band`: a page's title stands at one height, with a second line or without (on a phone with words under the title and a second line, as high as they leave room for). A page that added an empty second line for this can take it out.
- Page kit, `recordPage`: a Record's band is as high as every page's, on the same ground, so the columns start at one place. A tool that puts the kit's own `band` in it sees no change.
- Page kit, `guideAsks`: in the middle column an empty page's asks stand where a card does.
- Page kit, `shareMenu`: the Share menu looks as a row's ⋯ menu does. `--share-hover` is now a row's hover fill, and was its outline; `--share-font` is the sans face when left out.
- Page kit, `tick` and `tickList`: a tick box is drawn as a list's is, and muted when it can't be changed. It is still a real checkbox. Its words stand 26px in, 2px less than before.
- PAGE-STANDARD.md and the laying-out-a-page skill: removing, deleting, replacing or stopping something asks with `confirm`, and `confirmBox` is for an error or something an agent proposes; a row's main button comes first with an outline, and is filled only on a row that needs the reader; a card's name is bold and as typed; what needs the reader is said once on a page. The list of where each server stands is gone.

### Fixed
- Page kit, `arrive`: a card it opens keeps its 24px under the band. It went up against it.
- Page kit, `band`: on a phone, badges too many for the line under a title wrap onto the next, and the band grows by that line. The last was cut.
- Page kit, `notice`: one about the whole page runs to the window's edge. It stopped 15px short.

## 0.227.0

### Added
- Split page: on a touch screen, a row of keys sits under the terminal: Esc, Ctrl, Tab and the arrows. Ctrl stays lit for one key, so Ctrl, then c, sends Ctrl-C. The row stays above the on-screen keyboard, with the line you type on above it; while that keyboard is open, the bar and the terminal's header give their room to the terminal. With a mouse nothing changes. Tools need no change beyond taking this version.
- Split page: a swipe up or down scrolls a program that takes the mouse, such as tmux with its mouse on, as a mouse wheel does. Before, a swipe did nothing. In a plain shell with no such program it still does nothing.
- `localweb.Config.Page` and `pageserve.Options.Page`: a tool sees each request for one of its page's files before it is served, and can answer it itself, such as with a redirect. Left out, every file is served as before.

## 0.226.0

### Added
- `localweb.Compress(next)`: sends a handler's answers gzipped to a browser that takes gzip: status 200, text, JavaScript, JSON or SVG, with no `Content-Encoding` yet. A tool can put it around an API route with a large answer; it is not for event streams.

### Changed
- `localweb`: a page's own files (`Config.Assets`) are sent compressed, so a page opens faster over a slow line. `/api/` is as before. Tools need no change beyond taking this version.

## store 0.29.0

### Added
- `join.Options.Wait`: how long `Open` waits for a store that another process of the tool still holds, such as the old one stopping after an update. It tries every 100 ms until it has the store, and once the time has passed refuses with the same words as before. Zero refuses at once, as before.

## 0.225.0

### Added
- `App.SelfUpdateFrom(pointer, out, errw)`: a tool can update itself from another name than `latest`, such as `early`, which names the newest version of either sort, an rc included. Every check is the same. `SelfUpdate` reads `latest` as before, so tools need no change.

## 0.224.0

### Added
- `localweb.MachineTool.Hidden`: on a person's own machine, a tool taken off the home page is off the bar's ▾ list too. Its address stays, and its own page still lists it.

## 0.223.0

### Fixed
- Page kit, `railTabs`: the right column's tabs stay in sight while a long tab scrolls under them, level with the column's hide button, which stayed already. Before, they scrolled away, and a reader at the end of a long thread had to scroll all the way up to reach another tab. Another tab opens at its top, and a row scrolled to stops under the tabs. Tools need no change beyond taking this version.

## 0.222.0

### Changed
- Page kit, `sheet`: a form stands 16px from its title and from its buttons, further than its fields do from each other, so the title reads as one. A question and its buttons are as they were.

### Fixed
- Page kit, `sheet`: in a wide sheet that scrolls, a focused box shows its whole outline; its left and right sides were cut off.
- Page kit: a pop-out opened from the band's stages (a stage's ⓘ, “and 2 more”) shows again; since 0.212.0 the row's fade hid it.
- Page kit: the Share menu is never wider than the window, and its heading wraps.
- Page kit, `boxGrid`: descriptions are muted, not in the agent's colour.
- Page kit, `bar`: the “1 needs you” button is as wide as its words need.
- Page kit, `filterRow`: on a phone the next label keeps its distance from the pills above it.
- Page kit, `frame`: in an empty left column the line above Settings clears the ‹ button.
- Page kit, `sortedList`: on a phone the band's sort picker reads “sort: recent”, not just “recent”.
- Page kit: the Guide opens with focus on the tool it shows.

## 0.221.0

### Added
- `localweb`: the addresses of a person's own machine, for opening its tools' pages from their other devices. `machine.json` in the subaud config folder holds the machine's name, its home page and each tool's address, which can have a port (`Machine`, `MachineFile`, `OwnMachine`, `WriteMachine`, `RemoveMachine`). With the file, `PublicOrigin` and `PublicTool` answer from it, `pageserve.PageURL` and a serve's entry give links with no `?t=` token, and the guide's place (`Place.Machine`) heads the brand's ▾ with the machine's name, over ⌂ Home. `PublicDomain` stays empty there. `PAGE_PUBLIC_DOMAIN` wins when both are set, and with neither nothing changes.
- `localweb`: `AwayHeader` (`X-Subaud-Away`) and `Away(r)` say that a request came from another device than the machine itself.
- splitpage: `Place.Machine`, for a host on a person's own machine; the ▾ is drawn as the kit's.
- `pageserve/conformance`: `Server.Machine` checks a tool with a `machine.json`.

## 0.220.0

### Changed
- `bar` inside a frame shows its main button, with the button's ▾, beside its sections; it showed the sections alone. Where both don't fit, the sections become their menu. A framed page with no main button, or with fewer than two sections, looks as before. Tools need no change beyond taking this version.

## 0.219.0

### Changed
- `frame`: the ⚙ Settings row opens kempt in a new tab, so the tool's own page stays open. It does this only for `/api/kit/settings`; a settings page of the tool's own (billet's `/settings`) still opens in the same tab. Tools need no change beyond taking this version.

## 0.218.4

### Added
- splitpage: `Config.Stream`, the path of a websocket that sends what `GET /api/split/stream` does, and the asset `stream.js` (`SocketStream`, an EventSource for the kit's `live()` over a websocket). A browser opens about six HTTP/1.1 connections to one address over all its windows; with two windows of a tool's split page open, the event streams took them all and every press waited. Streams over websockets take none of the six. A tool that sets nothing keeps its event stream.
- splitpage: `window.splitPage.ended()` and the window's `splitpage:ended` event say that the session has ended.

### Fixed
- splitpage: a hidden page, and one whose session has ended, no longer keep the tab list's stream open. An ended session's page also tells the frames on its own address that they aren't shown, so they let go of theirs.

## 0.218.3

### Changed
- guide: kempt's walk shows its note on Update after the press, with OK, and the note on Layers no longer says "Yours goes on top" to somebody who has no layer yet.
- guide: the agent finishes galley's practice README before it opens it, so the learner's first round is round 1.

## 0.218.2

### Changed
- guide: cast's walk shows its note on sessions after the press, with OK. The next step opens cast's left column, which covered the list at once.

## 0.218.1

### Changed
- guide: the getting-started skill says what to do when `cast guide start` opens the walk in a new window, from outside cast (cast 0.88.0): the agent passes the line on and stops there.

## 0.218.0

### Added
- guide: kempt's getting-started walk, three clicks on Update, Configured and Layers, after galley's. `WalkTools` is now cast, diazo, galley, kempt, and "Show me around kempt." runs it alone.
- A step of the walk can have a second note (`after`), shown once its control is pressed, whose OK ends the step; sit in a strip under the page (`foot`), which the page ends above and which never scrolls it; and ring another control while it waits (`wait_ring`). In the walk files these are `after:` and `after_note:`, `foot: yes` and `wait_ring:`; in Go `guide.WalkStep`'s `After`, `Foot` and `WaitRing`, carried by `POST /api/kit/spotlight`. An older page ignores them.
- `bar` puts `data-walk="section-<id>"` on each section, in its row and in its menu. The walk rings the menu's button until the menu is open.

### Changed
- guide: new, shorter texts for the walks. cast's has three steps instead of five (the split page and Ghostty steps are gone), and diazo's notes sit under the page. The practice plan's check is something the agent reads, and it writes the README once, at galley's first step.
- `bar` inside a frame shows its sections, as a row or as their menu, when it has two or more; it was always hidden there. A framed page with fewer looks as before.
- The walk's notes have no scrollbar inside, and nothing scrolls the page while a mouse button is down or words are selected.
- Guide, *The words*: 13 words in four groups, the ones a person would look up. `guide.Words()` now starts with `# The words`. The rules, the full list and the words we don't use are in `PAGE-WORDS.md`, for the people and agents who build the pages, with workspace, spec, plan, Later and layer added. The page standard and the laying-out-a-page skill point there.
- Guide, *How they fit together*: "Off to the side" is gone, and scratch and creel are in "Which tool for which job". It no longer names muda, casebook, sift or cull, which the Guide shows only where they are installed.

### Removed
- guide: the eight lessons and their introduction, which no tool showed, with `Lesson`, `LessonNumbers`, `LessonPage`, `Step` and `Intro`.

## store 0.28.0

### Added
- A request says more, each part optional, so a body sent as before is still taken: who noticed the problem (`reporter`), when it happened (`happened`), what the sender already checked (`findings`) and up to 20 facts (`details`, each a `wire.RequestDetail`: a name and a value). They are in the sender's body `wire.SendRequest` and in the saved `wire.Report`. A report's id (`wire.ReportID`) is still its text and files alone.
- `wire.CheckSend` checks them against `wire.MaxRequestReporter`, `MaxRequestFindings`, `MaxRequestDetails`, `MaxRequestDetailName` and `MaxRequestDetailValue`, and names the one it refuses, such as `details[3].value`. `wire.ParseHappened` reads `happened`, an RFC 3339 time with its zone.

## 0.217.8

### Changed
- Guide, the words: requested, what another system asked for and nobody has answered (diazo 0.300.0), and request key keeps its name beside passkey and SSH key (billet 0.135.0).

## store 0.27.0

### Added
- Requests: what a system outside a workspace sends to it through billet, for a person to start as diazo work or decline. billet writes a `wire.Request` (`wire.RequestState`: `waiting`, `started`, `declined` or `done`) in `wire.RequestPartition` and each `wire.Report` in the request's `wire.ReportPartition(id)`, with its links (`wire.RequestLink`) and files (`wire.RequestFile`: name, path, size and SHA-256, never bytes); diazo reads them.
- The sender's call: its body `wire.SendRequest` (files as `wire.RequestFileBody`, their bytes in base64) and its answer `wire.SendResponse`. `wire.CheckSend` checks a body against the limits (`wire.MaxRequestProblem`, `MaxRequestTitle`, `MaxRequestText`, `MaxRequestLinks`, `MaxRequestFiles` and `MaxRequestFileBytes`) and answers `bad_request` or `too_large`, its message starting with the field.
- `wire.RequestID(sender, problem)`, one id for a sender's problem however often it is sent, and `wire.ReportID(body)`, one id for the same text and files, so a report sent twice is kept once.

## 0.217.7

### Changed
- guide: billet is no longer beta, so its bar, its Guide entry and the using-the-tools skill no longer say it.

## 0.217.6

### Added
- Page kit, `noteAt`: `plain`, its send with no fill, for a page that has a filled button of its own.

### Fixed
- Page kit, `submitOnEnter`: a box given to it again keeps only the newest submit. A page that drew its thread anew round the same box sent one note twice on one Enter.

## 0.217.5

### Changed
- Guide: diazo's record opens from the ▾ beside Share…, where it named a Record switch, and a home repo is a plans repo, as in billet 0.134.0.
- Guide, diazo's getting-started walk: its notes name the buttons as diazo 0.299.0 has them (Set direction, Choose A, Approve beside Needs changes) and say to read the spec and the plan before Approve. The agent posts an opening and the Verify call, without which diazo refuses the plan. Needs diazo 0.299.0.

## 0.217.4

### Added
- Page kit, `setPrimary`: `plain`, the bar's button with no fill, for a page whose next thing to do is a filled button in the middle. Left out, it is filled as before.

### Fixed
- Page kit, on a phone: a state badge moved under the band's title is a whole badge; its words no longer run out of it.
- Page kit, `wizard`: on a phone the track is scrolled to the step shown.
- Page kit, `settingLine`: on a phone a line with no control shows its value whole, on as many lines as it takes. A mark beside actions is still cut.
- Page kit, `frame`: on Settings, where the left column lists its sections, only the section shown looks chosen, no longer the ⚙ Settings row too.

## 0.217.3

### Fixed
- `claudeplugin`: a session that is stopped or resumed no longer leaves a line for each plugin in the conversation (watch ended (SIGHUP); restarting in 2s). That goes to the debug log. Only a channel that ends five times in a row says so, once: ‹tool› channel failed, and why. A tool gets it when it renders its plugin again (`CLAUDEPLUGIN_UPDATE=1` on its own plugin test).

## store 0.26.5

### Changed
- `store/billet`: a join.json that can't be read names billet's command as it is now, `billet use`.

## 0.217.2

### Changed
- Page kit, a sheet's title is a line of text in the case it was written, no longer small capitals, so a name in a question reads as it is (Delete OPENAI_API_KEY?). A tool's own rule for this can go.

### Fixed
- Guide: cast's section and its walk no longer say that every session waiting for you is marked.

## 0.217.1

### Fixed
- Page kit, `tree`: the line beside a list can be seen in the dark theme. It was as faint as a card's border.

## 0.217.0

### Added
- Page kit, the Guide: Close, at its top right and in reach while it scrolls.
- Page kit, `answerBar`: a box with its answers in one row under it; the words go to whichever is pressed (`run(text)`), and stay in the box until you empty it.
- Page kit, `approveButton`: `box`, the note box beside it; `run` then hears its text. Without it nothing changes.
- Page kit, `callRow`: `box`, drawn over the buttons; Reverse and the others hear its text.
- Page kit, `repoPick`: `valid()`, false while a typed name would be left out; `onChange` hears it turn, also when the list loads after an org link was typed.
- Page kit, `bar`: `setLive('newer')` reads New version with a Reload button; call it from `onNewBuild` in place of `setLive('stale', '…')`, and nothing else: it stays through later connection states until the page reloads. Signed out still wins, and after it New version is there again.
- Guide: *The words*, under How they fit together: what each word on our pages means, the rules, and the words we don't use (`guide/words.md`, `guide.Words()`, `GuideData.Words`).

### Changed
- Guide: its own texts use those words: secret, device, needs you, Resume, Create workspace.
- Message states: `with_agent` reads *sent*, as `sent` does, until the agent begins (`msgstate`, `MESSAGE_STATES`).
- Page kit, `thread`: the agent's state `asked` is now `sent` (rename it where you pass it), and the note's button reads Send when you give no label.
- Page kit, `addWorkspaceForm`: under the name it says new or joins ‹name›; a workspace's `folders` are no longer listed. The first place under Specs and plans go to reads This device only.
- Page kit, `guideAsks`: an empty page shows the asks without the tool's summary.
- Page kit, `draftList`: Delete on a waiting draft reads Discard. `tour`: skip, which ends the tour, reads Stop.
- Page kit, the masked sheet for a secret: no line on where it goes; a refusal reads Not saved: and billet's reason. Signed out, that reason ends in Sign in again.
- Page kit: what failed says failed (Sign-in failed, The guide failed to load, Failed to load).
- Page kit, `QUESTIONS`: `explain`, `examples` (Show examples) and `need` (Do we need this?).
- Page kit, `approveButton`: held, its line reads working: and the agent's line.
- Page kit, `sendBar`: Discard drafts stands after the count, apart from Send, and asks first (Discard 3 drafts?); `discard` runs only on a yes, and `extra` stands before Send.
- Page kit, `tagAdd` and `tagField`: a suggested tag leaves what you were typing, and so does an add that ends while you type the next.
- Page kit: the menus that move a group (`sortedList`) or a box (`boxGrid`) show the items' names alone.
- Page kit, the masked sheet for a secret: Save with no value stays on the box. While it saves, the value and both buttons are off.
- Page kit, `bar`: signed out, Sign in again (Sign in, for billet) stands on the bar until you are back in, no longer in the ⋯.
- Page kit, `copyBox`: Copy is a plain button; `fill` makes it the screen's filled one.
- Split page: its notices and tooltips are names and states (Server stopped, Session stopped, Session ended, Close the terminal), with a Reload button where they said to reload.
- Guide: diazo's kinds of work are named Build, Investigate, Research, Design and Verify.

### Removed
- Page kit, `bar`: Light / dark. `BarHandle.themeControl`, the bar's `theme` option and `initTheme`'s second argument go; take out what you pass. The page still follows the setting in Kempt.
- Page kit, `copyBox`: `quiet`. Copy is plain without it.
- Page kit: `QUESTIONS.smaller` and `QUESTIONS.breaks`.

### Fixed
- Guide: galley's page says a web page, a picture or a 3D model opens as a design you point at, not as text to edit.

## store 0.26.4

### Changed
- `store/toolkeys`: its messages say secret and this device (in creel on this device as NAME; a secret is one line, not empty). No exported name, file or format changes.

## 0.216.1

### Changed
- The laying-out-a-page skill, the page standard and the mockup starter follow *Words on a screen* (the way of working): no part of a page invites a sentence that explains, and `.kit-say` is only for an error or a state that needs words.

## 0.216.0

### Added
- Page kit, `thread`: `agent`, who the thread is with and where it stands, on one line: its name, one state (opening, asked, working, answered, needs you), what it is doing, and a button at the right end. It is there before the agent has said anything.
- Page kit, `threadMessage`: an agent's message takes its own `name` in place of Agent, and `at` may be left out.

## 0.215.4

### Fixed
- Page kit, `tree`: on a phone, the line beside a list no longer crosses a row that is open (since 0.215.3).

## 0.215.3

### Fixed
- Page kit, `tree`: the line beside a list ends at its last row, in a corner. It used to run on under it.

## 0.215.2

### Fixed
- Page kit, `inlineDetail`: a form in it has its 160px label column, so its fields start where an opened row's do. They used to start 40px further right.

## 0.215.1

### Fixed
- Page kit, `tree`: on a phone, a badge that wraps under a row's name starts where the name does, not at the row's edge.

## 0.215.0

### Changed
- Page kit, `bar`: a `busy` primary stays as wide as the button and its ▾ were before, so Updating… doesn't shrink it.

## 0.214.0

### Added
- Page kit, `tree`: `folds`, which branches the `expandAll` button speaks for. It reads Collapse all, and closes everything, while any of them is open. Without it the button works as before.

### Changed
- Page kit, `statusPick`: a set filter menu has a × that clears it, the menu drops its `''` (All kinds) choice and reads its name alone when nothing is chosen. A set menu reads its choice alone, Settings, and its accessible name and title say Kind: Settings. The menu keeps the width of the longest of its name and choices, at most 12 characters, so a pick moves nothing beside it; a longer choice ends in an ellipsis. A tool that still passes a `''` choice keeps working.

## 0.213.0

### Added
- Page kit, `bar`: a primary's `more`, its other ways in a ▾ joined to the button (never the button's own), and `busy`, shown but not pressable while what it started runs. `setPrimary` given the same words, ways and `busy` again keeps the button, the focus and an open menu, so a redraw never loses a press.
- Page kit: `binButton`, a Remove drawn as a bin.
- Page kit, `inlineDetail`: `corner` (nodes at its top right, such as + Add and a bin) and `lines` (each action on a line of its own).
- Page kit, `settingLine`: `top`, the name level with the first row of a control that has several.
- Page kit: `formActions`, a form's buttons in the value column, right under its last field, with no rule above them.

### Changed
- Page kit: on a phone, what a wrapped tree row holds under it starts 12px from the row's left edge, clear of the coloured edge of a changed or picked row. An inline detail there stays where it was.

### Fixed
- The page standard and the laying-out-a-page skill say a ▾ lists the other ways, never the button's own. They said it lists every way.

## 0.212.1

### Fixed
- Guide: galley's walk says what to do while Revise isn't there yet: write what you'd change and press Add instruction.

## 0.212.0

### Added
- `third-party.json`: what this module embeds that someone else wrote (marked in the page kit, xterm in the split page). From tools-actions v0.31.0 a tool's release reads it to write the THIRD-PARTY-NOTICES.txt in its archives, and fails when it is missing.
- `App.HasBuiltin(word)`: whether a word is a command every tool gets from this module (version, help, update, login, logout, man, commands) or a flag spelling of one, so a tool that reads bare words as something else needs no list of its own.
- Page kit, for forms: `fieldRow` (one line of inputs, menus and buttons with its help and problem), `fieldGrid` (rows whose parts line up) and `rowsField` (a list typed one item a row); `textField` takes `type`, `labelHidden`, `required` and `suggest`; `pickField` takes `menu: 'list'` (a long menu with a detail on each choice), `search`, `disabled` and `data`.
- Page kit, for how a thing stands: `badge`, `statusDot`, `notice`, `progressBar`, `stepList`, `factList` and `walkBar`, one set of tones for all of them; `stageTrack`'s `plain`; `timeText` and `agoText`.
- Page kit, `tree`: `openAll`, `reveal` and the `expandAll` button; a node's `strong` and `wrap`; a badge's `tone` and `title`.
- Page kit, `bar`: `account`, `tool`, `theme: false` and a primary's `short`.
- Page kit: `button` (`title`, `data`, `submit`; `buttons` too), `linkButton`, `card`'s `end`, `sticky` and `stickyActions`, `cardLine`'s `keep` and `under`, `fold`'s `plain`, `copyBox`'s `quiet`, `comboButton`'s `title`, `data` and `disabled`, `joinedSwitch`'s `size`, `disabled` and counts, a sheet's `setAction`, `thread`'s `actions` and `status`, `sortedList` groups' `action`, `rowMenu`'s `align`, a stage's `failed` state, `.kit-pill.danger`, a message's `stateLabel`, and `always` on a filter with no count.
- Page kit tokens: `--kit-indent`, `--kit-radius`, `--kit-radius-control`, `--kit-size-title`, `-body`, `-control`, `-meta`, `-label`, and `--kit-leading`. `KIT_WIDTHS.phone` is 640. Classes `.kit-say`, `.kit-value` and `.kit-pill.muted`.

### Changed
- Page kit: the bar's section buttons, where they don't fit, are one button that lists them all; on a phone they used to scroll out of sight.
- Page kit: on a phone, what is beside a band's title goes on its own small line where it would be cut, and a note box's buttons go under it.
- Page kit: a chosen filter in the band is tinted with the signal's edge instead of filled, so the one filled thing on a page is its main button (and a track's current stage).
- Page kit: the bar's ⋯ has no dot while the page is connected; it shows on the button's corner when the page is polling, offline, signed out or out of date.
- Page kit: a thread's times read as `timeText` has them, with the whole moment on hover.
- Page kit: the bar's needs-you button reads "2 need you" in every tool, whatever its pages are ("2 plans need you" before), and doesn't count the page you are on.
- Page kit: `sortedList` columns with no labels draw no header, and on a phone an empty cell draws no line. A tick with a detail has its box level with its words.
- Page kit: `versionField` reads Stays at a version / Follows new versions, and `newest 0.6.0 · here 0.5.0`.

### Fixed
- `<tool> logout -h` and `<tool> logout --help` print the command's help. They signed the machine out. Dispatch now answers `-h`, `--help` and `-help` itself for every built-in command, and for a tool's own in its place, whether or not it declares help text. A tool's other commands are as before: one that declares no help text answers `-h` in its own `Run`.
- `<tool> update -h` and `<tool> update --help` print the command's help. They downloaded and installed the latest release.
- `splitpage`: the page connects again by itself when its server comes back, or after a dropped connection. It follows Light / dark. A session opened somewhere else says so, and an ended one no longer says to reload.
- Page kit: a row's menu is as wide as its longest line, and a band's filters fade at an end with more past it (where the browser has scroll-driven animations).
- The first walk's notes: its button reads OK, Open ▾ is named with its three places, and the folders step names the form.
- Page kit: a pill never breaks over two lines, and a button that is a link has no underline.
- Page kit: a badge is whole in a card's head and as high as a pill in the band, and the Share menu stays inside the window from a button at its left.
- Page kit: a count's dot in the band's pills has its space back (`Behind · 4`), a detail's last buttons are as wide as their words, and a band's ⋯ keeps each item on one line.
- The guide says what diazo does today: each check of a verification has its own two answers, a kind is a package kempt installs, research can end in a feature map only for an app in a repo, and the record is published only to a private home repo.
- `auth`: the sign-in messages name the account page's **Connect and set up** (it was Set up a machine, a choice the page no longer has).
- `tmuxenv.SessionLabel` reads a session's label on tmux 3.4 and 3.5a. Those versions print the byte that separated the label from its flag as the text `\037`, so every label came back with it on the end.

## store 0.26.3

### Fixed
- `store/billet`: a refresh whose caller gives up (a closed page, a deadline) is finished and its new refresh token stored. Before, the token was lost after Cognito had spent the old one, and a refresh more than 60 seconds later was refused with `RefreshTokenReuseException`, which signed the machine out (billet #212).

## 0.211.0

### Added
- `claudeplugin`: `Spec.NoServer` renders a plugin that brings only skills: the manifest, with no `mcpServers`, no `.mcp.json` and no mod. Such a Spec needs only `Name`, and one with a `ServerName` too is refused. Every other Spec renders byte for byte as before.
- `claudeplugin`: `Tools()` gains cast and billet, both `NoServer`, and lists twelve. `Published()` is the ten the `subaud-tools` marketplace holds, in the order `Tools()` had them; a test of the published plugins loops over that one.
- `claudeplugin`: `WithoutPlugin(pkg, tool)` takes out of a decoded setup package what the tool's plugin brings, for a release whose setup is derived from a declaration that installs without kempt also use: the `subaud-tools` marketplace, `enabledPlugins."<tool>@subaud-tools"` and the tool's server in `channelServers`. An entry left with nothing to do goes; every `remove`, `remove-hooks`, hook, permission and other server stays. It takes the entries as `[]any` or `[]map[string]any` and leaves them so.

## 0.210.1

### Fixed
- `pageserve`: a serve no longer refuses to start with "already running" after a restart gave its old pid to another program. An entry and a session's presence record now carry `pid_start`, which tells the process that wrote them from a later one with the same pid; `Running`, `List`/`Inspect` and `SessionLive` remove a record whose pid is another process's now. Older builds ignore the key, and a record an older build wrote is judged by its pid alone, as before.

## 0.210.0

### Added
- `localweb.Config.OtherHosts` and `pageserve.Options.OtherHosts`: a handler for requests whose Host isn't the server's own, for a tool behind a proxy that sends it more names than its page's. A request must carry the token header, which is taken out before the handler sees it. None of the server's own routes answer there. Left out, every other Host is refused, as before.

## 0.209.0

### Added
- `setupbundle`: a bundle can carry the tool's Claude Code plugin. `Source.Plugin` (`Published`, `PiChannel`, `Codex`, `Files`) puts its files under `files/plugin/`, and `setup.json` is then `format: 2` with a `plugin` object. `BuildSource(tool, version, Source)` builds it, and `BundleCommand` uses it. It refuses a plugin with no `.claude-plugin/plugin.json`, a `PiChannel` other than `shared`, `own` or none, and a tool file already under `plugin/`. `Read` accepts formats 1 and 2 and returns the plugin as `Bundle.Plugin`, its files rooted at the plugin's folder and not in `Bundle.Files`. A bundle with no plugin stays format 1, byte for byte as before, and `Build` is unchanged. An older reader refuses format 2 with `setup.json format 2 is not supported (want 1)`.
- `claudeplugin`: `Tools()` is the list of the family's ten plugins, moved from the plugins repo's test, and `Tool(name)` finds one. `ToolPlugin(name, skills)` is that tool's rendered plugin with each skill's files at `skills/<name>/`, for its release.

## 0.208.0

### Added
- Page kit: `noteAt` does what a note on a document's words needs. Each part is optional, and a box that uses none of them works as before:
  - `foot()`: where the usable window ends, so the box stays above a docked send bar.
  - `onSend` may answer a promise. The box stays, locked, with "sending…", until it settles: it closes when it resolves, and says why, with the words kept, when it is refused.
  - `onEsc()` is asked first on Esc. True means the page used the key, and the box stays.
  - On the open box: `say(text)` writes a line under its buttons, `hold(why)` turns sending off and says why (`null` lets it go), `rename(on)` changes what it is on, and `show(false)` puts it aside with its words kept until `show(true)`.

### Changed
- `noteAt` never moves over its spot as words are typed. It picks its side when it opens, on `move` and as a keyboard comes up, by the height it opens at, and its text box is held to the room on that side and scrolls.
- An empty send in `noteAt` says "say something first" (it said nothing).

## 0.207.0

### Added
- Page kit, for reviewing something live (a web page, a picture, a 3D model):
  - `joinedSwitch({ label, choices, value, onPick })` (`switch.js`): a few short choices as one bordered group, the current one filled.
  - `KIT_SCREENS` and `screenPick({ value, onPick })` (`screens.js`): nine screen sizes, from a large desktop to a phone with each iPad both ways, and the menu that picks one. `setScale` puts how far the screen is scaled after its name.
  - `liveCard({ title, start, end, stage, onFull })` (`livecard.js`): a card for something that keeps running, its controls in one row ending in ⤢. ⤢ fills the window without copying or moving the stage, so an iframe doesn't load again. Keys pressed inside an iframe don't reach the card, so a page that should leave the full view on Esc has to pass the key on and call `setFull(false)`.
  - `pinLayer()` (`pins.js`): numbered pins over a design, at the places given to `set`.
  - `noteAt({ on, at, placeholder, sendLabel, more, onSend, onClose })` (`noteat.js`): a note box beside a spot, kept inside the window as it grows and as a keyboard comes up.

### Changed
- `versionField` draws Pinned and Rolling with `joinedSwitch`, so the current one is filled in the signal colour. The class `kit-ver-switch` is now `kit-switch`.

## 0.206.0

### Added
- Page kit: `fileEditor({ name, from, path, text, markdown, readOnly, readOnlyWords, onInput })` (`fileeditor.js`) draws one file in a card: its name and where it is from, its full path with a copy button, and for Markdown a Preview | Edit switch (Preview | Text when read only). Preview shows the front matter as a table, keys in order and values as written, then the body through `renderMarkdown`; Edit is the mono text box. A file that isn't Markdown shows the text box alone. Read only, the box takes no typing and a line gives the tool's words. It has no save: `onInput` reports the typed text, and `setText` takes the tool's text back without overwriting what is being typed.

## 0.205.0

### Added
- Page kit: `statusPick(row, { label, choices, value, onPick })` joins a dropdown filter to `statusPills` in the band. It fills when set, clears on `''` and scrolls with the pills on a phone. It returns the mounted `PickField`.
- `SUBAUD_KIT_DIR` (`page.KitDirEnv`): set to a checkout's `localweb/page/assets`, the page kit's assets are read from that folder at every request, with no modification time (so no `Last-Modified`), and a kit edit shows on the next reload with no rebuild. Unset, the embedded kit, exactly as before.

## store 0.26.2

### Changed
- A follow names the version the follower was shown: its body is `wire.LayerFollowRequest` (the `wire.LayerRef` with `Version`), and `Client.FollowLayer` takes that version. An offer at another version now is refused `not_shared` and nothing is followed, so a follower takes only the offer they were shown. Version 0 (or a bare `wire.LayerRef`) follows at whatever version is offered, as before. `store/storetest` refuses it the same way.

## store 0.26.1

### Changed
- A follower's `approve` names the move they were shown: its body is `wire.LayerApproveRequest` (the `wire.LayerRef` with the move's `URL`, `Commit` and `Version`), and `Client.ApproveLayer` takes that `wire.LayerMoved`. A layer whose move now is another (another repository, commit or version, or moved back and elsewhere) is refused `moved` and nothing is approved, so a follower is approved only for the place they were shown. `store/storetest` refuses it the same way.

## 0.204.0

### Added
- The page kit's spacing tokens: `--kit-pad-y` (14px) and `--kit-pad-x` (16px), a container's padding; `--kit-gap` (12px), the space between a stack's parts; `--kit-gap-tight` (8px), the space between controls in a row. Cards, sheets, the band, the thread, stacks, button rows and row slots use them.
- `inlineDetail` and `detailActions` (dom.js): an opened row's detail, `div.kit-detail.kit-stack`, padded 14px by 16px on every side with 12px between its lines, its setting lines on one 160px label column and one value column, ended by a slot row whose danger action sits at the right end. A tool's own padding on its detail (kempt's `detailBox`) can go.

### Changed
- A stack (`.kit-stack`, `card({ stack: true })`) is a flex column with `--kit-gap` between its parts, any `.kit-stack` and not only a card's body: its parts carry no margins, its card lines no padding (a line's rule is drawn in the middle of the gap), so a stack's lines sit 12px apart where they were 31px.
- A sheet's padding is 14px by 16px (was 14px 20px 18px), the same at its top and foot; its head sits 8px over its body and its buttons 12px under it; a note box ending its body adds no line space.
- The band's two lines sit in the middle of its 104px (17.5px above and below; were 16px and 19px), and a band with one line centres it.
- A card's head sits 8px over its body (was 6px); nothing in a card's body or the thread adds space at its top or foot (the thread's foot was 24 to 26px where its top is 16px).
- At 640px or less a tree node's control starts 32px in, where its under does (was 24px).
- At 640px or less a row's slot buttons wrap onto more lines when they don't fit whole, each slot at least its button's width, and an empty slot takes no room (a button was cut by up to 42px).

## 0.203.0

### Changed
- The page kit's tree: a branch's ▸/▾ toggle is drawn 24px (was 16px) with a press of 32px (44px on a touch screen, as the column toggles') and a hover state; rows stay 30px, and a child's line and the under/note text move 8px right with the toggle's growth.

## store 0.26.0

### Added
- Moving where followers get a published layer. `wire.PublishedLayer.Moved` (`wire.LayerMoved`: the Git repository's https `URL`, the `Commit` holding the version, its `Version` and `At`) says where followers get the layer now. Two ops join `wire.LayerOp`: `move` (the owner's, `wire.LayerMoveRequest{Name, Latest, To}`: with `To`, a `wire.LayerMoveTo` checked by `wire.CheckLayerMoveTo`, it moves the layer to Git, only while its latest version is `Latest`, `condition_failed` otherwise; with `To` nil it moves back to billet) and `approve` (a follower's, a `wire.LayerRef`: they take the new source and their record turns `wire.LayerApproved`, `approved`; `not_shared` on an offer, a copy or a layer that hasn't moved). A moved layer refuses `publish` and `offer` with the code `moved` (409, the collection code `wire.CodeMoved`, with its message from `wire.LayerRefusal`), while followers who haven't approved keep reading its versions; `wire.LayerLatestResponse` and `wire.LayerOffer` carry `Moved`, so a follower learns of the move from the reads they already make. An approved follower reads nothing more, and a move back makes them following again.
- `store/billet`: `Client.MoveLayer` and `Client.ApproveLayer`; `store/storetest` answers both in memory.

### Changed
- `store/storetest`: the owner reads their own layer's `latest` and any version, as billet lets them, with no follower record.

## 0.202.0

### Added
- settingslist: a choice's options can be the folders in a path on the device (`optionsFrom: {"folders": "~/..."}`), after its fixed options; `settingslist.ChoiceOptions` resolves them, reading the folder on every call (#335).

## store 0.25.0

### Added
- Published layers (`wire.LayerOp`, at `wire.LayerPath(op)` under `wire.LayersPrefix`, `/api/layers/`): a layer a person publishes on billet, apart from their setup and owned by them alone, with numbered versions (`wire.LayerVersion`, files as `wire.LayerFile`: path, SHA-256, size and mode) and the people it is offered to or followed by (`wire.LayerFollower`, `offered`, `following` or `copied`). The owner's ops are `mine`, `put`, `publish` (version N+1 only while the latest is N, `condition_failed` otherwise), `people`, `offer` and `stop`; the reader's are `offers`, `follow`, `copy`, `leave`, `latest` and `version`, each naming the layer by its owner's subject and its name (`wire.LayerRef`).
- `wire.CheckLayerName` (kempt's entry-name rule, letters, digits, `_` and `-`, at most 100) and `wire.CheckLayerFiles`. New codes `no_shared_workspace` and `not_shared`, both 403 by `wire.StatusOf`, each with a message kempt can show (`wire.LayerRefusal`).
- `store/billet`: a `Client` method per op (`MyLayers`, `PublishLayer`, which uploads the blobs billet lacks, `LayerPeople`, `OfferLayer`, `StopSharingLayer`, `LayerOffers`, `FollowLayer`, `CopyLayer`, `LeaveLayer`, `LatestLayer` and `LayerFiles`, which fetch and check each file's bytes). `store/storetest`'s server answers the ops in memory, with the caller `CallAs` names and who shares a workspace with whom set by `ShareWorkspace`.

## store 0.24.0

### Changed
- A signed call names the person's `Subject` on the billet that signs it (their stable id there, such as their sign-in's subject), inside the signed bytes (`wire.SignedCall`, message tag `billet signed call v2`). An approval names that `Subject` too (`wire.Approval`, `wire.ApprovalAddRequest`), and `Check` takes a call only when its `Subject` is the one its `Place` names, never "": two people on the approved billet who share a login no longer both reach the one person's collection.
- `store/billet`: `SetPointer`'s `wire.Pointer` answers the person's `Subject` on the approved billet, and `Approve(ctx, address, subject, doc)` takes it (bad_request with none, `wire.CheckSubject`). `store/storetest`'s server answers the person's login as their subject and keeps the subject an approval names.

## store 0.23.0

### Added
- Signed calls between billets (`wire.SignedCall`): the contract that lets a billet a person approved (say their work's) read and edit their collection on the billet keeping it, with their device off. A billet serves its Ed25519 public key as a `wire.KeyDocument` at `/api/billet/key`. A forwarded call carries the person's login, the workspace it came from, the tool, the state op and its request body (its bytes, base64), the collection's handoff number, the time, the signer's and the receiver's addresses, and an Ed25519 signature over a canonical encoding of them all (`Message`); `Sign` and `Check` (the approved key, five minutes either way of a given clock, the receiving billet's address and the person's place, and only the state ops a workspace machine makes) use the standard library alone.
- Approvals: records of a person's collection under the reserved partition `~approval`, so a handoff takes them along, with the ops `approvals/list`, `approvals/add` and `approvals/remove` on the person scope, from its owner only, add and remove at the collection's handoff number as any write. The pointer ops `pointer/get` and `pointer/set` keep, on an approved billet, where the person's collection is kept. An ordinary write to a partition starting `~` is refused (`wire.CheckUnreserved`), so no forwarded write can approve a billet.
- `store/billet`: `Client.Key` reads a billet's key document, from the client's own https origin only (plain http only on this computer), following no redirect, and refuses one naming another address. A collection's `Store` gains `Approvals`, `Approve` (with the address the person picked, refusing a key document that names another), `Withdraw`, `Pointer` and `SetPointer`.
- Addresses are kept and compared in one form (`wire.CanonicalAddress`: host in lower case, no https://, default port or trailing slash). A weak Ed25519 key (`wire.WeakKey`: a small-order point such as the identity, or a non-canonical encoding) is refused when approved and when a call is checked. `store/storetest`'s server answers all of them as billet will, serves its key document, and gives its key to tests (`Key`).

## store 0.22.1

### Added
- `wire.FolderTools`: the tools that join a billet workspace's folder (diazo, muster). billet's join, eject and attach copy these rather than every tool on `wire.Tools`, which now holds kempt.

## store 0.22.0

### Added
- Collections: a set of one tool's records with an owner, one authority (the local device or one billet deployment) and a handoff number. `wire` gains the person scope (`/api/state/~<login>/<tool>/<op>`), the collection header, `WriteRequest.Handoff` (a write naming a number the place doesn't hold is refused `moved`, naming where the collection is now), the `collection/*` ops, the digest and `kempt` on the list of tools. `local.OpenCollection` keeps one in the local database: only its owner writes, and a place that gave up authority keeps its copy read only.
- `store/handoff`: `Run` moves a collection's authority. The destination copies while the source takes edits, then the source stops taking edits, the destination catches up, and the two digests are compared; only when they match does the source finish and the destination take over. Each move is one attempt, staged at the destination beside the copy it keeps and sealed once compared; a mismatch, an unreachable place or a lost answer aborts both sides and changes nothing, and a move stopped after the source finished is completed by running it again.
- `store/billet` and `store/storetest`: the client calls and the test server for the person scope and the handoff ops, and the conformance suite run on collections. `store/localcopy.OpenCollection` follows a collection to its new authority after a move, sending its waiting changes there in order and never dropping one for a move it can't follow yet.

### Changed
- `store/join`: TestConcurrentDoneEjectingBothLand waits for every goroutine before it can end, failing or not: one left running after `t.Setenv`'s cleanup wrote the real `join.json`.

## 0.201.0

### Changed
- guide: the billet page, and the using-the-tools skill made from it, call the person's own computer a device ("on one device", "as they do on your device"), never a Mac. `setupcheck.Check.Name`'s example reads "This device".

## store 0.21.0

### Changed
- `store/localcopy`: a joined copy sends waiting record changes (`Send`) to billet ahead of earlier waiting files (`SendFile`), so a plan's change no longer waits behind a run's screenshots and videos, each of which is three round trips. A record change goes ahead of an earlier file only when it doesn't depend on it: none of its ops rests on the file's change and none writes the file's pointer key (`wire.FileKey(path)`: a delete, or a pointer change such as a recorded commit). One that does waits behind that file, and so does every later record change, so record changes keep their order among themselves, files keep theirs, a deleted file never comes back and a pointer never lands before its file. `Write` still waits until billet has answered every change sent before it, files included.
- `store/localcopy`: a refusal is still handed to `OnRefused` once, in the order the changes were made: a record change's refusal waits until every earlier waiting change billet hasn't answered yet (an earlier file) is answered or refused, so a file refused after it is handed back first.
- `store/local`: a fresh copy that carries a refill's waiting changes and refusals (`Carry`) numbers its own changes past every id the old copy gave out, refused ones included, so a change refused in the fresh copy no longer collides with a carried refusal's id and leaves the sender retrying it.

## 0.200.0

### Changed
- guide: laying-out-a-page's Mockups section keeps the kit's mockup starter for new screens on kit pages; a screen that already exists starts from its own rendered markup, and one built from a project's own components keeps that project's markup and styles.

## 0.199.0

### Fixed
- localweb/page: Long descriptions on ordinary card lines wrap inside the card on narrow screens. Setting controls keep their single-line layout.

## 0.198.0

### Added
- channelmcp: a `waiting` report says what the session waits on: `{event: "waiting", waiting: {kind: "tool", name, since}}` while a tool call runs, `{kind: "provider-error", message, at}` when a turn stopped on the provider's error, or `{}` for nothing. A harness sends it when it changes and each time it connects; the tool's `OnReport` gets `ReportWaiting` with one token, which `ParseWaiting` reads into a `Waiting` ("" is nothing). A message's token-like runs become `[redacted]` (`RedactSecrets`, exported: keys starting `sk-`, `pk-`, `ghp_`, `gho_`, `xox?-`, a `Bearer` credential, any run of 20 or more of `[A-Za-z0-9_-+/=]`), then names and messages are cut to `MaxWaitingText` (300) characters; a tool's arguments are never carried. A waiting of a kind this version doesn't know is ignored silently, as an unknown event is, and an older tool ignores the whole event.
- channelmcp: `<tool> report waiting tool <name> <since>` and `<tool> report waiting none`.
- pageserve: a shared channel keeps the session's last `waiting` (a clear included) and posts it again to a serve that hasn't had it (a restarted serve, or one a post failed to reach), as it does `activity` and `wakeups`.
- claudeplugin: the mod reports `waiting tool <name> <since>` for the earliest tool call (from its `tool.call` hook, the permission prompt included) still running 5 seconds after it started, `waiting none` when none is, and `waiting none` once at session start. The mod sends no provider error: no mod API event carrying one was found (Claude Code 2.1.346). A tool's committed plugin changes on its next regeneration.

## 0.197.0

### Added
- pageserve: a shared channel's hello reads its pid's start time once (`ps` with `LC_ALL=C`, `TZ=UTC`) into `Identity.Started`; `ProcessStarted(pid)` exports the reader. A tool that wants to tell a session it can't hear from one whose process is gone sends both in its own `PresenceBody`; the default presence body is unchanged, so tools that decode presence strictly are unaffected.

## 0.196.0

### Added
- Page kit: `vaultSave({home, name, value, tool})` and `vaultRemove({home, name})` (`vault.js`) save and remove the signed-in person's key in billet's vault from the browser: PUT and DELETE `/api/me/secrets/<name>` at home's origin with billet's cookie, `X-Billet: 1` and the body's hash, renewing the sign-in once on a 401. Each settles `{ok: true}` or `{ok: false, error}` with billet's refusal; the value travels only in the PUT's body.

### Changed
- Page kit: the ask sheet (`listenForAsks`) saves through `vaultSave`; what it sends and says is unchanged.

## 0.195.0

### Added
- `settingslist`: each `Setting` has a `Default`, the value the tool uses when its file holds none: a string for text and choice (a choice's is one of its options), true or false for onOff, a list of strings for list, and a string per workspace for a per-workspace setting. `Validate` requires it and checks it fits the kind; an empty list encodes as `[]`. On the wire it is `unknown`, since wiregen has no union of string, boolean and string list.
- Page kit: a `tree` node takes `control`, drawn at the end of its line, and `under`, drawn on a line of its own beneath it. Presses and keys inside either stay with the control, and a redraw keeps the focus there. On a phone the control goes under the label.

## store 0.20.0

### Added
- `store/toolkeys`: `Remove(ctx, name) (removed bool, err error)` deletes the caller's own key where it is kept: without billet its line is dropped from creel's `keys.env` under the same lock and atomic write as `Write` (every other line kept); on a laptop with a billet join it runs `billet secret remove NAME`, exit 2 meaning not there and exit 3 an error saying to sign in; on a billet workspace it is `ErrNoWriteHere`. `removed` is false when the name wasn't there. No value is in any error.

### Changed
- `store/who`: `Name(ctx)` answers this computer's login (`os/user`) on every machine, joined to billet or not; a billet workspace's login is already the member's. git's `user.name` is no longer read. It errors only when the OS gives no login.

## store 0.19.0

### Added
- `store/castroots`: `WithWorkspace(data, folder, name, place, expand) ([]byte, bool, error)` is the roots file's writer over the file's bytes: the new bytes and whether they changed, with every rule `AddWorkspace` has (a folder already in that workspace leaves the file as it is, a folder another workspace names is `ErrHeld`, a place only for a new workspace). `expand` turns a written path into a whole one, so a caller writing another person's file (billet-agent, as the person) expands `~` as that person. Whether the folder exists stays the caller's to check. `AddWorkspace` stats the folder, reads the file, calls it with `Expand` and replaces the file as before.
- `store/castroots`: `WithPlace(data, name, place) ([]byte, bool, error)` sets a workspace's place: the first `plans(<name>):` line is rewritten in place, or one is added after the workspace's last line; every other line is kept byte for byte, and nothing changes when it already says `place`. Refused for a name or place that is not plain, or a workspace no line names.
- `store/who`: `Name(ctx)` answers who you are: on a billet workspace machine (a join whose `Folder` is `/`) this account's login, else `git config --global user.name`, trimmed; an error when neither gives one.

- `store/toolkeys`, the one place a person's keys are kept for every tool. `Here()` is this machine's `Place`: `billetVault` on a billet workspace (billet-agent's secrets socket exists) or a laptop with a billet join (`store/billet.LoadJoins`), else `thisComputer`. `Read(ctx, name)` and `Write(ctx, name, value)` read and save the caller's own key there: the secrets socket on a workspace (where `Write` is `ErrNoWriteHere`), `billet secret NAME` and `billet secret set NAME` (the value on stdin) on a joined laptop, and creel's `keys.env` (0600 in a 0700 folder, creel's line format and atomic upsert) without billet. `ReadFor(ctx, name, login)` is a member's key for the shared serve on a workspace. There is no fallback between places: billet signed out (exit 3) is an error saying to sign in, never not set. `Line(place, name)` is the page's words for where a key is kept, and `Name(s)` the key-name rule. creel's socket reader and `billet secret` reader (exit codes, 30-second limit, 64 KiB bound) move here from tackle. No value is in an error or argv. It sits in the store module because the root stays stdlib-only and it reads billet's joins.

## 0.192.0

### Added
- `pageserve`: every serve answers `GET /api/kit/settings?of=<section>` (`SettingsPath`), behind the page's token like the rest of its API: it starts kempt's serve when it isn't running (`StartTool("kempt")`) and answers 303 to kempt's entry URL plus `#layers?filter=settings&of=<section>`; 400 for a section that isn't a plain name (lower-case letters, digits, hyphens), 502 with why when kempt can't start. `SettingsAddress(section)` builds the address. A tool's ⚙ row is `frame({ settings: { href: '/api/kit/settings?of=<section>' } })`; `kit.d.ts`'s `FrameSettings` and laying-out-a-page say so.
- `settingslist`: `Setup(base fs.FS, l List) (fs.FS, string, error)` puts a tool's encoded list into its setup bundle at `settings/<tool>.json` and returns the `[[packages.integration.managed-file]]` step placing it at `~/.config/kempt/settings/<tool>.json`. `settingslist/cmd/check <dir>` loads a folder of lists and fails, naming the file and its first differing line, on any list that isn't `Encode`'s exact bytes.
- `localweb/page`: `LookPath()` (`~/.config/subaud/pages.json`) and `Look()` (`"light"`, `"dark"`, or `""` for no file or `"system"`).

### Changed
- `localweb/page`: every page's look is one file, `~/.config/subaud/pages.json` (`{"look": "light" | "dark" | "system"}`), written by your kempt layer. `page.With` serves `/_kit/boot.js` with that look filled in at each request (no Last-Modified), so it applies before first paint; `FS()`'s boot.js stays static and follows the system. boot.js no longer reads `data-tool` or localStorage.
- `localweb/page`: `initTheme(tool, control)` reads the look from the root's `data-theme` and never reads or writes localStorage. `Theme.set` still forces a look, on that page alone and never stored, so a tool's `?theme=` screenshots keep working; **breaking** `Theme.cycle` is gone (no tool calls it). The control's title reads `Light or dark: <mode>, set in Layers under Pages` and a click opens `/api/kit/settings?of=pages`.

## 0.191.0

### Changed
- `guide`: the public guide links name the tools' new addresses: `https://casebook.subaud.tools/guide/`, `https://galley.subaud.tools/guide/` and `https://kempt.subaud.tools/guide/` (the old `<tool>.tools` pages redirect there). The `Config.Domain` example in `app.go` and the README is now `kempt.subaud.tools`.

## 0.190.0

### Added
- `localweb/page`: a `tickList` item takes `disabled`: its input is disabled, so it can't change and `onChange` never fires for it, and `.kit-tick:has(input:disabled)` reads in `--kit-muted` with no pointer cursor. Typed in `kit.d.ts` (`TickListItem.disabled`).

## 0.188.0

### Added
- `channelmcp`: `(*Server).SetTools(tools []Tool) error` replaces the list tools/list answers and sends `notifications/tools/list_changed`, queued after every notification sent before it, so the client lists again. Safe from a tool's `Call` and alongside tools/list. Before `Run` attaches the writer it only replaces the list; after `Close` it returns `ErrClosed`. initialize now declares `capabilities.tools.listChanged: true`. A server that never calls SetTools answers as before.
- `pageserve`: a tool's `Spec.Call` changes its own connection's tools with `ch.Server.SetTools`; on a shared channel each session's connection has its own Server, so another session's list is untouched.

## 0.186.0

### Changed
- claudeplugin: the Claude Code mod reports `activity working` again every 5 minutes (`BEAT_EVERY = 300000`) while a turn or a subagent runs, on a chain of `$.clock.after` that ends when the session goes idle, so a long turn can be told from a session that went quiet. Plugins that render the mod pick it up on their next `CLAUDEPLUGIN_UPDATE=1 go test ./...`.

## 0.185.0

### Added
- guide: an optional `extra: true` in a tool's front matter, parsed into `Tool.Extra` and carried to the Guide data as `extra`, as `beta` is. casebook, muda, sift, imprint and cull are extras. The using-the-tools skill puts "(extra)" after an extra's name and tells the agent to check its command is on the PATH before using it and, if it isn't, to ask and then run `kempt adopt <name>` and `kempt apply -yes`.

## store 0.18.1

### Fixed
- `store/billet`: a refresh token Cognito refused is asked about once. A refused refresh (a `*CognitoError` 4xx that is not a throttle) is now recorded in `session.json`, under its lock, as the entry's new `refused` field (`Session.Refused`: Cognito's reason, "RefreshTokenReuseException: Refresh token reuse detected"). While an entry carries it, every call that needs new tokens, from any process on the machine, gets the same sign-in-again error ("the sign-in to <address> was refused (<reason>): run billet signin ...", still `ErrSignIn`) without calling Cognito; a process that waited on the lock while another was refused reads the record and makes no call either. A new sign-in replaces the entry, so its refresh token is asked about again; a sign-out removes it. A throttle, Cognito's own failure or a network error is not recorded and is tried again, as before. Before, nothing was written on a refusal, and `store/localcopy`'s follower (and its sender, when a change waits) tries again after every error, a sign-in to renew among them, from 1 second doubling to once a minute, so each long-running server on a signed-out machine asked Cognito about the same dead token once a minute for as long as it ran. On 10 December a Mac's sign-in was revoked and, in the 26 minutes until the person signed in again, its servers made about 108 more refused `GetTokensFromRefreshToken` calls, one every 14 seconds; an earlier, longer lockout reached about 2,700 and Cognito began throttling. A `session.json` with no refused entry is written byte for byte as before, and a binary built on an older store ignores the field.

## 0.184.0

### Added
- `localweb/page`: a `wizard` step may carry its own state, and a card may be no step. Each of `steps` is `{ key, label, state? }`, `state` one of a stage's `'done'`, `'now'` or `''` (to come): when any step of the list carries a `state`, the track draws the given states and a step with none is to come; when none does, the positional rule stands (done before `at`, now on it, nothing after), so a wizard written before draws as it did. There is no skipped state: a caller shows a skipped step in its label ("– Your AWS"). When `at` names no step of the list (or is left out), the card is no step: no stage is made now by position, the band has no "step N of M", and the card's top line (`p.kit-wiz-step`) is the new `label` given with the card (`show({ at: 'install', label: 'Install · stopped', question: … })`), or is not drawn when no `label` is given; Back's default label there is Back. Before, such an `at` drew the first step. `label` is unused when `at` names a step. Typed in `kit.d.ts` (`WizardStepKey.state`, `WizardStep.label`, `WizardStep.at` now optional), in `PAGE-STANDARD.md` and on the layout starter's wizard page.

## 0.183.0

### Added
- `localweb/page`: `addWorkspaceForm(o)`, the one form every tool adds a workspace with (a workspace is a name one or more folders share), built from `textField` and `pickField`; typed in `kit.d.ts`, on the mockup starter and in `PAGE-STANDARD.md`. **Folder** (mono, a path), then **Workspace name**, which starts as the folder's last path part and follows the folder until the person types in the name. Its hint reads "A new workspace. The name starts as the folder’s; change it to the project’s.", or, when the name is one of `o.workspaces` (a name, or `{ name, folders }`), "Joins shop, which has ~/code/shop-api. Work started in either folder is filed under shop." ("Adds this folder to shop" for a workspace given without folders). With `o.places` and a new name, **Specs and plans go to** is a `pickField` with "Kept on this laptop only" first and chosen, then the places, and `o.placesHint` under it; while the name is a workspace's it is hidden. The form is inset under the field that opens it (`.kit-add-inset`, the one new rule; `inset: false` draws it flush in a card of its own), draws no button and saves nothing: `o.onChange` hears `{ folder, name, place }`. `o.error` or the returned `setError(text)` puts a line under Folder (a hint line with `role="alert"`: the kit's fields have no error look), cleared when the folder changes; `setPlaces(places, hint)` replaces the places for the folder typed. It returns `{ el, value, setError, setPlaces }`.

## store 0.18.0

### Added
- `store/castroots`: a workspace is a name several folders can share. The roots file takes two more lines beside a bare path and `workspace:<path>`: `workspace(<name>):<path>` (the folder is one of the folders of the workspace `<name>`) and `plans(<name>):<owner>/<repo>` (the place that workspace's specs and plans are published). A name is letters, digits, `.`, `-` and `_`; a line that only looks like one of these is read as a bare path, as before. `Line` gains `Name` (empty when none is written) and `Place`, and a plans line is the new `KindPlans`, with an empty `Path`. `Load` fills the new `Roots.Named`: each written workspace as a `Workspace` with its `Name`, its `Folders` in file order and its `Place`; `Roots.Workspaces` is still every workspace line's folder. `NameFor` answers the written name for a folder under any of the workspace's folders, `DirFor` its first folder, and the new `Workspaces()` lists every workspace, the written ones and then each root's folders. A file written before reads as it did, but for one case: of two workspace folders one inside the other, `NameFor` now answers the deepest, where it answered the first in the file.
- `store/castroots`: `AddWorkspace(folder, name, place)` writes a folder into the roots file: `workspace(<name>):<folder>`, or `workspace:<folder>` when the name is the folder's base name, with the folder as given (`~/code/shop-api` stays so), and `plans(<name>):<place>` after it for a workspace the file does not have yet. It makes the file when missing, writes nothing when the folder is already in that workspace, refuses a folder that does not exist or that another workspace's line names (`ErrHeld`), keeps every other line byte for byte, and replaces the file through a temp file and a rename (a roots file that is a link stays a link).
- `store/workspace`: `For` answers the written name for a folder of a named workspace.

## store 0.17.1

### Fixed
- `store/billet`: `CognitoError` is exported, so a `Cognito` other than the built-in one (a test's fake) can refuse a refresh: return a `*CognitoError` with a 4xx `Status` to say to sign in again. Since 0.17.0 any other error from `Refresh` is one the caller tries again after.

## store 0.17.0

### Fixed
- `store/billet`: a sign-in's refresh holds `session.json`'s lock from its read to its write, and a process that waited on the lock uses the tokens the first one stored instead of refreshing again. billet's app client rotates refresh tokens (only the newest is good, and a spent one used again revokes the sign-in), so two processes refreshing at once kept one rotated token and dropped the other; when Cognito had kept the dropped one, the next refresh was a reuse and signed the machine out. On 10 December three refreshed in one second on a Mac and its sign-in, good until 9 January, was revoked an hour later.
- `store/billet`: a refresh Cognito refuses says to sign in again with Cognito's reason ("the sign-in to <address> was refused (RefreshTokenReuseException: Refresh token reuse detected)"), no longer "has ended", which is now said only when the sign-in's own end has passed. A refresh that is throttled, that Cognito fails, or that can't reach Cognito is an error that is not `ErrSignIn`: the store tries again and the feed reconnects, and `session.json` keeps the refresh token.

## 0.182.0

### Added
- `localweb/page`: `signin.js`, the billet sign-in-ended state (re-exported from `kit.js`, typed in `kit.d.ts`). On a billet workspace CloudFront answers a request whose workspace cookie ran out (12 hours) with 403 and billet's sign-in page, which billet marks with `X-Billet-Signin: <billet's start page>?w=<workspace>` (billet's next release). `createApi` and `live` hand every answer to `signInSeen`; on the first with the header, for good: every `live()` of the window stops (no stream, no polls) with the new status `signin`, never `down`, and one started after starts stopped; the request throws an `ApiError` whose new `isSignInEnded` is true and whose message is `Your billet sign-in ended` (`SIGNIN_TEXT`), never the answer's body. In the top window with no typed text on the page (`typedText`: a textarea or text-like input whose value differs from its `defaultValue`, or a contenteditable whose text changed since it first took the focus), the tab goes to the header's address with `then=open` and `to=` its own address, and the bar's pill reads "Your billet sign-in ended: taking you to sign in…"; otherwise it reads "Your billet sign-in ended:" with a Sign in button that does the same (`goToSignIn`; it posts no `/signin`). A page in a frame draws nothing and posts `{type: "kit.signin", to}` to its parent. Also `signInHeader`, `signInAddress`, `signInEnded`, `onSignInEnded`, `endSignIn` and `SIGNIN_HEADER`.
- `bar`'s `setLive('signin')`: the red signed-out pill (`.kit-live.kit-signedout`, `data-state="signin"`, the ⋯'s dot `signedout`) with those words. A bar draws it itself whichever request heard the header, and keeps it whatever else is asked of it. A 401 is still "Signed out:" with Sign in again, and a 403 without the header is as before.
- `splitpage`: the split page reads the header on its own requests (the terminal's reconnect check, the bar's tool start, a paste, Start it again) and takes `kit.signin` only from its own frames' windows, with an http(s) `to` on the origin of the place's home, which must be an absolute https address: a split page with no billet home ignores every `kit.signin`. It shows the pill once in its bar, before Terminal, with Sign in; it goes by itself only as the whole tab with no tool tab open (it can't read a tool frame's boxes) and no typed text on its own page. Either moves the whole tab with `to=` its own address less any `?t=`. The terminal keeps its last output: no "reload to reconnect" line and no raw answer.

## 0.181.0

### Added
- `cast`: `NewOptions.Env`, set in the new session's environment. `New` sends each entry as `--env=KEY=VALUE`, sorted by key, after the other flags and before `--command`. Needs a cast that takes `cast new --env`; an older cast refuses it with exit 2.

## store 0.16.0

### Changed
- `store/localcopy`: the watcher names a copy behind billet from the oldest answer of billet's that the copy's cursor hasn't reached, not the newest. A copy whose pushes stopped while it kept sending writes now logs "copy behind billet" within `StepLimit`; before, billet's newest answer stayed fresh and the line never came (70 minutes on timewalk on 9 December). It logs once per stall: again only after the copy has caught up past every answer held during the stall and falls behind once more, so a recovery that catches up in batches logs no second line. It still only reports.

## 0.180.2

### Fixed
- `localweb/page`: when the masked sheet's Save comes back signed out (billet's sign-in cookie lasts an hour and only billet's own page renewed it), the sheet renews the sign-in once through billet's `/api/session/refresh` and saves again, as billet's start page does. Needs billet 0.109.1, whose refresh answers a workspace tool's page.

## 0.180.1

### Fixed
- `localweb/page`: the masked sheet's Save sends `x-amz-content-sha256`, the SHA-256 of its body, as billet's own page does. CloudFront signs requests to billet's API function with origin access control and refused the sheet's PUT without it, which the browser reported as "billet couldn't be reached". The hint names billet's Settings page, where secrets now live.

## 0.180.0

### Added
- `localweb/page`: `textField`'s `secret` option, a masked field for a secret's value: `type="password"`, `autocomplete="off"`, no spellcheck, `autocapitalize="none"`, and the attributes password managers skip a field by: `data-1p-ignore` and `data-op-ignore` (1Password's documented pair), `data-lpignore="true"` (LastPass), `data-bwignore` (Bitwarden) and `data-form-type="other"` (Dashlane). Typed in `kit.d.ts`.
- `localweb/page`: `tickList({ items: [{label, detail?, value, checked?}], onChange? })`, ticks one per line in `div.kit-tick-list`, stacked 8px apart at every width, each the kit's `tick` with its words and an optional muted detail (`.kit-meta`) under them; a long label wraps inside the list. `onChange` gets the tick's value and checked. It returns `{el, ticks}`, each tick `{el, input}`. Re-exported from `kit.js`, typed in `kit.d.ts`.

### Changed
- `localweb/page`: the masked sheet's Value field is `textField` with `secret`, so 1Password, LastPass, Bitwarden and Dashlane no longer offer to save the secret as a login.

## 0.179.0

### Added
- `localweb/page`: `asks.js`, the masked sheet for an agent's ask for a secret on a hosted workspace (re-exported from `kit.js`, typed in `kit.d.ts`). `listenForAsks({ home, workspace, tool })` polls billet-agent's `GET /_billet/asks` on the page's own host every two seconds while the page is visible, and once more when it comes back; it expects a JSON list of the signed-in person's open asks, oldest first, each `{id, name, work, why?, workspace?}`. An ask with no sheet open opens one (`sheet`, `canDismiss` no, so Esc and the backdrop don't close it): "Your agent wants a secret", "Your agent in <workspace> (<work>) asked for this" and the ask's why, Name read-only, Value a password field with autocomplete off, the vault hint, Save, Cancel and the error line. Save PUTs `{value, source: <tool>}` to billet's `/api/me/secrets/<name>` at the origin of the place's home, with `credentials: 'include'` and `X-Billet: 1`, the one request that carries the value; a 2xx POSTs `{"answer": "saved"}` to `/_billet/asks/<id>/answer`, empties the field and closes; a refusal keeps it open with "billet couldn't save it: " and billet's JSON `error` (a 401: "you're signed out. Sign in again and press Save."). Cancel answers `cancelled`. A sheet whose ask has left the feed closes at the next poll. With a home that isn't an absolute http(s) address it returns null and asks nothing; one listener runs per window.
- `bar` starts it once the guide's `place` arrives, in the top window only (none inside a frame), and its handle's `asks` settles with the listener or null; `o.asks` swaps its fetch and timers for tests.
- `splitpage`: on a hosted place (an absolute `home`) the split page loads `/_kit/asks.js` at run time (kept out of the bundle with esbuild's `--external:/_kit/*`, typed from `kit.d.ts` through `tsconfig.json`'s `paths`) and listens itself, with the place's tool on its own host (cast) as the source; its own split page on a laptop (home `/`) loads and asks nothing.

## store 0.15.0

Breaking: the state API's file ops change meaning in place, so this store needs a billet that serves them (billet's next release), and an older store can't save or open files against that billet. Files already stored are untouched.

### Changed
- `store/wire`: a file's bytes no longer travel in JSON. `MaxFileBytes` is 20,000,000 (was 4,000,000). `FilePutRequest` carries `Path`, `Size` and `SHA256` (lower-case hex) instead of `Data`, and `FilePutResponse` answers a `Link`, a `FileLink` (`URL`, the `Header` the request must send, `Expires`). The new op `OpFileCommit` (`files/commit`, `FileCommitRequest` with the same path, size and hash, `FileCommitResponse` with the pointer `Item`) writes the pointer once bytes of that size and hash arrived, and is refused with `bad_request` otherwise. `FileGetResponse` answers the pointer `Item` and a download `Link` instead of `Data`.
- `store/billet`: `PutFile` hashes the bytes, calls `files/put`, PUTs them to the link with its headers, then calls `files/commit` and returns its pointer; a link that refuses the PUT is an error with its status and the start of its answer, and nothing is committed. `GetFile` calls `files/get`, GETs the link and checks the bytes' size and SHA-256 against the pointer. A transfer over a link may take 5 minutes. A file over the cap is refused naming it before any call, as before.
- `store/storetest`: the server serves file links from its own HTTP server (`LinkTTL`, 15 minutes), taking a PUT only of the size and SHA-256 it signed (with S3's `x-amz-checksum-sha256` header) and committing only matching bytes. The conformance suite adds a 12 MB round trip. `store/local` takes the new cap.

## 0.178.0

### Changed
- `pageserve`: `MaxUpload` is 20 MB (`20 << 20`, was 10 MB), so a pasted or dropped file up to 20 MB is taken; the refusal reads `a file is at most 20 MB`. PAGE-STANDARD says 20 MB.

## 0.177.0

### Changed
- `guide`: diazo's entry says the record lives in diazo's database and is published to your repo, names the four kinds (feature, investigation, system design, verification) with when to reach for each, and adds diazo on billet and the ask "Check with diazo that ‹what was built› works.". billet's entry covers workspaces without AWS, Settings and its sign-ins, billet-agent, and kempt and casebook on a workspace. "How they fit together" now answers which tool for which job and which kind of diazo work, and tells diazo's packages from kempt's.

## 0.176.0

### Added
- `channelmcp`: the `wakeups` report (`ReportWakeups`). A harness sends `{event: "wakeups", wakeups: [{fire_at: <RFC 3339>, reason?: ...}, ...]}` over `notifications/channels/report` whenever the session's pending wake-ups change and each time it connects, an empty list when none is pending, so a tool that can't read the harness's own state (diazo serve on a billet machine, which can't read pi-wakeup's files in each person's home) learns them. `OnReport` receives `ReportWakeups` with the fire times as the token: sorted, in UTC, RFC 3339 with nanoseconds, comma-joined, `""` for none. A missing or null `wakeups`, or any `fire_at` that isn't RFC 3339, makes the report malformed: it is ignored and logged, as activity's is. `ParseWakeups(token)` reads the token back into its times (`""` is nil), so diazo and other tools don't repeat the format. Only pi sends it: there is no `<tool> report wakeups`, and `ReportCommand` refuses it as before.
- `pageserve`: a session's channel keeps its last `wakeups` report beside its last activity and posts it again to a serve it hasn't reached (a restarted serve, or the same one after a failed post), so a serve that restarts still knows the session's wake-ups. A last report of none pending (`""`) is posted again too.

## 0.175.0

### Added
- `cast`: the shared cast client, the generic part of diazo's `internal/launch`. The JSON types cast's commands print: `Session` (diazo's model fields, hail's `state`, `unread` and `action_required`, the `busy_panes` diazo's machine verdict reads, and billet-agent's `last`), `List`, `Started`, `Defaults` and `ModelChoice`, `Switched` and `HeldSwitch`, `LiveSession` and `Restored`. The rules `FindSession`, `SameSocket` (cleaning both sides, as diazo's does), `SessionName` and `ModelName`. cast's exit codes `ExitUsage` (2: cast needs updating) and `ExitRunning` (3, from `cast new`, which `New` answers as `ErrRunning`). `type Command func(ctx, args ...string) *exec.Cmd` builds the command, so each caller starts cast its own way (diazo in a session of its own, billet-agent as the member with `runuser`, hail plainly), and `ListSessions`, `New`, `Split`, `Stop`, `ReadDefaults`, `FindWorkspace`, `SwitchModel`, `CancelModel`, `Live` and `Restore` run it, each returning its typed answer and cast's stdout as printed. A failed run is an `*Error` carrying the arguments, the exit code, stdout and stderr, so the caller keeps its own wording; stdout that isn't the command's JSON is an `*AnswerError`. `SwitchModel` reads an outcome even when cast exits non-zero (`still` exits 1), answers cast exiting non-zero with none as `Refused` (its last stderr line, else `cast model <session> exited <code>`), and its `Watch` hears stderr as it arrives (`HeldMark`) and caps stdout. Only `SwitchModel` takes an exit 0 that a child holds past the command's `WaitDelay` as answered; every other function reports it as an `*Error` with code 0 and `exec.ErrWaitDelay`.

## 0.174.0

### Added
- `peercred`: the process on the other end of a unix socket, read from the kernel with `syscall` alone. `UID(conn) (uint32, error)` uses SO_PEERCRED on Linux and LOCAL_PEERCRED on macOS (billet's two copies), and returns an error elsewhere; a connection that is no unix socket is an error. `Login(conn) (login, root, err)` is its login, with uid 0 `root` without a lookup (diazo's). Reading a peer on macOS doesn't turn on muster's or diazo's shared mode: each keeps its own Linux-only flag.
- `channelmcp`: `Schema(s)`, `Pretty(v)` and `OneLine(s)`, the helpers five tools copied; `ReplyDescription`, `ReplySchema` and `ReplyTool(tool)`, a Send tool's `<tool>_reply` as cull and sift define it, byte for byte; and `Reply(ctx, tool, do, session, ids, state, text)`, its handler: no session id is `this <tool> channel has no session id …`, the body goes to serve's `POST /api/agent/reply` through `do` (a `pageserve.Client.Do`), a 409 comes back as serve's reason alone and the answer is the ids and the state.
- `pageserve.StatusError.Status()`: the answer's code and message, which `channelmcp.Reply` reads without importing pageserve.

## threadstore 0.2.0

Requires tools-common v0.171.0 (was v0.40.0).

### Added
- `threadstore/agentapi`, cull's and sift's shared agent routes. `Sessions` keeps each session's harness and label over a `pageserve.Delivery` (`Touch`, `Present`, `Label`, `Harness`). `API` serves `Presence` (204, no deliver; `Root` makes it take the session's folder and refuse one that isn't absolute, as cull's does; without it a body naming root is refused, as sift's is), `Report` (held and landed need the Send's token; activity and unknown events are 204 and ignored; held, landed and turn_ended go to the tool's `ReportTx`) and `Reply` (the tool's `ReplyTx`; 204, a `threadstore.Refused` is 409 with its reason, any other error 500). Each hook is the tool's whole transaction, so cull's per-project events and sift's revision bump stay as they are. `BodyLimit` caps a body (1 MB unless set; sift's is 4 MB).

### Changed
- Comments say "the user" instead of a personal name (from tools-common 0.60.0, unreleased in threadstore until now). No code changed.

## 0.173.0

### Added
- `gitenv.Run(ctx, dir, opts, args...)`: git in dir with `Options.Env` as given (nil is `os.Environ()`) and `Options.Stdin`, returning stdout with only the trailing newlines trimmed, or an `*Error{Args, Stderr, Code, Err}` (`git <args>: exit <code>: <stderr>`, unwrapping to the command's error). On Unix git runs in a process group of its own, killed (SIGKILL) when the context ends, with a 2-second `WaitDelay`, so a hung ssh under it never outlives its context; elsewhere the context kills git alone.
- `gitenv.CleanAll(env)`: every `GIT_*` variable but the `GIT_CONFIG*` ones dropped, then `GIT_TERMINAL_PROMPT=0` (diazo winddown's rule).
- `gitenv.Pathspecs`: `GIT_LITERAL_PATHSPECS`, `GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`, `GIT_ICASE_PATHSPECS`.
- The remote helpers from diazo, over `Run` and each taking the caller's `Options`: `OwnerRepo(url)` (owner/name of github.com's own URL forms, else ""), `PushURL` (origin's push URL with pushurl and pushInsteadOf applied; a `*NoOrigin` for a clone with none, a `*Rewritten` when an insteadOf rule would rewrite it again), `RemoteHead`, `DefaultBranch` (`ls-remote --symref` on the push URL), `PushBranch` (`--no-verify`, no tags, never forced) and `WorktreeOf` (the worktree with a branch checked out).

### Changed
- `gitenv.Clean(env)` also drops the `Pathspecs` and any `GIT_TERMINAL_PROMPT`, then sets `GIT_TERMINAL_PROMPT=0`. `testenv.Env`, `Main` and `GitRepo` keep dropping the `Selectors` alone, as before.

## 0.172.0

### Added
- `tmuxenv`: the family's tmux runner, from muster's `internal/tmuxenv` and cast's `Run`. `Run(ctx, socket, args...)` names the socket with `-S` when it holds a `/` and `-L` otherwise (nothing for ""), trims one trailing newline, and fails with an `*Error{Args, Stderr, Err}` reading `tmux <args>: <stderr>` that unwraps to the exec error; every call goes through `var Exec` (`exec.CommandContext`), which tests replace. With it: `Query`, `SocketFromEnv`, `SocketFrom` and `CanonicalSocketPath` (symlinks resolved, an unresolvable path kept), `SocketDir(uid)` honouring `TMUX_TMPDIR`, `LabelOption`, `SessionLabel`, `CurrentSessionName`, `CurrentSessionOption`, `SessionOption`, `SetSessionOption`, `UnsetSessionOption`, `SetSessionOptionOn`, `IsSessionAlive` (created 0 never alive), `SessionAttached`, and hail's `PaneAlive` with `IsNoServer`. muster's capture, ancestry and workspace code stay in muster.

## 0.171.0

### Removed
- Page kit, `bar`: Light / dark. `BarHandle.themeControl`, the bar's `theme` option and `initTheme`'s second argument go; take out what you pass. The page still follows the setting in Kempt.
- The Go `record` package: no tool imports it.

## 0.170.0

### Added
- `localweb/page/assets/frontpage.js`: `sortedList`'s `pick.actionsMenu` puts the picked actions in one band control instead of a button each, for rare actions: a filled `<n> picked ▾` (n the ticked rows showing) at the end of the band's title line, whose menu lists each action as `<label> (count)` with its detail line, disabled at 0, a danger one in red, with no `…`; on a phone each action is its own item in the band's ⋯. A `SortedPickAction` gains `detail`, the muted line under its item in a menu (the band's ⋯ too, without `actionsMenu`). Without `actionsMenu` the buttons are as before. `kit.d.ts` documents both; `PAGE-STANDARD.md` names the exception.

### Changed
- `localweb/page/assets/kit.css`: with `pick.onDemand`, the rows, a columns header and each group head keep a 22px left gutter at all times (the 14px box and 8px before the text), and the boxes are drawn in it while picking, instead of in the card's 16px padding hard by the text. Picking on or off still moves nothing, and a row's box still takes the click over a full-row link.

## 0.169.1

### Fixed
- `localweb/page/assets/kit.css`: a `sortedList` row's tick box sits over its row (`z-index`), so it takes the click when the row's content is a link stretched over the whole row (diazo's front page, whose `a.dz-home-link::after` covered the box, so a click opened the plan); the click still stops at the box.
- `localweb/page/assets/kit.css`: with `pick.onDemand`, turning picking on or off moves nothing. Each row's box, a columns header's and each group head's now hang in the card's 16px left padding (a group's left of its grip, out of the flex line) instead of pushing the row 14px and the heading 26px right; a ticked row's tint runs across the padding to the card's edges. The kit's index row, with its 3px left border, places its box to match. A list with no groups no longer gains a fold mark (▾) on its title while picking: the fold marks are scoped to group heads.

## 0.169.0

### Added
- `localweb/page/assets/dom.js`: `band` takes `keepMenu: true`, which keeps the band's ⋯ for a single menu item at every width (beside fold items too) instead of drawing it as its own button. For an occasional page action that should stay out of sight: diazo's front page puts Pick plans… in the ⋯ beside Search plans. Without it, a lone menu item is still a button. `PAGE-STANDARD.md`'s band row names the exception.
- `localweb/page/assets/frontpage.js`: a `sortedList` pick action takes `asks: true` for one the page asks about before acting (Park…, Move…): its label reads `<label> (n)…`, as a danger one's does, with nothing else changed (no kit sheet, no danger look).

## 0.168.0

### Added
- `localweb/page/assets/frontpage.js`: `sortedList`'s `pick` takes `onDemand: true`, tick boxes only while picking. The list (`div.kit-sorted.kit-pick-ondemand`) then draws as a list with no pick (no `span.kit-box` on a row or group head, no picked actions in the band) until the page calls the returned list's new `picking(true)`; it then draws exactly as a pick list does (`kit-picking` on the list). `picking(false)` takes the boxes and the band's actions away and clears the selection. While picking, each row (and a columns header) hangs its box 12px into the card's padding, so its content moves right by the box's width (14px) alone, and goes back where it was when the boxes go. `picking` does nothing to a list whose pick is not on demand, and a `pick` without `onDemand` draws exactly as before. For diazo's front page, whose Pick plans… turns the boxes on and Done turns them off.

## 0.167.0

### Added
- `localweb/page/assets/tree.js`: `tree(o)`, an outline whose branches open in place (`ul.kit-tree`, role `tree`; each node `li.kit-tree-item`, role `treeitem`, with `aria-selected` and, on a branch, `aria-expanded`). A node's line holds its ▸ or ▾, its `kind`, its label, its `badges` (a string is a `kit-pill`, `{ label, mark: 'pinned' | 'rolling' }` a version badge) and a muted `meta` cut with an ellipsis; connector lines join each child to its parent, and a `changed` node carries the drafts' wait edge. A press on ▸ opens or closes the branch (`onToggle`), a press on the line picks the node (`onPick`, one at a time). While a node has the focus, ↑ ↓ move, → opens or steps in, ← closes or steps out, ↵ picks, handled on the tree itself so they never reach the page's `createKeys` (a page with a list keeps its ↑ ↓ ↵) or a control beside the tree. A branch with `load` calls it once, the first time it is drawn open (at once for one that starts open), showing Loading… until it answers. `set(nodes)` keeps what is open and picked. On a phone the indent narrows and the kind hides. First used by kempt's Layers.
- `localweb/page/assets/version.js`: `versionField(o)`, one entry's version (`div.kit-ver-field`): Pinned or Rolling as a two-way switch; while pinned, the `releases` newest first, each with its date, a `major` mark, newest and installed, in a listbox that is one Tab stop (↑ ↓ Home End move, Enter and Space pick), and beside it Type a version… (Enter takes it, Esc puts the button back); then installed and newest, the newest in the signal colour when the installed one is behind it, compared by number. `onChange({ pinned, version })` hears each press (`version` null when rolling; Pinned goes back to the version it had, else installed, else newest); `set(state)` redraws it. First used by kempt's right column.
- `localweb/page/assets/frontpage.js`: `sortedList`'s `columns` (`[{ key, label, width?, sort? }]`) lays every row's cells (row(item)'s children, one per column) on shared columns: the whole list is one grid (`div.kit-sorted.kit-cols-list`) that every group, header (`li.kit-cols-head`) and row takes as a subgrid, so the cells line up across groups whatever their widths. Each group's rows are a table to a screen reader (`role` table, row, columnheader, cell; a pick box in a cell of its own). A column whose `sort` names an order heads with a button that makes the same choice as the band's sort. On a phone (640px or less) the header hides and each row folds to one line per cell, labelled from its column (`data-label`) but the first. The tick boxes and the band's picked actions are sortedList's own. A sortedList without `columns` draws exactly as before. First used by kempt's Versions.
- `PAGE-STANDARD.md` gains a row for each, and the mockup starter (`/_kit/layout/`) an example of each: a tree in the item page's middle column with a version field in its right column, and a column list on the front page.

## 0.166.0

### Added
- `localweb/page/assets/frontpage.js`: a grouping's `menu(key, rows)` (`SortedGroups.menu`) gives each group of a `sortedList` the page's own items. Each group's heading then ends, after the fold, with a ⋯ (`button.kit-row-more.kit-group-more`, `More for <label>`) holding Move up, Move down, Move to top and Reset order, a line, then the page's items in order, and the ⠿ becomes a drag-only `span.kit-group-grip`, as `boxGrid` draws it. A grouping without `menu` draws exactly as before. First used by billet's Settings, where each AWS portal's ⋯ holds Add a profile, Edit and Delete.

## 0.165.1

### Fixed
- `localweb/page/assets/kit.css`: a mockup walkthrough's bar (`.kit-walk`) sits above every layer the kit draws, at `z-index: 1000`. A step that showed the kit's confirm sheet drew its backdrop (`z-index: 99`) over the bar (`50`), so Back, the picker and Next took no click and the walkthrough couldn't leave that step (on 2026-12-05, step 3 of billet's Settings look).

## store 0.14.0

### Added
- `store/billet`: `(*Auth).SignIns() ([]SignIn, error)` lists every sign-in in session.json, by address, each with its email, when it ends and whether it is the default, as stored: nothing is refreshed and nothing is called. A sign-in that has ended is still listed.
- `store/billet`: `(*Auth).SetDefault(address)` makes address the one used when given none; an address with no sign-in is refused with `not signed in to <address>` and session.json is left as it is.

### Changed
- `store/billet`: every write of session.json (a finished sign-in, a sign-out, a refresh's new tokens, a default set) now reads and writes it under a lock (`session.json.lock`, as join.json has), so none loses another's change. A refresh stores its new tokens over the sign-in as it is then, and not at all once that sign-in was signed out or signed in again while Cognito answered.

## store 0.13.0

### Added
- `store/billet`: `(*Store).FeedHeard() (connected, lastFrame, lastPush time.Time)` says when a feed of the store last connected or reconnected, last read a frame of any type (a pong among them) and last got a push of changes; the zero time for never.
- `store/localcopy`: with `Options.Logf` set, the watcher also names a copy behind billet: a change billet answered more than `Options.StepLimit` ago at a sequence the copy's cursor hasn't reached, whatever the workers are doing (a catch-up still moving but past the limit names it too, as a true line). It writes `copy behind billet: billet answered change <id> at <seq> <age> ago, copy at cursor <n>; feed connected <t>, last frame <t>, last push <t>`, then the goroutine dump, once per stall: again only after the cursor has reached that sequence and the copy falls behind once more, and with no second dump while a stuck step already reported is still on (or the other way round). nil Logf records nothing (on 2026-12-05 a copy stopped at cursor 82411 for 20 minutes with billet's answer to its own write at 82413 in hand, its feed connected and answering pings, and 0.12.0 logged nothing, as every worker was idle).

## 0.165.0

### Added
- `pageserve`: `Terminal.Agent` (`agent` in cast's JSON, left out when false) is true when the session's main pane is alive and runs its agent (pi or Claude Code), as `cast terminal --json` reports it from cast's next release. `TerminalOf` and `TerminalGo` carry it; with an older cast it stays false.

## 0.164.0

### Changed
- `bar()` inside a frame (cast's split page, whose own bar is the only one) hides its whole header (`hidden` on `header.kit-bar`), where it used to leave only the workspace's tools out of its ▾. In a `.kit-app` the hidden bar keeps its grid cell at no height (kit.css), so the kit's rows and a tool's own rows after the bar (diazo's band, its strip, the columns) start at the top of the frame with no empty row. A page outside a frame is unchanged.
- `splitpage`: the bar is the kit's quieter bar. `a.kit-brand` names the tool whose page is in front on the right (with none, the page's host: the place's tool on the page's own origin, else cast), and its ▾ (`span.kit-bar-brand-menu`, the markup the kit's `bar()` draws) opens a menu of the workspace, ⌂ Workspace tools (when the place names a launcher) and the place's tools, the brand's marked here; Terminal stays at the right. The workspace link, the ⌂ and the diazo | cast | galley switch (`#bar-ws`, `#bar-home`, `#bar-switch`) are gone. A plain click on the brand or a tool in the ▾ leaves the split page for that tool's front page, as the terminal's × leaves it; a tool that is down is started first through `POST /api/split/tool`, with "Starting ‹tool›…" showing, and the page leaves once it answers, or says why it couldn't. A middle or modified click opens the tool in a browser tab of its own. The dot for a tool's tab opened behind is on its row in the ▾ and on the ▾. The note now lies along the top under the bar, over whichever side shows, and a click puts it away. A press no longer changes the layout (`afterTool` is gone).
- `splitpage`: when the first list of tabs the page hears is empty, the terminal fills the window (the `tabs-closed` layout), whatever layout the browser tab kept; with tabs the kept layout stands. The first tab to arrive later opens the split again, as before.
- `splitpage`: a press on the brand or a tool reads the place again (`GET /api/split/place`), so a tool that stopped after the page loaded is started first, with "Starting ‹tool›…", instead of the page leaving for a dead address. `POST /api/split/tool` starts a tool that is down before it moves the tool's open tab to its front page (it used to move the tab without starting it). Once a start answers and the page is asked to leave, or when the page comes back from the back/forward cache, the note goes and presses are heard again.
- The getting-started walk: cast's step 2 is Press OK on the right-hand side (`press: ok`), where cast now opens its page in front, since the split page's bar has no switch link to press. Its hook is still `cast-tab`; tackle's cast puts it on the right-hand side.

## 0.163.0

### Added
- `pageserve`: `SharedChannel.HoldFor` and `pageserve.Hold(ctx)`, so a session's work outlives a new binary. Once `Exe` is replaced, a connection whose session took a hold (`release, ok := pageserve.Hold(ctx)` on the ctx its `SessionRunner` got) keeps its input, both ways, until each of its holds is released or `HoldFor` has passed since the drain began; the shared channel still stops accepting at once, and exits once every session has returned. After the drain began `Hold` returns `ok` false: start no such work. With `HoldFor` 0 (every tool until it sets one), or outside a shared channel, `Hold` holds nothing and the drain is as before: each connection's input ends at once. imprint holds its session for each running job, so an `npm publish` waiting on the browser or a 60-minute registry watch keeps reporting to its session through an install.
- `channelmcp`: `(*Server).Flush(ctx)` waits until every notification queued before it has been written, or ctx ends, or the Server is closed (`ErrClosed`). `Notify` only queues, and `Close` drops what isn't written yet, so a session whose last report must go out (imprint's job before it releases its hold) flushes first. `Close` is unchanged for a session that has gone away.

## 0.162.1

### Changed
- `guide/walks/diazo.md`: the spec step's agent line adds a Summary first and a Screens section (`None: this work changes no screens`, with its Rests on line) before Left out, and the plan step's adds a Summary before Spec, so a fresh walk's prints pass diazo's shape check the first time.

## store 0.12.0

### Added
- `store/billet`: `StoreOptions.Logf` and `(*Store).SetLogf`. A feed writes one line when it connects, drops (with the error, the cursor and the wait before it reconnects), fails a reconnect (with the next wait), reconnects, catches up (from and to), reads a snapshot, or ends (billet's reload answer named). A batch on the happy path writes nothing. nil writes nothing, as before. `(*Store).SetStep` reports the step a feed is in and its cursor (connecting, each catch-up or snapshot page, each get of a key-only change, each hand-off of a batch; none while it waits for pushes or to reconnect); nil reports nothing.
- `store/localcopy`: `Options.Logf`, handed on to the billet Store the copy follows. The follower writes a line when its feed ends and it reopens it after a wait, a refill starts, a fresh copy is swapped in, or an apply fails; a printed file's bytes not read and a change not sent to billet each write the error and the next wait. With Logf set, a watcher (`Options.StepLimit`, default 2 minutes; `Options.StepCheck`, default 30 seconds) names a step of the follower's, billet's feed's or the sender's that has run past the limit (connecting, catching up page by page, applying batch N, a snapshot per chunk of 500, fetching file F, refilling, swapping, sending a change and waiting on billet's answer) with its start and the cursor, then writes the process's goroutine dump (`runtime/pprof`, debug 2), once per stall: again only after the step has moved and stuck once more, and not again for a worker stuck behind a stall already reported. It cancels nothing. nil writes nothing and runs no watcher.
- `store/join`: `Options.Logf`, passed to the join's copy (on 2026-12-04 diazo serve's copy stopped at seq 53080 and nothing said why).

## 0.162.0

### Added
- `stagePill` (and so `stageTrack`) takes `needs`: a stage, other than the one you are at, that waits on you. It draws with class `needs` (`.kit-stage.needs`): border and text in the signal colour (`--kit-signal`, blue), no fill, an inset 1px shadow so it reads as a 2px border without adding width, over its neighbours' hairlines like `now`. It is ignored on a `now` stage, so the fill stays where you are and the outline marks what else needs you; it is apart from `now` with `other`, the tinted outline for someone else's move. PAGE-STANDARD.md's stage-track line names the two signals.

## 0.161.0

### Added
- `pageserve`: `Process.Ensure` (and so `StartTool`) leaves a serve another user runs alone. When the tool's state folder belongs to another user, such as the muster a billet machine runs for everyone, Ensure returns `ErrOtherUsersServe` naming that user, before it creates the folder or takes `start.lock`; it used to fail with `open …/state/start.lock: permission denied`. A missing folder, or one the caller owns, works as before.

## store 0.11.0

### Added
- `store.LateEcho`: the copy's (`store/localcopy`) "billet wrote it at N, but it hasn't reached this machine's copy yet" error from `Write` and `PutFile`, when ctx ends or the store closes before the echo lands, is now a `*store.LateEcho` whose `Billet` is billet's sequence N. `errors.As(err, &late)` tells a write billet took from one that never reached it; `errors.Is(err, store.ErrUnavailable)` and `errors.As` to a `*wire.Error` match as before, the message is unchanged and the returned sequence is still 0.

## store 0.10.0

### Added
- `store.Store` gains `SendFile(ctx, path, data) (Pending, error)`: a file's bytes and pointer made this store's change at once. On `store/localcopy` the copy keeps both on disk as a waiting change, every read of the copy (`GetFile`, `Get`, `Changes`) shows them at once, and the sender forwards them to billet with `PutFile` in order with every other waiting change; a file sent with its answer lost is found by its pointer's hash. On `store/local` and `store/billet` it is `PutFile`. A tool that implements `store.Store` itself adds the method.
- `store/billet`: `(*Store).ChangesAfter(ctx, after)` reads one page of billet's changes after a cursor past 0, which the copy uses to find a delete-only change's tombstones.

### Changed
- `store/localcopy`: `Send` takes a change of deletes alone. Each key reads as absent in the copy at once, billet's version kept beside it until billet answers; it is forwarded, refused (the keys go back to billet's version and the change reaches `OnRefused`) and carried through a refill like any waiting change. A delete-only change sent with its answer lost is found applied when every key it deletes is a tombstone, all at one sequence, in billet's changes after the newest sequence it was conditioned on; one conditioned on no sequence is sent again, which deletes nothing more.

## 0.160.0

### Added
- `msgstate`'s `State.Holds()`: true for `sent`, `with_agent` and `working`, the states in which a note of the user's holds its thing with the agent (it leaves Needs you and its approve greys out); `answered`, `declined`, `failed` and `no_reply` give it back. The generated `msgstate.js` adds `HOLDING_STATES` and `holds(s)`, pinned to Go by the same drift test.
- `NeedsItem.withAgent`: `needsPill` leaves such items out of its count and menu (hiding when none are left, and redrawing an open menu when an item's flag changes), and `nextLine` takes `items` to count what is left itself, leaving them out too; a `next` with the agent gives way to the first item left. `left` still works as before.
- `approveButton({ label, run, held })`, returning `{ el, set(held) }`: one approve control (`div.kit-approve` holding `button.kit-btn.fill`). Held (`{ line }`), the button is disabled and `aria-disabled`, and `p.kit-msg-line` under it reads "<label> waits while the agent works on your note: <line>. You can still add a note."; `set(null)` makes it live and removes the line.
- PAGE-STANDARD.md: the row for all three.

## 0.158.0

### Added
- `pageserve`: `<tool> channel --shared`, the shared channel: one process per tool per person, listening on `<tools.StateDir(State)>/channel.sock (`State` defaulting to the tool)` (mode 0600), that runs one session per connection instead of one `<tool> channel` process per session. `--shared` prints the socket's path when a shared channel answers there; otherwise, under `channel.lock` beside the socket (so two sessions starting at once start one), it starts one detached (its own session, in the state dir, stdio to `channel.log`, without `AGENT_SESSION_ID`, `AGENT_SESSION_CHILD`, `CLAUDE_CODE_SESSION_ID`, `TMUX` or `TMUX_PANE`), waits up to 10 s until it answers, and prints the path. A connection's first line is the session's hello, `{"session", "cwd", "harness", "pid", "tmux", "tmux_pane"}`; one without `session` or an absolute `cwd` is closed. The rest of the connection is the MCP a stdio channel speaks, run by a `Channel` built for the hello's `Identity` (never serve-only), inside `Commands.Around` when set; closing the connection ends that session's loop, presence and reports. Once an install replaces the binary (serve's stale check), it stops accepting, lets each session finish its call in flight, and exits; clients run `--shared` again, which starts the new binary. `--scope` is ignored with `--shared`: each session's folder comes from its hello.
- `pageserve.SharedChannel`, the listener under `--shared`, for a channel that is not a `pageserve.Spec` (imprint, muster): `Ensure(exe)`, `Listen`, `Serve`, `Foreground`, `Socket`, with `State` naming the state dir that holds the socket, lock and log (default: the tool's) and `Run`, a `SessionRunner` `func(ctx, Identity, r, w) error` run per connection. `Hello` and its `Identity()`, and `SharedSocket(tool)`.
- `channelmcp`'s `(*Server).Close()`: stops the notification emitter goroutine `New` starts, so a process serving many connections (the shared channel calls it as each session ends) doesn't keep every ended session's Server and Channel alive. `Notify` after `Close` returns `channelmcp.ErrClosed` at once, never blocking or panicking; `Close` is safe to call more than once.

## 0.157.0

### Added
- `share.js`: `canSendFile(file)` says whether the system's share sheet would take a file (false with no `navigator.share` or `navigator.canShare`, else `navigator.canShare({ files: [file] })`, false if that throws), and `sendFile(file)` hands it over with `navigator.share({ files: [file] })`, resolving true when it went, false when the user closed the sheet (`AbortError`), and throwing any other refusal. Their words are `SHARE_SEND` ("Send…") and `SHARE_DOWNLOAD` ("Download"). Typed in `kit.d.ts`.

## 0.156.0

### Added
- `gitenv`: the environment variables that point git at a repository other than the one `-C` names (`Selectors`, `Clean`), moved from tackle's `internal/sift/gitenv` so sift's code and `testenv` read one list.
- `testenv`: the one list of live addresses a test must not inherit. `Main(m)` is what each test package's `TestMain` calls: it clears the git variables, points `HOME`, the `XDG_*` folders, `BILLET_HOME`, `SUBAUD_HOME`, `MUSTER_HOME` and `TMUX_TMPDIR` into one temp folder (with `MUSTER_NO_AUTOSPAWN=1`), blanks `TMUX`, `TMUX_PANE`, `SUBAUD_TOKEN`, `PAGE_PUBLIC_DOMAIN` and every other `*_HOME` except `CARGO_HOME`, `RUSTUP_HOME`, `JAVA_HOME` and `PNPM_HOME`, keeps the Go caches, and after the tests stops the tmux servers under its own socket folder. `Env` applies the same list for a child process; `GitRepo` and `AssertGitDirIn` fail a test whose git dir is outside its temp repo; `CheckEveryPackage` fails naming each test package whose `TestMain` doesn't call `Main`.

### Changed
- `pageserve/conformance`: the serve's environment is built with `testenv.Env`, so `XDG_*`, `BILLET_HOME`, `SUBAUD_TOKEN`, `SUBAUD_HOME`, `PAGE_PUBLIC_DOMAIN` and `TMUX` no longer pass through (on 2026-12-04 a run on a Mac joined to billet found the real join through `XDG_CONFIG_HOME` and wrote temp paths into the shared store). A tool whose conformance test relies on one of them passing through, such as `PAGE_PUBLIC_DOMAIN`, now sets it in `Server.Env`.
- Every test package in the root module runs through `testenv.Main`, and `TestEveryPackageUsesTestenv` checks it.

## 0.155.1

### Changed
- `guide/`: the cast walk, the sessions lesson, cast's and muster's tool pages, the intro, fit and the getting-started and laying-out-a-page skill templates say workspace where they meant cast's folder (`‹workspace›/‹work›`, cast's list of workspaces), matching cast 0.74. The cast walk's folders step and end card now say a workspace is one folder that can hold several repos.

## 0.155.0

### Changed
- `CastSocketProject` is renamed `CastSocketWorkspace` (same behaviour: the workspace named after a `cast-` or `proj-` socket's prefix). The old name is removed; callers rename it when they move to this version.

## store 0.9.0

### Changed
- `store/castroots`: `ErrNoRoots` reads "no workspace roots configured", and the docs say workspace. `project:<path>` lines are still read as workspace lines, only so cast can find them and rewrite them as `workspace:<path>`.

## 0.154.0

### Added
- `pageserve`'s `(*Client).DoLimit(ctx, method, path, body, out, limit)`: `Do` reading at most `limit` bytes of serve's answer. A 2xx answer longer than `limit` is never decoded and returns an error naming the limit (`diazo serve: answer over 256 MB`); a non-2xx answer's message is read up to `limit` and returns its `StatusError` as before. diazo publish reads a plan's files with it, whose answers can pass 8 MB.

### Changed
- `pageserve`'s `Client.Do` is `DoLimit` at 8 MB. An answer over 8 MB used to be cut off silently and fail to decode ("unexpected end of JSON input"); it now fails with `<tool> serve: answer over 8 MB`. A body cut off by a read error is no longer decoded either. Answers within 8 MB are read as before.

## 0.153.0

### Added
- `bar()` takes `lists`, `[{ label, href, detail? }]`: the tool's own lists (diazo: Plans, the front page, and Later). The brand becomes a split button: the name still links to `brand.href` in one click, and a `▾` joined to it (`span.kit-bar-brand-menu` right after the brand, its button `button.kit-ctl.kit-bar-brand-more`) opens the kit's row menu holding the lists first, each a link with its `detail` as the muted line, then, on a hosted machine, a heading naming the workspace (`tools workspace`), ⌂ Workspace tools (the place's launcher) and the place's tools in order, each opening in the top window, the page's own (and the launcher on its own page) marked `aria-current="page"` with a "here" chip (`span.kit-bar-here`). Inside a frame the place is left out, as before. With no lists and no place there is no `▾` and the brand is as it was.
- `rowMenu` link items take `target` and `current` (`aria-current="page"`).

### Changed
- The bar no longer draws the workspace link (`a.kit-bar-ws`), the ⌂ (`a.kit-bar-home`) or the tool switch (`span.kit-bar-switch`): their content is in the brand's `▾`. The brand always shows; a tool in the place's list no longer hides it. `kit.css` keeps those classes for cast's split page, whose own bar draws them.
- The bar's ⋯ shows at every width, just before the primary. Its tray holds the live pill, a line, Guide and the theme control, which reads "Light / dark" (a plain button's label is set by the bar); they are no longer on the bar's line. The ⋯ carries a dot (`i.kit-bar-more-dot`, `data-state`) in the live state's tone: green live, amber polling, red down or signed out, muted for the newer-build notice; hidden until `setLive`. Signed out, the pill reads "Signed out:" with Sign in again, first in the tray.
- The bar folds (`data-fold`) only to put the status into the ⋯, first, when its parts don't fit its line, at any width, a phone's included, measured as before. The also-open button stays on the bar at every width; on a phone it shows its dot and number alone (its `data-n`, drawn by `kit.css`). The ⋯'s tray stays open on an unfolded bar as the window changes, and closes to put the status back when a folded bar unfolds.
- The also-open count says what it counts: "2 plans need you" ("1 plan needs you"), counting items with tone `you`, else "3 open". Its button is 22ch wide.
- `sortedList()`'s groups: the ⠿ grip is the group's menu button (`button.kit-group-grip` in `div.kit-row-menu.kit-group-grip-menu`, aria-label `Move <label>`): dragged it moves the group as before, pressed it opens Move up, Move down, Move to top and Reset order. The group's own ⋯ (`kit-group-more`) is gone.
- The mockup starter's bars show the brand's `▾` and no Guide button on the line.
- PAGE-STANDARD.md: the bar's rows say the brand is a split button holding the lists and the workspace's tools, the ⋯ is on the bar at every width with Live, Guide and Light / dark and a dot in the live state's tone, only the status folds, the also-open count reads "N plans need you", and a group moves by its ⠿.

## 0.152.0

### Added
- `copyButton({ text, label })` in `dom.js`: an icon-only copy button (`button.kit-copy-btn`, 24px square), an inline SVG of two overlapping squares and no words, named by `label` (default Copy) as its `aria-label` and `title`. A press writes `text` to the clipboard and, once written, shows a check with the button marked `done` for 1.5 seconds while one polite live region in the body (`kit-copy-live`) says Copied. Muted at rest, darker with a border on hover and keyboard focus. Where the clipboard is refused or missing, nothing changes. The demo and the mockup starter's wizard page show it; PAGE-STANDARD.md gains its row.

## 0.151.0

### Added
- `sortedList()`'s `pick` takes `actions`, `[{ label, action, run(ids), danger?, fill?, confirm?(ids), applies?(item) }]`, and `noun`. With a band, each action is a fold entry at the end of the band's title line (`at: 'end'`, a `kit-btn` with `data-action`; its item in the band's ⋯ on a phone), reading `<label> (n)` over the ticked rows showing (after the page's filters, and not in a folded group), with `…` after a danger one, and disabled at 0. The labels follow every tick, `set` and group fold. A press runs `run(ids)` with those ids; a danger one asks first in the kit's `confirm` sheet, titled `<label> <n> <noun>?` with a trailing " picked" dropped (`Remove 3 sessions?`), its button reading the label without " picked" (`Remove`), its body `confirm(ids)` when given, and runs on the ids it named that are still ticked and showing. An action with `applies` counts, enables and runs on only the ticked rows showing whose item it is true for (cast's Restore picked: the stopped or closed ones); without it, every ticked row showing. A page with no actions draws as before. The band keeps them apart from the page's own fold: `band`'s handle gains `setPicked`, which `sortedList` calls.
- `rowSlots(slots, widths)`: a row's actions in fixed columns, `div.kit-row-slots` with one `span.kit-slot` per slot, each `widths[i]` wide (px, or any CSS width; 96px by default). An empty slot (null) keeps its width; on a phone the first slot takes its own line and the rest share the next, and an empty first slot takes none.
- `comboButton({ label, fill, danger, run, more })`: one action done in several ways, `div.kit-combo` holding the main `kit-btn` and a `▾` that opens the kit's row menu listing `more` (placed by `placePop`). With `more` empty it is the main button alone.
- The demo and the mockup starter (`/_kit/layout/`) show the picked actions, the row slots and the combo button.

### Changed
- `band` draws its ⋯ only when it would hold two or more entries. A single entry, one menu item or (on a phone, or while the band is folded) one fold item, is drawn as its own `kit-btn` at the end of the title line, with its label, `danger` and `disabled`. One menu item beside fold items is a button on a wide page and joins them in the ⋯ on a phone. A lone fold item is its button on a phone only while it fits: once the band folds for room (`kit-band-folded`) it goes into a ⋯, so the title stays whole. A lone menu item with no fold items stays a button at every width.
- `rowMenu` with one item (headings and lines aside) draws that item's button (`kit-btn`, in the same `div.kit-row-menu`) instead of a ⋯ holding it, keeping its `action`, `walk`, `danger` and `disabled`, with its `detail` as the button's `title` and accessible description. `keepMenu` draws the ⋯ even for one item. Two or more items draw the ⋯ as before.
- PAGE-STANDARD.md: the picked actions are fold entries at the end of the title line set by `sortedList`'s pick actions, and the band's ⋯ holds the page's other actions; the band shows a ⋯ only for two or more entries; a new row says a list row's actions sit in fixed slots (`rowSlots`), the main one first and filled, the danger one last, a combo button (`comboButton`) for one action done several ways, and a menu only for two or more entries. The `laying-out-a-page` skill says the same.
- cast's getting-started walk is five clicks: its `saved-tab` step goes, its sessions step says the list holds stopped sessions and Restore brings one back, and its `open-ghostty` note points at the Open in Ghostty entry of Open's ▾ menu. PAGE-STANDARD.md's cast hook list drops `saved-tab`.

## 0.150.0

### Added
- `copyBox({ text, label })` in `dom.js`: a command to run (`kit-copy`), whole in the mono face and wrapping rather than hidden, with a Copy button (its words its name, described by the command, or by `label` when given) that writes it to the clipboard and reads ✓ Copied, the box marked `done` and a polite live region saying Copied, for two seconds. Where the clipboard is refused or missing, the press selects the command instead.
- `choiceTiles({ label, tiles, multi, chosen, onPick })` in the new `tiles.js`: a pick among a few options as a grid of tiles (`kit-choices`, `kit-choice`), each `{ value, title, line, tag }`, as many to a row as fit at 220px and one column on a phone. One pick is a radiogroup of radio buttons, `multi` a group of checkboxes; `aria-checked` and `on` (the signal's border and a ✓) follow the picks. One tile takes the Tab stop, the arrow keys (and Home and End) move between tiles, and Enter or Space picks. `onPick(value, chosen)` hears every press, with one pick the tile already on included, so a wizard step can move on; `chosen()` reads the picks.
- `wizard({ title, steps, at, question, why, body, tiles, next, back, skip, hint })` in the new `wizard.js`, built on `band`, `stageTrack`, `frame` and `choiceTiles`: the band with the title, "step N of M" and the track (done, now, to come), and one card in the middle (`kit-wiz`) holding the step's label, the question, the why, the tiles or body, and a foot of Next (only when given), Back (Cancel on the first step; none with `back` false or left out), Skip and the hint. It returns `{ el, band, show(step) }`: `show` draws another step in place, the band kept and the focus moved to the new question when it was in the old card.
- The mockup starter's `?page=wizard` (`/_kit/layout/?page=wizard`) draws a three-step wizard as a walkthrough: choice tiles, a copy box, then several picks. PAGE-STANDARD.md gains the rules: a flow that asks several things one after another is the wizard, a pick among a few is choice tiles, a command to run is a copy box, with a column for each page's adoption.

## 0.149.0

### Added
- `frame()` takes `settings`, `{ href }` (a page; the row is a link) or `{ run }` (a view in the page; the row is a button calling it), with `current`: the left column ends with the ⚙ Settings row under a rule (`kit-settings-foot`, an index row with no count), marked `aria-current="page"` with the selected look while current. `leftBody` is then a box (`kit-col-main`) before the row, so what the caller appends or replaces stays above it, and the frame returns `setSettingsCurrent(on)` for a page that switches views without a new frame. With `settings` and no `left`, the frame draws a left column for the row (panel `index`, label `Index`). Without `settings` nothing changes. The mockup starter (`/_kit/layout/`) and the demo show the row; PAGE-STANDARD.md gains its rule.

## store 0.8.0

### Added
- `store/workspace`: `For(folder) (string, error)` names a folder's workspace: the workspace of the billet join whose folder holds it (`Joins.For`), else its name by cast's roots file; a folder in neither is an error matching `ErrNoWorkspace`. cast, muster, diazo and billet call it in their own releases.
- `store/castroots`: cast's roots-file reader, moved from tackle so cast and billet share it: `Path`, `Load` (`Roots{Roots, Workspaces}`, `ErrNoRoots`), `Parse`/`ParseLine` (`Line{Kind, Path}` as written), `Expand`, `Roots.NameFor`, `DirFor`, `Folders`. It reads `workspace:<path>` lines as it reads `project:<path>` lines.

## 0.148.1

### Changed
- `CastSocketProject`'s doc says the name after the socket prefix is the socket's workspace. Nothing else changes.

## store 0.7.1

### Fixed
- `store/billet`: `LoadJoins` refuses a join, in the old single form or the list, with no `address` or no `workspace`, naming `join.json` and saying it names no workspace. `{"address":"","workspace":"","joined":["muster"]}`, what a store 0.6 tool left by rewriting the new form, read as no join before.
- `store/join`: `Open` refuses to open a billet copy (a database with a follow record) at `localPath` that follows no current join as the plain database, naming the workspace it follows; a copy following a current join still moves to that join's path.

## 0.148.0

### Added
- `pickField()`'s choices take `{ heading: '…' }` and `{ separator: true }`, drawn as `rowMenu`'s heading (`kit-row-head`) and line (`hr`): never focused, skipped by the arrow keys, never picked. With no `value`, the first real choice is current. `more.choices` holds choices only.

## store 0.7.0

A machine follows several billet workspaces at once, each in its own folder.

### Changed
- `store/billet`: `join.json` holds a list of joins, `{"joins":[…]}`, each with its `folder` and its own eject state. `JoinSetting` → `Join` (with `Folder`) and `Joins`; `LoadJoin` → `LoadJoins() (Joins, error)` (none joined is an empty list); `SaveJoin`/`SaveJoinAt` → `SaveJoins`/`SaveJoinsAt`; `ChangeJoin` → `ChangeJoins(func(*Joins) error)`, which removes the file when the list is left empty; `DoneEjecting(tool)` → `DoneEjecting(workspace, tool)`. A file in the old single form reads as one join with folder `~/<workspace>`, or `/` when it names billet-agent's socket, and the next change writes the new form. A join with no folder is refused.
- `store/join`: each join's copy lives at `<dir of localPath>/<address>/<workspace>.db` with its own lock, so one process can hold several workspaces and the plain database at once; a copy found at the old path moves there. `Open` with no folder opens the only join and refuses several. Eject brings the join's copy into the plain database, sets the copy aside and leaves every other join alone; `ErrEjected` says an eject merged while the plain database was already open in this process, whose store the caller keeps using.

### Added
- `Joins.For(folder)` (longest prefix, symlinks resolved) and `Joins.Overlaps(folder)`.
- `join.Options.Folder` (open that folder's workspace, or the plain database for a folder in none), `Plain` (the plain database, whatever is joined) and `Belongs(item, folder)`: on a join's first open, or when its folder changes, the plain database is copied aside whole (`<localPath>.joined-<date>`), then the items that belong to the join's folder are copied into billet and removed from it. With no `Belongs`, nothing is brought in.

## 0.147.1

### Changed
- guide: lesson 3's Reverse a call step says the calls now come to you as one check at the end of the decisions (diazo's calls check).

## 0.147.0

### Added
- `splitpage.Place` gains `launcher` (`splitpage.PlaceLauncher`, `{href}`): the split page's bar draws it as the kit bar's ⌂ (`kit-bar-home`) just before its switch, opening in the top window and never filled in (the split page is never the launcher). With none, the bar has no ⌂.
- `pageserve.DefaultSwitch`: diazo, cast, galley, the switch of a hosted page with no list, exported so cast's split page uses the same fallback.

## 0.146.0

### Added
- `localweb.PublicToolsEnv` (`PAGE_PUBLIC_TOOLS`) and `localweb.PublicTools()`: the path of the workspace's list of shown tools, a JSON array of tool names in order, read on each call; a name that is not one DNS label is skipped; nil when the setting is unset or the file is missing, unreadable or not an array.
- A hosted page's place draws its switch from `PublicTools()` when it gives any names, else diazo, cast, galley. When `PAGE_PUBLIC_TOOLS` is set it also carries `launcher`: `{href: "https://<ws>.<domain>/", current}` (`pageserve.Launcher`; `current` is set only by the launcher's own page).
- The bar draws `place.launcher` as a ⌂ (`kit-bar-home`) just before the switch, filled in when current; it stays in the bar on a phone.
- `boxGrid()`: groups of boxes in a grid, as many to a line as fit, each with a ⠿ grip and an optional ⋯ (Move earlier, Move later and the caller's items); a drag within or across groups calls `onMove(key, group, index)`.

### Changed
- On a phone the bar's switch scrolls sideways whenever it overflows, not only beside a brand.

## 0.145.0

### Added
- `tagField()`: the Tags field, tags as chips with ✕, a field with Add and picks that add with one press; typing narrows the picks. Lifted from cast's Models card.
- `tagAdd()`: the adder alone, the field with Add and the picks, for a page whose tags already show as chips (cast's short list). Its `onAdd` may answer `false` (or a promise of it) to keep what was typed; `id` and `inputLabel` name the text input. `tagField()` is a chipPick of the tags with ✕ and a `tagAdd()`.
- `tags()`: a row's tags as small chips, each pressing through to a filter.

## store 0.6.0

### Added
- `store.Store` gains `Send(ctx, w) (Pending, error)`, `Waiting(ctx) (Waiting, error)` and `OnRefused(fn)`, with `store.Pending`, `store.Waiting` and `store.Refusal`. On `store/local` and `store/billet`, `Send` is `Write` (its `Pending.Ref` is ""), `Waiting` says none and `OnRefused` keeps nothing.
- `store/localcopy`: a joined `Send` checks the write's conditions against the copy (waiting changes included), writes it into the copy as a waiting change, kept on disk, and returns at once with no call to billet; every read and feed of the copy shows it at `Pending.Seq`. A change with no put, or a put of a printed file's pointer whose hash isn't the one held, is `ErrBadRequest` (deletes alone and a file's bytes go to billet with `Write` and `PutFile`). One sender forwards waiting changes to billet one at a time, in order, with the follower's backoff, a condition on a waiting change's item sent as one on billet's answer to it; a change sent before with no answer is first looked for in billet. Once billet's answer and its echo are both in, the change is done and its items keep their sequence. A change billet refuses leaves the copy with every later change whose condition named its items, the keys going back at one new sequence; once the copy holds billet's version that refused it, each is handed to `OnRefused`'s function in order, through a restart too. `Waiting` says how many changes billet hasn't answered and when the oldest was made. A refill carries the waiting changes into the fresh copy; eject keeps them as the local database's items.
- `store/local`: the copy's waiting state (a new migration step: `bseq`, `waiting`, `store_follow.cursor`, `store_waiting`, `store_shadow`, `store_refused`) with `Stage`, `Waiting`, `Next`, `Tried`, `Answered`, `Refuse`, `Ready`, `Settle`, `Carry`, `Translate`, `Cursor`, `SetHead`, `Newest` and `Unanswered`.

### Changed
- A copy's item sequences are its own: every batch of billet's it applies takes the copy's next sequence, and billet's is kept beside each item; `local.Store.Apply` returns the copy sequence it landed at, and the follower follows `Cursor` (billet's), not `Head`. An existing copy keeps every number it has. A refilled copy numbers on from the old one's head.
- `localcopy.Store.Write` first waits until billet has answered every change `Send` made before it, then translates its conditions from the copy's sequences to billet's (a condition the copy already fails is `ErrConditionFailed` with no call); `Write` and `PutFile` return the copy sequence their echo landed at.

### Fixed
- `store/local`: `Carry` moves the fresh copy's sequence up to the old copy's head, so a change sent while a refill's snapshot downloads is never numbered again; a refusal on a condition is also ready once the follow cursor reaches billet's sequence of the refused key, which the sender reads from billet with `Get` before recording it (`store_refused.target`; `local.Store.Refuse` takes it), and every refusal a refill carries is ready, so one whose key billet's changes never show no longer holds the refusals after it.

## 0.144.0

### Added
- The page kit's diff box marks changed words, opt in per box. `lineDiff(a, b, {words: true})` pairs, within each run of removed lines followed by added lines, the removed lines with the added ones in order by similarity, as galley does (difflib's ratio over their words, at least 0.35, looking one line ahead on each side), and diffs each pair word by word: three changed pieces or fewer (galley's rule; a removal next to an addition is one piece) make one `edit` op carrying the new line as `text`, the old as `was`, and its `pieces` (runs of same, del and add text); any other pair stays a `del` then an `add` as before. `added` and `removed` count an edit as one of each. `diffBox` draws an edit as one `.kit-dl.edit` row signed `~`, its removed words in `<del>` (red, struck) and added words in `<ins>` (green), and takes `words` to diff `a` and `b` that way; with `numbers` an edit draws as its removed line and its added line, so a numbered diff such as sift's is unchanged.
- `lineDiff` and `diffBox` take `unit`, the noun the folds count in ("1 sentence unchanged", "3 sentences unchanged"); the default stays "line(s) unchanged".
- `sentences(text)` in `diff.js` (and `kit.js`): prose with one sentence per line, a sentence ending at `.`, `?` or `!` followed by spaces and a capital letter or an opening quote or bracket, a paragraph break kept as one empty line, so a tool can diff a paragraph sentence by sentence.
- Types in `kit.d.ts`: `DiffOp` gains `edit`, `DiffLine` its `was` and `pieces` (`DiffWords`), `LineDiffOptions` and `DiffBoxOptions` their `words` and `unit`, and `sentences`.

## 0.143.0

### Added
- A page rule in `PAGE-STANDARD.md`: every box whose text reaches an agent takes any file, pasted or dropped on it, an image as a screenshot and any other file as a document under its own name, each at most 10 MB. The page table gets an Attachments column: diazo adopts it through its PLAN2; galley, casebook, sift, cull and muda need adopting.
- The page kit's `attach.js`, lifted from diazo's screenshots: `attachBox(box, store, key, {zoom})` holds a textarea that takes any file pasted or dropped on it, drawing an image as a thumbnail (through the tool's `zoom` hook) and any other file as a chip with its name, each with a ×, and outlining the box while a file is dragged over it; `drawAttachments` redraws a strip, `attachWhy(key, text)` says under every box of a draft why an upload was refused, and `uploadAttachments(fetch, url, files, asShots)` posts each in order with `?name=` and `?shot=1` for an image, returning the paths or throwing with the server's reason. `createDrafts({files: {store(key), zoom}})` wraps every draft box with it; a `wrap` given as well still wins. Its styles are the `kit-attach*` classes in `kit.css`, its types (`AttachedFile`, `AttachStore`, `AttachZoom`) in `kit.d.ts`.
- pageserve: `ReadUpload(w, r)` reads one upload, at most `MaxUpload` (10 MB; over it a 413 "a file is at most 10 MB"), and `SaveUpload(dir, name, b, shot)` saves it in the folder through an `os.Root`: with `shot` and an image's bytes (PNG, JPEG, GIF or WebP, sniffed) as `screenshots/shot-<12 hex of sha256>.<ext>`, otherwise as `documents/<name>` with its folders taken off, a different file of the same name getting `-2`, `-3` and the same bytes returning the path already there. `StageUpload(dir, name, b, shot)` holds a file for a folder that doesn't exist yet in a flat staging folder (a screenshot by its hash, a document under its own name in a subfolder named by its hash), and `Unstage(dir, path, folder)` saves a staged file into its folder as `SaveUpload` does, refusing a path it didn't stage. Errors that are the upload's fault are an `*UploadError` with the HTTP status to answer.

## store 0.5.0

### Changed
- `store/join`: a joined `join.Open` returns a local copy of the workspace's state (`store/localcopy`) at the tool's own `localPath`, instead of billet's backend, so a joined tool reads as fast as a local one. The first joined open imports and sets aside a local database as before, then fills the copy from billet's snapshot and returns only once it holds it; `Options.Progress` reports the items applied. Later opens answer from the copy with no call to billet while it catches up behind. A copy that follows another address or workspace is set aside as `<localPath>.joined-<date>` and a fresh one filled. Eject keeps the copy as the tool's local database (filling one first when there is none) and clears its follow record, so local writes number on from billet's last sequence; a local database never imported is still refused.

### Removed
- Page kit, `bar`: Light / dark. `BarHandle.themeControl`, the bar's `theme` option and `initTheme`'s second argument go; take out what you pass. The page still follows the setting in Kempt.
- `join.Options.Owns` and eject's copy-out of your items: eject keeps the whole copy, and billet's copy stays for the team.

### Added
- `store/localcopy`: `localcopy.Open(ctx, path, tool, remote, follow, opts)`, a `store.Store` over a local database and a billet backend. `Get`, `Query`, `Each`, `GetFile` and `Changes` read the copy and never call billet; `Write` and `PutFile` go to billet and wait until the copy's cursor reaches the sequence billet answered, returning `ErrUnavailable` when billet can't be reached or the context ends first (the write may have been applied). One follower runs billet's `Changes` from the copy's cursor and applies each batch, fetching a changed printed file's bytes once (retried, the cursor held, until they land), so file reads work offline. On `ErrReload` it fills a fresh copy at `<path>.refill` from cursor 0 and swaps it in; reads answer from the old copy until then, and a tool's feed from before the swap ends with `ErrReload`. `Fill` waits until the copy holds billet's snapshot, reporting items applied, or returns the follower's error when billet can't be reached. `Close` ends the follower and every feed.
- `store/local`: `Store.Apply(ctx, batch, files)` writes billet's changes at billet's sequences, newer-sequence-only so a replay changes nothing, with a printed file's bytes beside its pointer and removed by its tombstone, moving the store's sequence to the batch's in the same transaction and handing what landed to the feeds; `Store.Head`. A follow record (a new migration step, `store_follow`): `Follow`, `SetFollow` and `ClearFollow`, the billet address and workspace a copy follows and whether it holds billet's snapshot.
- `store/storetest`: `NewServer(t, storetest.Delay(d))` holds each state call's answer and each push for `d` (50 ms in the copy's tests, as billet over the internet), `Calls` and `ResetCalls` count state calls by kind as they arrive, `Offline` cuts every call and socket, and `Sockets` counts the open websockets. The conformance suite runs over the copy store on the slow server.

## 0.142.0

### Added
- pageserve: `Commands.MoreSkills`, further skills a tool ships beside its main one, each a `MoreSkill` with its name and its files (read as `SkillFiles` reads them). `<tool> skills install` installs each beside the main skill, for each harness found or named, replacing only a copy whose `name:` is that skill's; the channel's refresh rewrites each installed copy that differs and logs it as it does the main skill. A tool that sets none installs and refreshes exactly what it did. Added for diazo's `writing-a-diazo-kind` skill.

## store 0.4.2

### Added
- `billet.JoinSetting.Joined` (`joined` in `join.json`): each tool that has opened its store in the workspace since the machine joined. `join.Open` adds the tool, under the setting's lock, the first time it opens billet's backend, before importing; a tool already on the list writes nothing. `billet eject` can wait on these tools alone instead of every tool in `wire.Tools`, so an eject never waits on a tool that is not on the store yet.

## 0.141.0

### Fixed
- The kit's spotlight resume no longer redraws a step cleared while it waited. `resumeSpotlight` (run once when a page's event stream first opens) GETs the step the serve holds; a spotlight or clear event handled while that GET was in flight is newer than its answer, which is now dropped instead of drawing a stale ring.

### Changed
- The kit's and splitpage's browser tests run only when `KIT_BROWSER` is set: `just verify-slow` and CI's browser job set `KIT_BROWSER=required` (a missing Chrome still fails there); the gate's `go test` leaves it unset and skips them, so a slow or racing browser never fails the gate.
- splitpage's browser suite drops two checks that raced the page: the second diazo press after showing another page (in "pressing diazo shows its page on the right, once…") and "the reload button reloads a tab whose address has a # part".

## 0.140.0

### Changed
- `PAGE-STANDARD.md` and the laying-out-a-page skill say a note box sends on Enter: Enter presses its send through `submitOnEnter` and Shift-Enter starts a new line, in every box a page draws with a send; Enter never presses a named answer. The kit's `submitOnEnter` was already there, but each box opted in by hand, so some boxes added a line on Enter instead.

## store 0.4.1

### Changed
- `wire.MaxPartitionKeyBytes` is 960 (was 2,000), for the table and both indexes. billet's snapshot index uses the stored partition key, `<scope>#<pk>` with the scope up to 41 bytes, as its sort key, which DynamoDB caps at 1,024 bytes. Found by the conformance suite on real DynamoDB, where `KeysOverLimitRefused`'s write at the old limit was refused.

## store 0.4.0

### Changed
- `wire.Batch`: a pushed batch follows the same rule as a catch-up batch. It holds the write's items not written again since, so it can carry fewer than were written, or none. `wire.Push`: a write whose keys alone overflow one frame isn't pushed; the server closes the scope's sockets, and each client reconnects and catches it up. Documentation only, agreed with billet's state service.

### Added
- `store/billet`: `billet.ViaAgent(socket)`, a workspace machine's client: every call goes over billet-agent's state socket, which signs it with the machine's role and sends it to its deployment (only root can reach the role there); a feed's websocket still opens at its ticket's address directly. `billet.Open(billet.ViaAgent(sock), workspace, tool, opts)` is the billet backend on a workspace machine, unchanged.
- `store/join`: `join.Open(ctx, wire.Diazo, localPath, join.Options{Owns: rule})`, the one way a shared-state tool opens its store: the local database at `localPath` when the machine hasn't joined billet, or the billet backend for the joined workspace, signed as the person signed in to its deployment or, on a workspace machine, through billet-agent's socket. On a tool's first joined open its local database is copied into billet, each item written only if billet has none at its key (so an import cut off is finished by the next open), and renamed aside to `<localPath>.joined-<YYYY-MM-DD>` with its `-wal` and `-shm`; nothing deletes it. While the machine ejects, the tool's next open copies the items `Owns` says are yours into a fresh local database at `localPath` (refused when one is there already), takes the tool off the list and opens it; billet's copy stays. Printed files go both ways too: each with its bytes through `GetFile` and `PutFile` (absent-only on import), its pointer's commit and index keys kept; on eject a file is yours when `Owns` says so of its pointer item. The store `join.Open` returns holds the tool's lock, `<localPath>.lock`, until it is closed: a second open of the tool on the machine is refused with "<tool> is already running on this machine", so no two processes import or eject at once. Eject refuses while a database, `-wal` or `-shm` is at `localPath` (it was never imported into billet), copies into `<localPath>.ejecting` and removes it on failure, keeping the tool on the list; the final move links each file into place and never replaces one. It is its own package because both backends import `store`.
- `store/billet`: the machine's join setting, `join.json` beside `session.json` (mode 0600, written at once): `billet.JoinSetting` (address, workspace, the agent's socket on a workspace machine, and while ejecting the tools still to copy), `LoadJoin`, `SaveJoin`, `SaveJoinAt` (billet-agent writes the service user's), `DoneEjecting`, which takes a tool off the list under a lock and removes the setting with the last, and `ChangeJoin`, which changes the setting under the same lock (`billet join` and `billet eject`). `Store.Each` reads every live item through the changes route.
- `store/local`: `Store.Each`, every live item in write order.

## 0.139.0

### Changed
- page kit: the bar folds whenever its parts don't fit its line, at any width, not only on a phone. `bar` measures the line with every part at its whole width and sets `data-fold` on `header.kit-bar` when they don't fit, clearing it once they do; then the workspace's name, the status, the also-open switcher, the live pill, Guide and theme go together into the bar's ⋯, as on a phone, while the brand (or the switch), the sections and the primary stay. The fit is measured unfolded at every resize and every change in the bar (a tool's width-keyed rules can resize its parts), and put back before anything is drawn, so the bar folds and unfolds at the same width and never flickers. While the ⋯'s tray is open the last measure is kept; once the window grows so the parts fit, or leaves a phone's width, the tray closes, the parts go back on the line and the bar unfolds. On a phone the bar is always folded, with its tighter padding and scrolling sections as before. Before, between 641px and the width where everything fit, those parts squeezed the status onto a second line or ran past the window's right edge (on a two-column page, where they couldn't be reached). A tool's own give-way rules for the bar can go.
- `PAGE-STANDARD.md` and the laying-out-a-page skill's Phone row say the bar folds whenever it doesn't fit, and always on a phone.

## store 0.3.0

### Changed
- `wire.MaxWriteItems` is 98 (was 99): billet writes a change-log item (the write's sequence and the keys it changed) in the same transaction as each write, beside the scope's counter, so its catch-up and pushes read one consistent, ordered log.

- A snapshot (`Changes` from cursor 0) is paged and no longer comes from the change log: billet trims its log after 30 days and builds a snapshot from an index of the workspace's items. `wire.ChangesRequest` and `wire.ChangesResponse` gain `Page` (an opaque token, sent back while `More` is true, meaningful only for a snapshot) and the response `From` (set only on a snapshot's last page: the cursor to follow after it). wire writes down the server's snapshot rules: a request with After 0 is a snapshot; its pages carry items in any order, each live item once, with no tombstones, in batches marked `wire.Batch.Snapshot`; it pages by `Page` while `More` is true; its last page names `From`, 0 only for a scope with no write; every write after `From` is then readable as ordinary changes. `store.Feed` from cursor 0 first hands on the snapshot as one batch marked `Snapshot` (even when empty), its `Seq` the snapshot's `From`, then the changes after `From`, which may hand on again an item the snapshot holds: a tool applies a change only when its item's sequence is newer than the one it holds, which makes applying one twice harmless. Outside the batches after a snapshot no write comes twice. `store/billet` gathers a snapshot's pages and begins it again from the first page when a page fails or its connection drops; `store/local` answers a snapshot in one batch with `From` its head; `storetest.NewServer` pages a snapshot (`SnapshotItems`, 1,000 at first), answers `From` before its head (the sequence after the newest purged tombstone, at least 1) so the changes after it replay what the snapshot holds, as billet's do, and cuts the connection at a snapshot page with `DropAtSnapshotPage`, counting snapshots begun with `Snapshots`. The conformance suite's `ChangesFromZeroAfterPurgeIsSnapshot` now wants the snapshot's live items only.

### Added
- `storetest`: `SnapshotThenReplayMatchesStore` (a tool applying the snapshot and the changes after it by the newer-sequence rule ends with what the store holds), `SnapshotHoldsEachLiveItemOnceNoTombstones` and `WritesDuringSnapshotArriveAfterIt`; the billet backend runs the suite with snapshots of two items a page.
- `storetest`: `ChangesStraightAfterWriteIncludeIt` (a catch-up read straight after a write always includes it) and `WriteAtItemCountAccepted`.
- `store/wire`: the state API's routes, the one source billet's state service and the store follow: every op a POST of its request type to `wire.StatePath(workspace, tool, op)`, `/api/state/{workspace}/{tool}/` then `get`, `query`, `write`, `changes`, `files/put`, `files/get` or `ticket` (`wire.StateOp`), with `X-Billet: 1`; a state refusal is a `wire.Error` body with the status `wire.StatusOf` gives its code (400 bad_request, 403 forbidden, 404 not_found, which is also no grant or an unknown workspace or tool, 409 condition_failed, 410 reload, 413 too_large, 503 busy), and `wire.CodeOf` reads `unavailable` from a bare 503 or 504 (the front's, after which a write may have been applied). New codes `forbidden`, `busy` (from the body only: nothing was written) and `unavailable`, with `store.ErrBusy` and `store.ErrUnavailable`. `wire.Push` writes down the server's push rules as MUSTs: every write committed after a socket connects is pushed on it, in sequence order per workspace and tool, and a batch is never split across frames (a server sends changes key-only to fit). `wire.Batch` says what a catch-up batch holds: only the write's items not written again since.
- `wire.CheckFilePath`, the file path check every backend runs: relative, `/`-separated, valid UTF-8, no empty, `.` or `..` part, no backslash or control character (bad_request), and at most `MaxFilePathBytes` (1,024) bytes with the longest `state/<workspace>/<tool>/` in front, a workspace being at most `MaxWorkspaceChars` (20) characters (too_large).
- `store/billet`: the billet backend, `billet.Open(client, workspace, wire.Diazo, billet.StoreOptions{})`, a `store.Store` whose `Get`, `Query` and `Write` are signed calls through the person's or machine's `Client`. A write over wire's limits is refused before it is sent; a refusal keeps its `wire.Error` code, a bare 503 or 504 is `store.ErrUnavailable`, and billet's guard's own 401 and 403 stay the `Client`'s errors. `billet.ErrSignIn` matches every error that says to sign in again (not signed in, an ended sign-in, a refused refresh, a person's 401), with billet's words unchanged.
- `store/billet`: the billet backend's `Changes`, over the state API's websocket (`github.com/coder/websocket`, in the store module only). Before every connect it asks for a one-use ticket and opens the address the ticket names with it (`wire.TicketParam`); it sends `wire.PingFrame` every 5 minutes, inside billet's 10-minute idle limit; on every connect it reads the changes after its cursor page by page and then hands on pushed batches past the cursor, so a dropped socket misses and repeats nothing; a push past the cursor plus one reads the changes after the cursor first, so a late or lost push is caught up; a key-only change is filled with a get (dropped when the item is gone, the session started over when the get is older than the change), so no tool sees a key-only change; a socket that sends nothing within `StoreOptions.PongTimeout` (30 seconds) of a ping is replaced; a closed socket or a failed connect is retried with a capped backoff (`StoreOptions.Ping`, `MinBackoff`, `MaxBackoff`) on a network error or a 5xx, and any other refusal or `ErrSignIn` ends the feed with it; a reload answer, from the changes route or a push, ends the feed with `store.ErrReload`; `Store.Close` ends its feeds. The conformance suite passes against it.
- `store/wire`: `wire.PushPong`, the server's answer to a ping.
- `store/storetest`: `storetest.NewServer(t)`, an in-process state API over the local backend, one store per workspace and tool, on `storetest.Clock(t)`, with its websocket (each write pushed as it commits, an item over `wire.PushInlineMax` key-only, one-use tickets) and the hooks a feed's tests need: `DropSockets`, `Push`, `PageBatches`, `OnChanges`, `OnTicket`, `OnGet`, `HoldPushes` and `ReleasePushes`, `AnswerPings`, and the counts `Tickets`, `Pings` and `KeyOnlyPushed`.
- `store`: printed files. `Store.PutFile(ctx, path, data)` stores a file's bytes and writes its pointer item at `wire.FileKey(path)` (a `wire.FilePointer`: path, lower-case hex SHA-256 hash, size, and the commit, empty until the tool records it) in one write with one sequence, so the pointer reaches `Changes` like any item, and returns the pointer; `Store.GetFile(ctx, path)` returns the bytes with the pointer, `store.ErrNotFound` when there is none. Both check the path with `wire.CheckFilePath` and the size against `wire.MaxFileBytes` before anything is written. Putting a path again replaces its bytes; the commit is kept while the hash is the same and cleared when it changes. A tool records the commit with an ordinary conditional `Write` of the pointer item. `store/local` keeps the bytes in a new `store_files` table (a new migration step) written in the pointer's transaction; `store/billet` POSTs `files/put` and `files/get`; `storetest.NewServer` serves both routes over the local backend. The conformance suite puts and reads a file back with its hash and size, sees the pointer in `Changes`, refuses a bad path and an oversized file with nothing written, clears the commit when a file is replaced, and sets the commit by a conditional write, on both backends.

## store 0.2.0

### Added
- `store/billet`, billet's sign-in moved out of billet's CLI so the store and billet share it: `session.json` in billet's config folder (one sign-in per deployment address plus a default, the same JSON and mode 0600, so a machine signed in before stays signed in), `Auth.StartSignIn` and `PendingSignIn.Finish` for Cognito's emailed code (Cognito's JSON API over plain HTTP, with no AWS SDK), a refresh when under five minutes are left (`Auth.RefreshBefore`), `Auth.SignOut` with revoke, `Auth.WhoAmI`, and `Client.Call`, the signed call: `Auth.Person` as the signed-in person (the access token as the `billet_at` cookie, `X-Billet: 1`, the body's SHA-256 as `x-amz-content-sha256` on a write; a 401 says to sign in again, a busy refusal is a `*BusyRefusal` with its reasons, any other a `*Refusal` with its status) or `Machine` as a workspace machine through a `Signer`. A `Client` is safe to share between goroutines, refreshing once; an answer over 8 MiB is an error.

## store 0.1.0

### Added
- `store`, a separate module: the store every shared-state tool writes its logic against once, over local SQLite or billet. `store/wire` holds the state API's JSON bodies (get, query, write, changes as whole batches, the websocket ticket and its `Push` frame typed changes, reload or error, and file put and get with their pointer item at `wire.FileKey(path)`), the limits every backend checks the same way (`MaxWriteItems` 99 ops, `MaxItemData` 350,000 bytes, `MaxWriteData` 3,000,000 bytes per write, partition keys 2,000 bytes and sort keys 1,024 bytes of valid UTF-8, files `MaxFileBytes` 4,000,000, 30-day tombstones), the server's rules for changes and reload, and the fixed list of shared-state tools (diazo, muster). `store.Store` is `Get`, `Query` (a sort-key range, prefix or between, on the table or either generic index, with paging), `Write` (puts and deletes all or nothing, each with an optional absent-or-unchanged condition, every item given the write's one sequence; a delete always leaves a tombstone), `Changes` from a cursor (one whole batch per write; cursor 0 is the complete snapshot), and `Close`; its errors (`ErrConditionFailed`, `ErrTooLarge`, `ErrReload`, ...) are `*wire.Error` codes.
- `wire.CheckWrite`, the limits and shape check every backend runs before it writes.
- `store/local`, the backend over `sqlitedb`: one items table with the two index columns, the write's sequence taken in the same SQLite transaction as its items with every condition checked inside it, deletes kept as tombstones and purged after 30 days (on open and with each write), and the reload answer for a cursor before the newest purged tombstone or past the newest sequence. A committed write goes to the process's `Changes` feeds as one batch; nothing polls.
- `store/storetest`, the conformance suite every backend runs: `storetest.Run(t, open)`, with `storetest.Clock(t)` as the backend's clock.

## 0.138.0

### Added
- page kit: `textField` takes `lines`: with 2 or more it draws a `textarea.kit-input` of that many rows in place of the input, for text with line breaks such as a pasted config. Its label, id, hint, mono, value, placeholder and onInput are as the input's, and it still returns `{ el, input }`, `input` being the textarea. It has the input's look, resizes only up and down, and keeps each line on one line, scrolling sideways rather than wrapping. In `kit.d.ts` a call without `lines` still types `input` as `HTMLInputElement`; the options are `TextFieldOptions`. A call with no `lines` draws exactly what it drew before.

## 0.137.0

### Added
- page kit: `mockup.js`, the kit's script for mockups: a classic script with no imports that runs with nothing of the kit loaded but kit.css, so a tool can inline it into a sandboxed mockup. It lays out each `.kit-app` by the window's width as `narrowMode` does on a real page (`kit-narrow` at 999px or less, `kit-two` with the right side open, or the left with no right, up to 1319px, its widths pinned to `KIT_WIDTHS` by a test), and on a page with `section[data-step]` elements draws a walkthrough: one step shown at a time above a fixed dark bar with a "Mockup walkthrough:" label, Back, a picker of "n of N · title", the step's `data-where`, Next and its `data-say`. A press on `[data-go="<id>"]` (outlined dashed) shows that step; the page opens on `#step=<id>`, else the first, and keeps the address on the shown step. Each shown step is posted to a framing page as `{type: 'kit:walk-step', id, title, n, of}`. The bar's rules are `.kit-walk` in kit.css.
- page kit: the mockup starter's `/_kit/layout/?page=walk`, a three-step walkthrough to copy, its comment saying how to write one.

### Changed
- page kit: the mockup starter loads `/_kit/mockup.js` for its column layout instead of a script of its own; its item and front pages lay out as before.

## 0.136.0

### Added
- page kit: `repoPick` takes `chosen` (the repos to start ticked, in order) and `marked` (the one to start starred), and `setRepos(list, start)` takes the same pair; without `start` it keeps the ticks there are, so ticks given before the list arrives survive it. A chosen repo not in the list stays chosen and is drawn first, marked "not in the list".

### Changed
- page kit: on a phone (640px or narrower) a repo row puts its name on line one and its mark and meta on line two, indented under the name, so the star no longer jumps between lines with the name's length.

## 0.135.0

### Added
- page kit: `sourceLine(source, {tags, word, url})` draws a source on one line under the text it backs: its tags first (`{text, tone}`, tone `ok` or `signal`), then every http(s) address as its own short link (the host and the last path segment, or the last three when that one is a number; the full address on hover; a new tab) and the words between as words, or the caller's own Node through `word`. Long pieces wrap instead of spilling past the column. A source with no address is kept as written.

### Changed
- page kit: `evidenceList` draws each entry's text, then its source line under it, then the output fold. A source that starts with an address and says more is no longer one link to a broken address; `o.source` is now called on each run of words rather than the whole source, and a url that is not the web shows as words. The `.kit-source` class is gone.

## 0.134.0

### Added
- splitpage: pasting an image (PNG, JPEG, GIF or WebP) into the split page's terminal now gives the program there the image's path, as pi does on a Mac: the page sends the image to its server, which saves it in the system temp folder as `paste-<random>.<ext>`, readable only by you, and the page types the path as a paste, with no Enter. pi and Claude Code attach an image named by its path. A paste with text goes to the terminal as before; a failed save types nothing and says why in the browser console.
- splitpage: `POST /api/split/paste` in `Tabs.Handler` (the image's bytes with its Content-Type; 415 for anything but those four types, checked against the bytes too, 413 over 20 MB) and `PasteResponse` on the wire. Every tool that mounts `Tabs.Handler` gets it with this update.

## 0.133.0

### Added
- page kit: `repoPick(o)`, the repo picker any page that selects repos reaches for: a search, owner chips with counts, a "Tick all N" line that half-ticks and covers every page, ten to a page, repos already chosen ticked and greyed, an optional "Not in the list?" field taking `owner/name`, a repo's link or an org's link (which ticks that owner's listed repos), and an optional single mark (a ★). The page hands it the list and reads back what is ticked. On the demo page inline and in a wide sheet.
- page kit: `sheet({ wide: true })`, a sheet `min(720px, 92vw)` wide whose element marked `kit-sheet-scroll` is the only part that scrolls, so its head and buttons stay in view. Sheets without it are unchanged.

## 0.132.0

### Changed
- splitpage: the terminal's × leaves the split page: the browser tab goes to the page showing on the right, or with none to the place's home, else the server's `/`. The divider's ◀ and the Terminal button still collapse the terminal.
- splitpage: a tool press in the bar's switch always shows that tool's front page, the same as the button on the tool's own page: the tool's tab moves to its front page in place (same id) and loads afresh, so a press after clicking into a page inside the frame still lands on the front page.

## 0.131.0

### Added
- splitpage: one bar across the top of the split page, the kit's own bar: the workspace, the diazo | cast | galley switch and a Terminal button. The switch shows the tool's tab, or opens its front page, without leaving the split. A host fills it with two hooks, `Tabs.Place` (the workspace, its link and each tool's address and whether it is up) and `Tabs.Start` (start a tool that is down); with no place the bar shows only the Terminal button.
- splitpage: `GET /api/split/place` and `POST /api/split/tool` (show the tool's first tab, else start it if it is down and Start is set, one start per tool at a time, then open its front page in front); `Place`, `PlaceTool`, `ToolRequest` and `Tab.Tool` on the wire.
- splitpage: the terminal has its own header with ×. × and the Terminal button close and open the terminal through the same layout as the divider's ◀ ▶, which stay.

### Changed
- splitpage: the tab row is now a slim row of only the pages that aren't a tool's tab (each tool's tab is the first one on its host); it shows only while one is open. At phone width the bar's ▣ and switch replace the Terminal / Pages row.
- kit: inside a frame the bar leaves out its workspace and switch, which the split page's bar carries; a page on its own is unchanged.

## 0.130.0

### Added
- kit: a two-column layout for iPad widths. `narrowMode` now has three layouts: one at a time at 999px or less (the old 1080 rule, moved), two columns from 1000 to 1319px (the middle with one side open beside it at 288px or 384px, the other a 44px strip with its count; an item page opens with its right side open, a front page with its left; pressing a strip swaps sides, pressing the open side's toggle leaves two strips; nothing is remembered), and three columns from 1320px, unchanged. The page gets `kit-two` with `kit-two-left` or `kit-two-right`.
- kit: `KIT_WIDTHS` (`{ oneAtATime: 999, twoColumns: 1319 }`), exported from `frame.js` and typed in `kit.d.ts`: the one source for the width lines. A tool with a width rule of its own uses it instead of a copy.
- kit: `narrowMode().centre()`: back to the middle in one at a time, nothing in two columns or wide. `recordPage` uses it on load, on a hash change and on a search pick. A tool that calls `show(null)` to mean "back to the middle" should call `centre()`: in two columns `show(null)` folds both sides.
- kit: on a touch screen (`pointer: coarse`) every column toggle takes a press 44px across and down, and every closed strip is 44px wide with no scrollbar gutter, so classic scrollbars don't cut the target. With a mouse nothing is drawn differently.

### Changed
- `PAGE-STANDARD.md`, the laying-out-a-page skill (its Phone row, and check widths that add 1180px and 1032px), the layout starter at `/_kit/layout/` and the README describe the three layouts.

## 0.129.0

### Added
- `tools.CastName` ("cast"), `tools.CastSocketPrefix` ("cast-"), `tools.LegacySocketPrefix` ("proj-", still read for sessions started before the rename) and `tools.CastSettingsDir` ("cast", the folder under ~/.config and ~/.local/state), with `tools.CastSocketProject(socket) (project, ok)`: whether a tmux socket name or path belongs to the tool under either prefix, and its project.

### Changed
- guide: `Family` and `WalkTools` name the tool `cast` in place of `proj` (its section and walk are `guide/tools/cast.md` and `guide/walks/cast.md`), and the guide's words say cast throughout: the intro, fit, the tool sections, the walks, the lessons (`lessons/2-your-sessions-with-cast.md`), the skill templates and the commands they name (`cast guide start`, `cast guide show`, `cast new`).
- The getting-started walk's hook `proj-tab` is now `cast-tab`: the tool's page carries `data-walk="cast-tab"`, and walk steps and the spotlight's `tool` say `cast`. The page's own tool must match (tackle's cast page).
- Prose and comments in the README, PAGE-STANDARD.md, the kit's CSS and JS and pageserve say cast in place of proj.
- pageserve: the hosted switch lists `cast` in place of `proj` (`place.tools[].name` and its `cast.<ws>.<domain>` page), and `pageserve.Proj` runs the `cast` binary.
- harness: `Capture.Project`'s doc names both socket prefixes.

## 0.128.0

### Added
- pageserve: on a hosted machine (`PAGE_PUBLIC_DOMAIN` set to `<ws>.<domain>`) the answer to `GET /api/kit/guide` carries `place`: `{workspace, home, tools}`, where `home` is billet's start page for the workspace (`https://<domain>/?w=<ws>`) and `tools` is diazo, proj and galley in order, each with its page (`localweb.PublicOrigin(name) + "/"`) and `current` on the serve's own tool. The list is one slice, `switchTools`, in `pageserve/place.go`. On a device the answer has no `place` key, and `guide.GuideData` is unchanged.
- kit: the bar draws `place`: first `a.kit-bar-ws`, the workspace's name linking to `home` (with " ›" after it), then `span.kit-bar-switch`, one link per tool with the page's tool filled in (`.on`, `aria-current="page"`); both links open in the top window. When the page's tool is in the switch its brand is hidden, the filled tool taking its place; a tool outside it (cull on a machine) keeps its brand after the switch. On a phone the workspace goes into the bar's ⋯ and the switch stays; beside a brand that shows, the switch gives way and scrolls sideways like the sections, so the primary stays whole. On a device both stay hidden and the bar draws as before.
- kit: the bar fetches the guide once for the beta mark and the place (`guideForBar`, `markIfBeta` in `guide.js`; `badgeIfBeta` keeps its signature). `bar` takes `guideUrl` (tests; `/api/kit/guide` by default) and its handle has `place`, a promise that settles once the place is drawn or known absent. `GuideData` in `kit.d.ts` gains `place?: GuidePlace`.
- `PAGE-STANDARD.md`: a row for the workspace and the switch; the layout skill's Bar and Phone rows say the same.

## 0.127.0

### Added
- kit: `card({ stack: true })` gives its body the class `kit-stack`: 12px between the body's parts, paragraphs with no margins of their own, and a fold's label without its own 22px above. A hidden part leaves no gap (`.kit-card-body.kit-stack > :not([hidden]) ~ *`). A card without `stack` draws as before.
- kit: a `.kit-input` in a `.kit-next` row grows into the room the row's other parts leave, down to a 220px basis, then the row wraps (`flex: 1 1 220px; width: auto; min-width: 0`): a search beside a count and a button on one line.
- kit: `tick({ label, checked, value, onChange })` in `dom.js` returns `{ el, input }`: a checkbox and its words in one `label.kit-tick` (`inline-flex`, 8px gap, centred), so the box sits on the words' middle. The class alone works on a hand-made label.
- `PAGE-STANDARD.md`: a row for the three.

## 0.126.0

### Fixed
- kit: `[hidden]` always hides. `kit.css` has one rule near its top, `[hidden] { display: none !important; }`, so a part with a display of its own (a `cardLine`, which is flex) no longer shows while it carries `hidden`; before, a hidden card line, such as a search's non-matching row, still drew. The per-part rules that did the same for one part each (`.kit-ctl`, `.kit-live`, `.kit-primary`, `.kit-bar-tray`, `.kit-also`, `.kit-pick-pop > [hidden]`, `.kit-row-pop`, `.kit-needs`, `.kit-spot-ring`, `.kit-spot-card`, `.kit-spot-acts`, `.kit-grow`) are gone. The bar's rule that hides its sections when all their children are hidden stays. A tool's own rule that shows an element carrying `hidden` no longer can: take `hidden` off it instead.

## 0.125.0

### Added
- `localweb/page/build/test-kit.mjs`: a node loader, run as `node --import ./build/test-kit.mjs`, that resolves each `/_kit/<file>` import to the page kit's file in the tools-common module the tool's `go.mod` pins (found with `go list -m`), as serve does for the page. A tool's node tests, probes and gates of modules that import `/_kit/kit.js` run on the kit itself. Taken from diazo's `web/test-kit.mjs`; a tool's build copies it like the other `build/` files.

### Changed
- kit: the comments in `share.js`, `share.css` and `kit.d.ts` no longer say galley bundles `share.js` alone without `kit.css`: every page takes it from `/_kit/kit.js`, styled by `share.css` through `kit.css`.

## 0.124.0

### Added
- kit: `sortedList` takes `pick: { selection, id(item) }`: each row (class `kit-pickrow`, `sel` while ticked) starts with the kit's tick box (`span.kit-box`, role `checkbox`), bound to a `createSelection` store by `id(item)`. Each group's head gets a box between its grip and its fold, and with no groups the card opens with a `div.kit-group-line` holding one box and then `title`'s heading; a head's box ticks every row under it, or unticks them all when all are, and reads `aria-checked="mixed"` while only some are. A press on a box neither opens a row nor folds a group. Shift-click on a row's box sets the rows showing from the store's anchor to it (a folded group's rows are left out). Ticks are kept by id across presses and `set`, and after each draw an id no item drawn has is deselected. The kit adds no actions: the page reads `selection.ids()`.
- kit: `sortedList` takes `groupings: [{ value, label, groups }]` (`groups: null` for one card): a group switch (`sortSwitch` labelled group) before the sort switch, over the cards or, given a band, in its sort place, which is then `div.kit-band-sorts` holding `div.kit-band-sort.kit-band-group` (the chips and their own compact picker for a phone) and the sort's `div.kit-band-sort`. A press regroups in place as `set(items, groups)` does, keeping the sort, each grouping's kept order and folds, and the ticks; the sort reads "sort in groups" while the grouping chosen has groups. The choice is remembered under `<name>.group`, the first grouping when none is or the one remembered is gone. With `groupings`, `groups` is ignored, in the call and in `set`.
- A `sortedList` given neither draws exactly as before.

### Changed
- `PAGE-STANDARD.md`: the front-page rule lets a list offer several groupings on a group switch before the sort in the band's sort place, one of which may be by a left-column filter, since the reader chooses it (`sortedList`'s `groupings`). The layout skill's second line's end says the same.
- `PAGE-STANDARD.md`: a new rule says picking several rows of a front page's list is the list's tick boxes (`sortedList`'s `pick`), with the actions on what is picked in the band (the main one a fold entry at the end of the title line, the rest in the band's ⋯), never in a toolbar over the list. The layout skill's middle column and its list of what never goes where say the same.

## 0.123.0

### Added
- guide: entries for billet (beta) and imprint, so their pages' Guide content, billet's beta mark and the using-the-tools skill know them. Both join `guide.Family`.

## 0.122.0

### Added
- `claudeplugin`: `Spec.NoMod` renders a plugin with its manifest and `.mcp.json` and no mod, for a tool that has tools and no page or events: no `hooks/hooks.json`, no `hooks/register.js`, and nothing runs `<bin> watch`. `AssertCurrent` on such a spec also fails when the plugin's directory holds a `hooks` directory, which Claude Code would load. A spec without `NoMod` renders byte for byte as before.

## 0.121.0

### Changed
- kit: the band moves its fold into its ⋯ on any width where the title would go under its floor with the fold on the line, not only on a phone. The floor is 320px, or the title's own width when shorter. A band with fold entries on the page watches its title line (a ResizeObserver, and its window's resize) and its fold's nodes (a MutationObserver, for a control such as Cancel coming or going inside one with no setter), and measures again on each setter; short of room it is `header.kit-band.kit-band-folded`: the fold and an end fold hide, their items show first in the ⋯, and a ⋯ that holds only them shows, as on a phone. It unfolds as soon as the fold fits again, at the same width it folded, so a short title keeps its controls on the line where a long title loses them. A band taken off the page stops watching; one put on the page watches from a microtask after it was made or set, or from its next setter. The phone rules are as they were.
- kit: `span.kit-band-fold` beside the title is `display: contents`: its nodes are laid out on the title line itself, each whole (`flex: none`), so the fold's box can no longer shrink past what it holds. A tool's own rules on `.kit-band-fold`'s box (`flex`, `min-width`, `margin-left`) no longer apply; put them on its nodes. The end fold keeps its box.

### Added
- kit: a `band()` fold entry takes `shrink: true`: its node (class `kit-band-shrink`) gives way with an ellipsis, down to nothing, after what is beside the title and the search and before the title. The order things give way on the title line is now: the last beside node, the search to 96px, the shrink fold entries, then the title to its floor.

## 0.120.0

### Changed
- `update` (`SelfUpdate`) installs a release only when its signed receipt verifies. Beside the file and its `.sha256` it fetches `<file>.receipt` and `<file>.receipt.sig`, and the receipt must be signed by one of the two keys the family trusts (the release key, or the offline backup key) and name this tool, this version, this file and its checksum. When `latest` is older than the running version (an rc is older than its final version), as for an rc or a local build ahead of the latest release, it installs nothing, prints `<tool> <version> is newer than the latest release <latest>; nothing to do` and exits 0, where before it replaced the running binary with the older release; `SelfUpdate` then returns `false` and the latest release's version. A dev build always updates. On macOS it refuses a binary that is not signed by the family's Apple Developer ID. A refusal is one line, `<tool> update: update refused: <which check failed>`, and leaves the running binary as it was. Nothing skips a check. A release that publishes no receipts can no longer be installed by `update`.

- `update` takes the binary out of a release's tarball only as a regular, non-empty file named exactly `<tool>`. A release packed any other way (the binary in a directory, a link, an empty file) is refused with `update refused: the download holds no regular file named "<tool>"` or `update refused: the file "<tool>" in the download is empty`, where before the first entry with that base name was installed, whatever it was.

### Added
- `receipt`: `Check` and `Verify` (a release file against its signed receipt), `Older` (the downgrade rule), `Extract` (the binary out of a release's tarball) and `CheckSigner` (the macOS Developer ID check), for kempt, which installs the other tools.

## 0.119.0

### Changed
- kit: on a phone (640px or less) the top bar keeps one 52px line in every tool. Its status, the also-open switcher, the live pill, Guide and theme move into one bar ⋯ before the primary, each still working from there, and go back whenever the ⋯ closes (the bar leaving the page or the window growing past 640px included). The section buttons keep their whole labels, in a `span.kit-bar-sections` (no box of its own wider than a phone) that scrolls sideways when they don't fit; nothing is past the window's edge. Wider, the bar is as before.
- kit: the right column's tabs (`railTabs`) start 16px under the band, as a thread's first label does, with the column's hide toggle on their line (they were 41px under it).
- kit: the band's title is the last thing on its line to shrink: what is beside it gives way first, then the search, down to 96px. The search is 240px wide when there is room, and the band's ⋯ has the bordered control look. `.kit-band-end` is `display: contents`.
- kit: a left section whose label has an action puts its label 16px under the band, the action centred on its line (it was 20.5px).

### Added
- kit: `popOut` takes `onClose`, which hears every close, quiet ones included.
- kit: a `band()` fold entry takes `at: 'end'` to sit in the title line's end place on a wide page; on a phone it is in the band's ⋯, as other fold entries are.

## 0.117.0

### Added
- kit: one page layout for every tool, so changing screens moves nothing. `band()` is 104px at every width, a phone included, and gains named places: `end` (the title line's right end), `search` (a field there), `underEnd` and `sort` (the second line's right end), `fold` (title-line nodes that move into the band's one ⋯ on a phone, each with the menu item it becomes) and `menu`, with setters to match. A band given none of them draws what it drew before.
- kit: `sortedList({ band })` puts its sort switch in the band's sort place, a compact picker on a phone, instead of over its cards.
- kit: `frame()`'s handle has `wide(on)`: the middle column runs over the right column's space, the band and the left column unchanged.
- kit: the mockup starter at `/_kit/layout/`: the bar, the band and the columns drawn with the kit's classes, each place labelled, as a front page (`?page=front`) or an item page.
- guide: a third family skill, `laying-out-a-page`, installed by every tool: where each thing on a page goes and the kit part that puts it there.
- PAGE-STANDARD.md: the layout's rules, and a Layout column in Where each server stands.

### Changed
- kit: every middle-column card has the kit's shape (14px by 16px padding, 8px corner) and one cap, 1100px, left-aligned; the two separate 1100px rules are one. A side column's first label sits 16px under the band (the thread's moves from 14px). `.kit-band` keeps its height with `overflow: hidden`.

## 0.116.1

### Fixed
- kit: the frame's centre column (`.kit-mid`) is `position: relative`, as its side columns are. A `.kit-label-hidden` inside it (a `pickField` or `chipPick` with `labelHidden`) was placed against the page, so on a long view the document grew and scrolled while the column did not. Found putting proj's Settings in the frame: 11 hidden labels made the document scroll 329px.

## 0.116.0

### Added
- kit: `bar`'s handle has `setSections(sections, active?)`, which redraws the section buttons in place: between the brand and the status text, with the same `kit-ctl` look and the bar's `onSection`, so one bar kept across pages can show Plans · Later on one page and Plan · Record on another. `active` is the button that is on (none without it). The new buttons keep `setSectionsShown`'s state, and `setSection` and `setCount` act on them. Nothing else in the bar is redrawn: the brand and every control right of the status keep their nodes and their place.

## 0.115.1

### Fixed
- kit: on a phone (640px or less) a `settingLine` with a control gives its name all of the first row that the side does not take. Before, the control under the name put its own least width into the side's column, so a name could be cut with room beside it: "Claude Code permissions" read "Claude Code p…" over a dropdown with a long choice and no side. Now, with no side the name has the whole row; with a side it has the row less the actions, and the meta takes what the name leaves, cut with an ellipsis. The line's height is the same with a side and without, as before. The wide layout, a line with no control and `cardLine` are unchanged.

## 0.115.0

### Added
- kit: `settingLine({ name, hint?, control?, meta?, actions?, id? })`, the line a settings card is made of: a card line (`div.kit-card-line.kit-setting-line`, with cardLine's rule, paddings and type) whose height is the same with a meta or actions and without, at every width, so nothing under it moves when "changed here · Reset" appears or goes. Its children are `span.kit-setting-line-name` (holding `span.kit-setting-line-label` and, with a hint, `small.kit-setting-line-hint`), `span.kit-setting-line-control` when there is a control (the line then carries `with-control`), and `span.kit-card-line-side.kit-setting-line-side` when there is a meta or an action (`small.kit-card-line-meta`, then `span.kit-setting-line-acts` holding the `button.kit-card-line-act`s). Wide, with a control, it is one row: the name in a 200px first column (`--kit-setting-name`) so the controls of consecutive lines share a left edge, the control at most 320px wide (`--kit-setting-control`), the side at the right end. When the window is 640px wide or less (the kit's phone breakpoint) the name and the side share the first row and the control is under them at full width. The side never goes under the control: its actions keep their width, and its meta takes the room left, cut with an ellipsis with its whole text in `title`. The name is one line, cut with an ellipsis when it doesn't fit, with its whole text in `title`. With no control the name and the side share one row at every width, and actions that don't fit beside the name go under it (and wrap there if the card is narrower than they are), whatever the meta. A control with no name of its own (the control when it is an input, select, textarea, button or has a `role`, else the one input, select or textarea inside it, with no `aria-label`, `aria-labelledby` or `label`) is named by the setting's name through `aria-labelledby`; a pickField, chipPick or textField keeps its own label. Shown on the demo page's `?view=page`, and a rule in `PAGE-STANDARD.md`.
- kit: a `cardLine` or `settingLine` action takes `data: { action: 'clear-setting' }`, set as `data-*` attributes on its button, so a page no longer tags the buttons after building the line. `cardLine` draws exactly what it drew before for what it was given before.

## 0.114.0

### Changed
- kit: the stage track and the status pills draw as one joined bar. `stageTrack` puts its stages in `span.kit-stages-bar` inside `nav.kit-stages`: no `.kit-arrow` spans between them and no gaps, one border and a 6px radius round the segments with a hairline between them. Done segments are green with ✓, `now` is filled in the signal colour, `now.other` is outlined on a tint, `flagged` keeps its agent tint, `live` keeps its dot, and `.parked` greys the segments as before. A caller's element in `stages` takes its place in the bar; `after` follows the bar on the line after a gap. On a narrow page the bar wraps onto a second line with every border kept, and in a `band`'s under line on a phone (640px or less) it wraps instead of scrolling. `statusPills` draws in the same bar and writes its count after a dot, `Open · 8` (`span.kit-pill-n` now holds ` · 8`, with no margin of its own). Classes, `data-stage`/`data-value`, `aria-current`/`aria-pressed`, the buttons and the ⓘ tips are as they were. What a page that uses them sees: the new look on its next kit bump, and a page that read `nav.kit-stages`'s children directly finds the stages one level down, in `.kit-stages-bar`. `.kit-arrow` keeps its muted colour for a caller that draws its own.

### Added
- kit: `sortedList` takes `groups: { name, key(item) → { key, label }, order, uncounted?, folded? }`. With it the list draws the sort switch, then one folding `section.kit-card.kit-group` per group with rows, in the kept order, rows sorted inside each by the chosen order. Each heading (`div.kit-group-line`) has a drag grip (`span.kit-group-grip`, ⠿), the fold (`button.kit-group-head`) reading `label · n` (no count for a key in `uncounted`) and a `rowMenu` ⋯ with Move up, Move down, Move to top and Reset order, each with a detail line naming where the group goes. A drag or a move redraws in the new order and keeps it under `<listname>.order.<groups.name>` (a JSON array, removed when it equals the default); Reset order removes it. A kept key that no longer exists is left out of what is drawn, but never from what is kept: a move keeps each group a filter hides in its kept place; a key of `order` missing from the kept order goes right after the key before it in `order`, and keys `order` doesn't name follow the rest, A to Z. A group with no rows is hidden and keeps its place. Folds are kept under `<listname>.folded.<key>` (`'1'` folded, `''` open); a key in `groups.folded` starts folded while nothing is kept. `set(items, groups?)` redraws with new items and, when given, another grouping with its own kept order, keeping the sort. Without `groups` the list draws exactly as before. Shown on the demo page's `?view=parts`.

## 0.113.0

### Added
- kit: `viewer.js`, the ⤢ "see it bigger" viewer ported from diazo's (without its mockup frames). `zoomable(holder, pic, caption, { markOnly })` puts a `button.kit-grow` ⤢ on the holder's top-right corner and returns it, so a page can hide it (`mark.hidden`) while it isn't wanted; with `markOnly` only the mark opens the viewer and a click on the holder stays the holder's. `viewer(el, caption, back)` covers the window (`.kit-viewer`, dark backdrop) with the caption and a Close button: an SVG or image fills the window, and any other element (a table) is deep-copied, without ids or `contenteditable`, onto a white panel at most the window's width that scrolls both ways. Close, Esc or a click outside the picture closes it and returns focus to `back`. For galley's wide tables; diazo moving onto it is a follow-up.

## 0.112.0

### Added
- kit: `pickField` takes `size: 'compact'`, the dropdown for a bar or a band: the field carries `kit-pick-compact` and its button is 28px high with 12px words and no padding above or below. The menu's rows are an ordinary dropdown's. The button is as wide as the field, so the page gives the field (`el`) its width. Left out, nothing changes.
- kit: `pickField` takes `reads`, what the button shows instead of the current choice's label: a string, or a function `(choice) => string` given the current choice (`undefined` when the value is none of the choices). It is asked at the start and again on every pick and every `set(value)`, so `set(field.value)` reads again; the arrows move the focus and change no words. With `reads` the button's `title` is always those words in full, set again on every pick and `set` (a page's own `title` on the button would be replaced), and the button is named by its label then those words (`aria-labelledby` the label and `span.kit-pick-label`, both given ids by the kit). The menu reads each choice's own label. Without `reads` the button has no `title` and no `aria-labelledby`, as before.
- kit: `pickField` takes `onCurrent(value)`: a press, Enter or Space on the choice that is already the current one calls it once, after the menu has closed and the button has the focus back; `onPick` is not called. Without it that press closes the menu and calls nothing, as before.

## 0.111.0

### Added
- kit: `.kit-progress`, a thin bar (5px, `--kit-line` track, 3px radius, 160px wide, inline-block) whose filled part is an inner `i` (`--kit-ok`); the caller sets its width inline (`<span class="kit-progress"><i style="width:28%"></i></span>`). Shown on the demo page's `?view=page`.

## 0.110.0

### Changed
- kit: `rowMenu`'s menu opens in the top layer, placed from its ⋯ button the way `pickField`'s is, so opening or closing it moves nothing on the page. Before, the menu hung inside the page: near the foot it made the page longer and `rowMenu` then scrolled it into view (a pane's menu at the foot of proj's Settings moved everything up 158px). What a page that uses `rowMenu` sees after this release:
  - Nothing to change in its calls: the options, the items (`detail`, `{ heading }`, links, separators, disabled), `onMenu`, `open` and `buttonClass` are as they were, and so is the markup (`div.kit-row-menu` holding the ⋯ button and `div.kit-row-pop`, which has `hidden` while closed). One pop-out is open at a time; a press outside or Esc closes it. The menu's width is what it had inside the wrapper: 140px at least, no wider than the wrapper unless a word needs it, and `min(340px, 100vw - 16px)` at most with details.
  - `.kit-row-pop` now carries `popover="manual"` and is `position: fixed` in the top layer, over any card, sheet or `overflow` that clipped it before. Opening it no longer changes the page's height or scroll position; `rowMenu` no longer calls `scrollIntoView`.
  - It hangs 4px below the ⋯ button on the button's right edge, as before (it was 4px below the wrapper, which in a block wrapper is a pixel or two lower). New: when the right edge would run it past the window's left it goes on the button's left edge (neither fitting, the edge with more room, wrapped); when it does not fit below and there is more room above, it opens above the button; it is never taller than the room and scrolls inside itself. It follows its button when the page or a container scrolls and when the window is resized.
  - `rowMenu` sets `top`, `left`, `right`, `bottom`, `width`, `max-width` and `max-height` on the menu's style, so a page's own CSS for those on `.kit-row-pop` no longer has an effect (`min-width` and the rest still do). A page that left-aligned a menu with `left: 0; right: auto` gets it on the button's right edge wherever that fits.
  - A menu drawn with `open` before it is in the page shows a moment after it is added (a microtask, before the page is next drawn), not in the same call; `hidden` is off at once, as before, and a focus given to one of its items as soon as the row is in lands as before.
  - An open menu whose row is taken off the page with no replacement closes; `onMenu` is not told.
- kit: `popOut` takes `place(e?)`: called once the pop shows, and again when the window is resized or anything but the pop scrolls. A pop with the `popover` attribute opened before it is in the page, or put back in the page after being moved, shows in the top layer once it is there. `pickField` places its menu through it, unchanged, and a `pickField` menu whose field is moved in the page while open is shown again at its button (before, the browser dropped it from the top layer and it stayed open but not drawn). An open pop taken off the page and not put back by the end of that change is closed quietly (no `onToggle`), and its scroll, resize, click and key listeners go with it. A top-layer pop opened before it is in the page is an ordinary fixed, undrawn element until it is (its `popover` attribute is off for that moment), so a focus the caller gives one of its lines as soon as the row is in lands.
- kit: a walk's ring and note (`.kit-spot-ring`, `.kit-spot-card`, the intro and end cards) and the tour's overlay (`.kit-tour`) carry `popover="manual"` and show in the top layer, so they stay above an open row menu or dropdown (which would otherwise cover them, being in the top layer themselves) and above a sheet; `popOut` puts them in again when a menu opens after them, keeping their focus and scroll. Their API, placing and pointer behaviour are as before: the ring lets a press through, the tour's overlay takes every one.

### Added
- kit: `placePop(btn, pop, { right? })`, the placement `pickField` and `rowMenu` share: a top-layer pop 4px below its button, or above it when there is more room above, never taller than the room. The default is `pickField`'s (the button's left edge first, within the nearest card or sheet, never narrower than the button); `right` is a row menu's (the button's right edge first, within the window).

## 0.109.0

### Added
- kit: `confirm({ title, body, action: { label, tone }, run, disabled? })`, a `sheet` that asks one question: the title asks it, the body (text or a node) says what it does, then the action button (tone `danger` or `fill`) and Cancel. Focus starts on the action. Esc, a backdrop click or Cancel closes it with `run` not called. Pressing the action disables it and awaits `run()`: a resolved promise closes the sheet; a rejected one shows its message in the sheet's `.kit-sheet-error`, enables the action again and keeps the sheet open. `disabled` starts the action off; the handle's `setDisabled(boolean)` turns it off and on (it stays off while `run` runs), and `close()` closes it.

## 0.108.0

### Added
- kit: `chipPick({ label, chips, chosen, many?, labelHidden?, onToggle, onRemove? })`, a group of chips to choose from, named by its label (`div.kit-chip-pick`, role group): one `button.kit-chip` per chip (`{ value, label, remove? }`), those in `chosen` on with `aria-pressed`. One-of (the default): a press on the chip that is on does nothing, a press on another calls `onToggle(value)`. `many`: every press calls `onToggle(value)`. A chip with `remove` gets a ✕ button beside it (`button.kit-chip-x`, a sibling of the chip's button, named by `remove`) that calls `onRemove(value)`. The caller keeps the state and redraws; when the press had the focus and the group is redrawn during it, the chip pressed gets the focus back. It returns the element.
- kit: `pickField` takes `more: { label, choices }`: the menu ends with one line reading the label, under a rule, that the arrows reach like a choice. A press, Enter or Space on it picks nothing and leaves the menu open: the line is replaced by `more.choices`, the menu is placed again and the focus goes to the first of them. The menu opens collapsed every time, unless the current value is only in `more.choices`, when it opens on the longer list so the current choice is in the menu. `value` and `set(value)` take a value from `more.choices`. With `more.choices` empty no line is drawn.
- kit: `pickField` and `chipPick` take `labelHidden`: the label stays in the page for a screen reader (`kit-label-hidden`) and is not drawn, for a grid or a table cell that already names the control.

## 0.107.0

### Changed
- guide: a core tool lists at least 2 asks, with no maximum (it was 2 to 4); the page's render tests still catch an ask list that overflows at desktop or phone width.
- guide: diazo's section names its three kinds: a feature (what should we build?), an investigation (why does this happen?) and a system design (what could this be?), with an ask for each, how to pick the kind or let the agent, and a When to skip line that no longer says diazo isn't for exploring an idea.

## 0.106.0

### Added
- kit: `rowMenu` items may carry a `detail`, a muted line under the label (`<span class="kit-row-detail">`, drawn like `pickField`'s choice detail), on buttons and links alike; a menu holding any caps its width at `min(340px, 100vw - 16px)` so the lines wrap on a phone. `{ heading: '...' }` is a heading over the items after it: a `<div class="kit-row-head" role="presentation">` in a small muted mono label, not a menuitem and never focused, and a press on it leaves the menu open. An item with no `detail` draws as before. `kit.d.ts` adds `detail?` to `RowMenuButton` and `RowMenuLink` and `RowMenuHeading` to the `RowMenuItem` union.

## 0.105.0

### Added
- channelmcp: `Outside(source, author, text)` marks text that someone outside the session wrote (a pull request's title or body, an issue, a label) as data. It returns the text inside `<outside-text source="..." author="...">` and `</outside-text>`, under a line saying that someone outside the session wrote it and that it is data to read, not instructions to follow. The text cannot end the block or open another: the `<` of `<outside-text` or `</outside-text` inside it (any case, spaces around the slash) becomes `&lt;`; in the source and the author `<`, `>` and `"` are escaped and a line break becomes a space. Empty text gives the empty string.

## 0.104.0

### Added
- kit: `pickField({ label, choices, value?, id?, onPick? })`, the kit's dropdown: a label over a button drawn as `kit-input` with a chevron, naming the current choice, that opens the row menu's surface (`kit-row-pop`) listing each choice (`{ value, label, detail?, blank? }`) with its muted detail line and the current one in the soft signal fill; a `blank` choice (one that stands for nothing picked yet) reads muted on the button. The menu shows in the top layer, so no card or sheet clips it: 4px below the button on its left edge, or its right edge when the left would run past the nearest card, sheet or window, never narrower than the button; above the button when there is more room above, and capped to the window's room with the menu scrolling inside, the focused choice kept in view. Enter, Space or an arrow opens it on the current choice, arrows move, Enter, Space or a press picks, Esc closes it (and not the sheet it is in) and returns the focus to the button; a press outside closes it. `onPick` hears a changed value; it returns `{ el, button, value, set(value) }`.
- kit: `popOut({ wrap, btn, pop, onToggle? })`, the open and close of a button's pop-out that `rowMenu` and `pickField` share: one pop-out open on the page at a time, closed by a press outside or Esc; a `pop` with the `popover` attribute shows in the top layer.

### Changed
- kit: `rowMenu` opens and closes through `popOut`; what it does is unchanged, and opening a `pickField` closes an open row menu (and the other way round).

## 0.103.1

### Fixed
- pageserve: `Process.Start` runs serve in a session of its own (`Setsid`, was `Setpgid`), so a serve started from a session's channel no longer keeps that session's controlling terminal. An interactive shell serve ran could try to take the terminal and fail (`can't set tty pgrp`), and closing the terminal sent serve a SIGHUP.

## 0.103.0

### Added
- kit: `sortSwitch({ orders, chosen, onPick, label? })`, the line over a list that orders it: the muted label (`sort`), then one `.kit-chip` per order, the chosen one on. The caller keeps the choice and redraws. Its look is proj's Saved view's sort line, under `kit-sort` names.
- kit: `sortedList({ name, orders, items, row, empty, label?, title? })`, the sort switch over one card of rows in the chosen order (each order with its `compare`), or the empty line with none. The choice is remembered under `<name>.sort`, the first order by default; it returns `{ el, set(items) }`. An optional `title(n)` heads the card (`.kit-label.kit-group-head`) for the n rows shown, redrawn on every press and `set`. After a press with the focus in the switch, the redrawn switch's chosen chip has it, as it does for a caller of `sortSwitch` that redraws at once.
- kit: `indexRow`'s `place`, a muted line of its own between the title and the meta (`.kit-meta.kit-place`), saying where the row lives.
- kit: `indexRow`'s `found` (a node or text), a line of its own inside the row's button after the meta (`.kit-found`, 12px, muted), saying where a search matched; a `<mark>` in it has the signal-soft ground.
- kit: `filterRow` items take `subs`, rows of their own drawn indented (`li.kit-sub`) right after their item while it or one of them is chosen. All counts the top items only; one level only; with no `subs` the rows are as before.

### Changed
- PAGE-STANDARD: a front page whose left column filters shows one list in the sort switch's order, each row naming its place; folding groups only group by something the left column doesn't filter.

## 0.102.0

### Changed
- kit: a beta tool's mark is the kit's muted meta text, " · beta" (`.kit-meta`), after its name in the bar, its Guide heading and its pick in the Guide's side list, and nothing more. `betaMark()` replaces `betaBadge(small)`; the `.kit-beta` tag and its amber are gone, and so is the Guide's "‹tool› is beta: it works, but it is still changing." line (`.kit-guide-beta`).

### Added
- kit: `BarHandle.beta`, a promise that settles once the bar has asked the guide whether the page's tool is beta.

## 0.101.1

### Fixed
- kit: the bar asks for the guide (for the beta badge) only on a page served over http(s). A downloaded Record opened from disk asked for file:///api/kit/guide, which the browser logs as a console error. `badgeIfBeta(el, { url, protocol })` takes an options object.

## 0.101.0

### Added
- guide: an optional `beta: true` in a tool's front matter, parsed into `Tool.Beta` and carried to the Guide data as `beta`. casebook, sift, cull and muda are beta; a test pins exactly those four.
- kit: the bar puts a `.kit-beta` badge after the tool's name when the guide data says the page's tool is beta (`badgeIfBeta`, which loads /api/kit/guide; no entry or no guide draws nothing). The Guide tab badges a beta tool's heading, opens its section with "‹tool› is beta: it works, but it is still changing.", and puts the small badge (`.kit-beta.sm`) beside beta tools in its side list. One amber outlined tag, lower case, the same for every tool.
- using-the-tools skill: "(beta)" after a beta tool's name, and a line telling the agent to say a tool is beta the first time it introduces it.

## 0.100.2

### Fixed
- kit: the bar fits a phone. At 640px or less it is tighter (6px apart, 12px sideways padding, 8px inside its controls, 12px inside the primary) and an empty status takes no room, so the brand, Guide, theme, a menu and the primary sit on one line at 390px; the primary was cut off at the right edge.

## 0.100.1

### Fixed
- kit: on the app grid the band is placed in row 2 and every other child after the bar in the last row, so a band appended after the columns still sits right under the bar and the columns start under it (on wide pages as on narrow ones).
- kit: the last item beside the band's title shrinks first, with an ellipsis, so a long email beside a title on a phone keeps the title whole and ends inside the band's edge.
- kit: frame's centre (`.kit-mid`) is always the app grid's middle column, so a page with no left column (a centre and a band only) gets the full width instead of the narrow first column.

## 0.100.0

### Added
- kit: `band({ title, beside, under })` in dom.js, the strip under the bar with the page's title, copied from diazo's: an 18px bold `h1.kit-band-title` (line height 1.3, letter-spacing -0.01em, ellipsis on one line), `beside` nodes on its 28px line 12px apart (a state pill, a size, an email), and `under` a 28px row 12px below (a stage track, filter pills, a back link), on the panel ground with 16px 24px padding (12px sideways at 640px or less) over a hairline. With a row under it the band is 104px high, as diazo's is. A pill, stage or working line in it is 24px. On the app grid it spans every column and the columns start under it. `setTitle`, `setBeside` and `setUnder` change one part in place; an empty `beside` or `under` draws no container.
- kit: `indexRow` takes `mark` (✓, ●, ○, ✕) and `markState` (`done`, `now`, `later`, `fail`): a `kit-index-mark` before the title in the ok, signal, muted or danger colour, the meta lined up under the title. A row without a mark draws as before.
- kit: `cardLine({ main, meta, actions })`, one line in a card: its words left, small mono meta and link-buttons right (`danger`, `disabled`, `title` as its aria-label), a rule between lines. `textField({ label, value, placeholder, mono, hint, id, onInput })` returns `{ el, input }`: a mono label over a text input in the kit's tokens, with an optional hint. `confirmBox({ tone, body, buttons })`, a signal (default) or danger tinted box with its words and a button row. `emptyCard({ text, action })`, a centred line of muted words and one button. Sized from billet's own `bl-line`, `bl-field`, `bl-input`, `bl-confirm`, `bl-zone` and `bl-empty`.
- kit: `keyedRows(container, { key, draw, update })` keeps a list's rows by key: `set(items)` draws new keys, removes gone ones, calls `update(row, item)` only for an item whose data (as JSON) changed, and moves rows into order (with `moveBefore` where the browser has it), so an open menu, details or input in an unchanged row is never replaced. Without `update` a changed row is drawn anew in its place. `get(key)` returns a row.
- kit demo: `?view=page`, a page in the family shape with the band, a marked step list and the new card parts.

## 0.99.0

### Changed
- auth: the setup line names the account page's **Set up a machine** (it was Add or sign in a machine, a button the page no longer has): `SetupLine`, so `ErrNotSignedIn`, `ErrSignInRefused` and `login`'s output, and `login`'s help.

## 0.98.0

### Changed
- kit: `live()` holds its stream only while the page is visible and shown. proj's split page now posts `{type: "kit.shown", shown}` to each tab's frame when it loads and when the selection changes, and `live()` takes it from its parent window only: an unselected split tab takes the hidden-tab path (closes its stream, checks in once a minute, reopens from its cursor when selected), so split tabs no longer use up the browser's six connections to a tool. A page never told counts as shown. `LiveOptions` types the injectable `document` and `window`.

## 0.97.0

### Added
- kit: `rowMenu` items may be links, separators or disabled: an item with `href` is an `<a role="menuitem">` styled like the buttons (keeping `data-action` and `data-walk`; `run` is optional and runs once the menu closes), `{ separator: true }` is an `<hr role="separator">`, and a `disabled` button reads muted and never runs. `kit.d.ts` types `RowMenuItem` as the union `RowMenuButton | RowMenuLink | RowMenuSeparator`.
- kit: `rowMenu({ open: true })` draws the menu already open, as the one open menu on the page (closing any other, with outside press and Esc wired), without scrolling it into view or taking focus, so a caller that redraws its rows keeps an open menu open; `onMenu` hears only its closing. `buttonClass` replaces `kit-row-more` on the ⋯ button (for example `kit-ctl` for a header's bordered look).

## 0.96.0

### Added
- pageserve: `PageURL(tool, url)`, the address a tool hands out for a page of its loopback server (the URL `OnStart` and `Ready` get, or one under it): with `PAGE_PUBLIC_DOMAIN` set, the tool's public origin with the URL's path and query, token and all; unset, the URL unchanged. Run's entry URL is built with it. A tool keeps the loopback URL for its own calls on the machine.

## 0.95.0

### Added
- kit: `rowMenu({ label, items, onMenu })` in frontpage.js, moved from diazo's front page: a row's ⋯ button (`aria-label` the label, `aria-haspopup="menu"`, `aria-expanded`) and its `role="menu"` pop-out, hidden until pressed. Items are `{ label, run, danger?, action?, walk? }`, each a `role="menuitem"` button; `action` and `walk` become `data-action` and `data-walk`, and a `danger` one reads in `--kit-danger`. A press on an item closes the menu, then runs it; a press outside or Esc closes it, and one menu is open on the page at a time. Styled by `kit-row-menu`, `kit-row-more` and `kit-row-pop`.

## 0.94.0

### Added
- kit: `sheet()` takes `canDismiss`, asked before Esc or a backdrop click closes the sheet; when it returns false the sheet stays open (a draft to keep). `close()`, and so every button that calls it, still always closes. A sheet without it closes as before.
- kit: a sheet with actions ends its button row with an error spot, an empty `<p class="kit-sheet-error" role="alert">`, and the handle gains `error(msg)`: a message shows it in 12px mono danger text beside the buttons, an empty or missing one clears it. Empty it adds no height, and a one-line message doesn't change the sheet's height. `buttons()` is unchanged for other callers.

## 0.93.0

### Changed
- **Breaking:** login: `login` no longer signs a machine in. The device-code sign-in is gone (`auth.Client.Login`, `auth.Client.LoginWait`, the `pending` file, the `/machine/start` and `/machine/poll` calls, `Client.Sleep`, and `login`'s `--name` and `--wait` flags). `login` now prints `This machine isn't signed in to subaud.tools. Get your setup line at https://subaud.tools/account/ (Add or sign in a machine) and paste it in a terminal on this machine.` and exits 1, or, on a machine that keeps a token, says it is signed in and how to sign it in again (exit 0); any argument is a usage error (exit 2). The setup line from the account page is the one way to sign a machine in.
- auth: `ErrNotSignedIn` and `ErrSignInRefused` say the same (refused: `subaud.tools refused this machine's sign-in.` then the same pointer), exported as `auth.SetupLine`; `update` on a gated tool returns them as they are instead of naming `<tool> login`. `logout` and `Link` don't change. New: `auth.Client.SignedIn`.

## 0.92.0

### Changed
- kit: after a successful Sign in again, the pill reads `Opened a signed-in tab.` and the page checks `GET /api/poll` once a second for up to a minute; the new tab's sign-in sets the cookie for the whole browser. On the first answer that isn't 401 (localweb checks the token before routing, so a tool without `/api/poll` answers 404 once signed in) the page calls `window.close()`, and reloads when it is still open a moment later (the browser refused, or it is inside a frame). After a minute of 401s or network errors the line reads `Opened a signed-in tab. You can close this one.` A failed press shows its failure line and checks nothing. `bar`'s `signIn` option swaps the fetch, timer, close and reload it uses (tests).

## 0.91.0

### Added
- localweb: `POST /signin` opens a signed-in tab of a signed-out page. It needs the page's own Origin, takes the page's path, and calls `Config.Open` (the system opener when nil) with that page and `t=<token>`; the token never appears in a response or a cookie. It refuses a page off this host (including encoded `//` and backslashes), under `/api/`, or `/signin` itself. pageserve passes `Options.Open`, else the tool's `Commands.Open`, else the system opener.
- kit: a 401 (`setLive('stale')` with no text) now shows `signed out` with a Sign in again button, whatever the tool's staleText; after the press it says a signed-in tab opened. Since the token is kept across restarts, a 401 means the page's sign-in no longer matches, not that the server restarted. live() still reports `stale` on a 401; the newer-build notice (`setLive('stale', text)`) is unchanged.

### Fixed
- localweb: the `?t=` sign-in redirect can no longer point at another host when the path starts with an encoded slash or backslash.

## 0.90.0

### Changed
- guide: the last walk (galley's) ends by naming what comes next, the subaud guide at subaud.tools/guide/ starting with Working this way, and the getting-started skill's closing line says the same; each tool's Guide button is mentioned for later.

## 0.89.0

### Changed
- login: when its output is a terminal, `login` signs in in one run, as `--wait` does: it prints `Go to <url> and type <CODE>`, then `Waiting for you to allow this machine…`, and saves the token once the machine is allowed. When the output is not a terminal (an agent's shell) it keeps the two short runs and their exact lines. `--wait` still forces waiting. The waiting run's denied and expired errors say what to do, and it reuses a pending sign-in that carries its code (as install.sh now saves it).
- update: an ungated build refused by its site (HTTP 403 or 404) says only what to do: install it again with the site's `install.sh`, which signs the machine in if it needs to. The account-page pointer is gone.
- guide: the using-the-tools skill names the Guide button (the control a person sees) instead of the Guide tab, and offers a tool's walk ("Show me around ‹tool›.") for the tools in `WalkTools` when introducing one the user hasn't met.
- README: documents the guide package (tool sections, the Guide tab, the walks, the two family skills, the lessons) and links to subaud.tools/start for a person's first walk.

## 0.88.0

### Added
- skills: `InstallFiles` and `RefreshFiles` install and refresh a skill made of several files (a map of file name to body that must hold `SKILL.md`; every other name is one plain file name). The directory is the tool's when its `SKILL.md` is, as before; each extra file is written as `SKILL.md` is (through the skill directory's root, never through a symlink, to an O_EXCL temp file renamed into place, keeping an existing file's mode), and before `SKILL.md`. Refresh rewrites each file that differs or is missing and returns each path; it never creates an uninstalled skill, skips another skill's directory, and deletes nothing. `Install` and `Refresh` now call them with `SKILL.md` alone.
- pageserve: `Commands.SkillFiles`, set instead of `Skill` when the skill has more than one file; the channel's refresh and `skills install` use it when set, so a refresh no longer leaves an old `feature.md` beside a new `SKILL.md`. `Skill` is unchanged for single-file tools.

## 0.87.0

### Changed
- localweb/page: a stage still to come draws outlined with no fill, its border `color-mix(in srgb, var(--kit-muted) 70%, var(--kit-card))`, 3.20:1 against `--kit-card` in light and 3.71:1 in dark (the `--kit-line` border it had was 1.26:1). Done and current stages are unchanged.
- localweb/page: `StageValue` gains `other`, a current stage whose move is someone else's; `stagePill` adds the class `other`, and `.kit-stage.now.other` draws outlined in `--kit-signal` on a 12% signal tint with signal text, and its `live` dot in signal, so it no longer reads as the filled stage that is the reader's move. A tool that doesn't set it draws as before.

## 0.86.0

### Changed
- guide: each walk opens on an intro card, an `## intro` block in its `guide/walks/<tool>.md` with `title:` and `text:` (the words approved with PLAN6): what the tool is for and what the learner will do in it. `Walk` gains `Intro` (`WalkIntro{Tool, Title, Text}`), and the loader refuses a walk with no intro card, an intro with no title or text or with something to type, and an intro after a step.
- localweb/page: a spotlight body `{"intro": {tool, title, text}}` draws a walk's intro card, built like the end card: centred, no ring, the tool, the title, the text and one filled button, Start, which clears it and posts `{type: "kit:walk-start", tool}` to `window.parent`. proj's split page shows it when a walk begins while the agent prepares step 1; Start shows step 1.
- guide: diazo's and galley's end cards close on how to start each yourself, by asking your agent: "To plan your own change, tell your agent: "Start a new planning session in diazo for ‹your idea›."" and "To work on any document with your agent, tell it: "Edit ‹file› in galley."". The loader takes them as they are: a quoted request to the agent is not a command to type.
- guide: the getting-started skill says each walk opens on its intro card and that `proj guide start` and `show` print step 1 while it shows, so the agent prepares step 1 while the learner reads.

## 0.85.0

### Changed
- guide: galley's walk is four clicks: step 4 lights Share (`share`), at the bottom of the document beside the time it was approved, once the approval is saved; the step ends when the menu opens, so nothing is downloaded or copied. Its end card gains "Share hands the approved document to a reader, as a page or as Markdown."
- guide: diazo's steps 4 and 5 tell the agent exactly what diazo accepts: the spec's sections after Goal end "Rests on: DCSN1" and are printed citing the tone decision, the plan's one task opens with "**Serves:** DCSN1" and is printed serving it, and neither cites the direction (DIRN), which diazo refuses as not a decision.
- localweb/page: a step whose control is a text box is also done when another `data-walk` control in the box's form is pressed, and `kit:spotlight-done` then carries `also` with that control's hook. diazo's "This is the direction" under the reply box sends the words typed and settles the direction in one press, which is no submit, so the walk stayed on the reply step; proj now counts it and passes over the direction step.

## 0.84.0

### Changed
- guide: the getting-started walk is three walks, one per tool, in `guide/walks/proj.md`, `diazo.md` and `galley.md` (replacing `walk.md`), with the words approved in review. proj's walk is six clicks on the split page and proj's own page (`split`, `proj-tab`, `sessions-tab`, `open-ghostty`, `folders-tab`, `saved-tab`); diazo's is five, galley's three. Each step has two notes: `prepare:`, what the agent is getting ready and what the learner will do next ("Nothing to prepare." for none), and the note once the control is there, its first line what to press and the rest what is happening. Each walk ends on an end card: `learned:` lines, `next:` and `next_tool:` (diazo after proj, galley after diazo, none after galley). The loader refuses a step with no prepare line or no explanation, a step of another tool, a walk with no end card and a next_tool that isn't another walk.
- guide: `guide.Walks()` (proj, diazo, galley) and `guide.WalkFor(tool)` replace `guide.Walk()`; `Walk{Tool, Steps, End}`, `WalkStep` gains `Press` and `Prepare` (its hook field is `Target`, still `walk` in JSON, and N and Of count within its walk), and `EndCard{Tool, Learned, Next, NextTool}`.
- guide: the getting-started skill runs all three walks on "Get me started with subaud." (`proj guide start`) and one on "Show me around ‹tool›." (`proj guide start ‹tool›`), and lists each walk's steps and end card.
- localweb/page: the spotlight shows a step's preparing line, with no ring, while its control isn't on the page, then switches to the title and note and rings the control when it appears. A note taller than about 40% of the window scrolls inside itself; the placement still keeps it off the control and the page's text.
- localweb/page: a spotlight body `{"end": {tool, learned, next, next_tool}}` draws a walk's end card in the middle of the window with no ring: "You learned", the lines, what is next and one button, "Go on to ‹next_tool›" or Done, which posts `{type: "kit:walk-next", tool, next_tool}` to `window.parent`.
- localweb/page: when every place for a step's note covers some words, the note covers what is around the page (a header's labels) before the words around its control (the take above a reply box, the spec above Approve), and words a scroller or an overflow-hidden box clips out of sight no longer count as under it. Before, it took the least text by area, which put the longer notes over a line of the take or the middle of the spec the step asks the learner to read.
- guide, localweb/page: a step may carry `ready: ‹data-walk hook›`, an element on the page once the step is ready though its control appears only after the learner acts. While neither is there the spotlight shows the preparing line; once the ready element is, it shows the title and note, with no ring or ok button and placed as the preparing line is; the ring lands when the control appears. galley's first step has `ready: select-passage` (its editor), so the note asks for a selection once the README is on screen instead of staying on "Your agent is writing the README…" until Add instruction appears, which needs the selection. `WalkStep` gains `Ready` (`ready` in JSON), and the loader refuses a ready that isn't a hook.
- pageserve: `POST /api/kit/spotlight` carries a step's `press`, `prepare` and `ready`, and takes an end card (`{"end": …}`, needing learned and next) as well as a step.

## 0.83.0

### Changed
- guide: the walk is nine clicks: galley ends at Revise, then Approve (History hides Approve, so reading what changed is the Guide's). Step 2's note names what is there, a box and Send. Step 4's Choose sends the choice (diazo makes the walk's press the whole step). The agent lines name the practice plan's folder and the practice README, the two paths `proj guide start` prints, never the scratch place itself: diazo keeps its own README.md in a plan's folder. Step 9 waits for the agent's answer to the round before Approve lights.
- guide: the getting-started skill keeps the terminal to one short line per step and names the two paths `proj guide start` prints.
- localweb/page: the spotlight's note never covers what the learner reads or selects. It goes beside the control on a side with no text (right, left, below, above), else in the window's margin at the control's height, else in a corner; the waiting note takes the corner with the least text under it, not the middle of the page.
- localweb/page: the lit control carries `data-walk-lit` while its step shows and through the click that ends it, so a tool can make the walk's press do the whole step.
- splitpage: `Tabs.Open` moves a tab showing a server's front page to a page of the same server in place (one tab per tool), as a tool's front-page browser tab is moved to a page; a reload of the split page brings it back on that page.

## 0.82.0

### Added
- guide: `walk.md` and `guide.Walk()`, the getting-started walk as ten clicks on the real pages (proj `split`; diazo `reply`, `direction`, `choose`, `approve-spec`, `approve-plan`; galley `add-instruction`, `revise`, `history`, `approve`). Each `WalkStep` names its tool, the control's `data-walk` hook, a two-line note (what to press, why), the control in words and what the agent does first. No step names a tool event: the learner's click moves the walk on, and the loader refuses an `advance:` line. The loader refuses an unknown tool, a bad hook, a note over two lines, anything in a note for the learner to type, and a placeholder. A step's JSON is the spotlight body.
- localweb/page: `spotlight.js`, `spotlight(step)` and `clearSpotlight()`: the tour's ring on `[data-walk=…]` with the note and "n of N" beside it, following the page on scroll, resize and layout changes, never blocking it. The learner's click is the signal: a click on the control (for a text box or form, its form's submit; for a step with `ok`, the note's ok button) clears it and posts `{type: "kit:spotlight-done", n, tool, walk}` to `window.parent`, in the capture phase so the tool's own handler still runs. While the control isn't on the page the note sits in the middle with "Your agent is getting this ready…", and a MutationObserver rings the control the moment it appears. `live()` draws every `spotlight` event itself (they never reach `onEvent`), and when its stream first opens draws the step the serve holds (`resumeSpotlight`; `spotlight: false` turns it off), so every kit page gets it with no tool code. The tab a step names as `forward` focuses its window and posts `{type: "kit.forward", tool}` to its parent frame.
- pageserve: `POST /api/kit/spotlight` (token header only) takes a step's JSON and sends it to the page's open tabs as a `spotlight` event, naming the tab showing its `page` (else the front-page tab, moved there) as `forward`, and answers `{"forward": tab}`; an empty body clears it (the event's data is `{}`). `GET /api/kit/spotlight` answers the step shown now, or 204.
- record: `ClearLessons()` forgets every finished lesson and keeps the tools used and features reached.

### Changed
- guide: the getting-started-with-subaud skill runs the walk: `proj guide start`, then `proj guide show`, which names the current step and its agent line, and that step's agent work; the agent never watches a tool's events to move the walk, since the learner's click does; back, skip and stop run `proj guide back`, `skip` and `stop`. The learner never types anything. The lessons are gone from the skill, and using-the-tools no longer offers lessons (the lesson files stay for proj until it drops the lesson tab).

### Fixed
- guide: lessons 2 to 6 start by checking that `~/subaud/practice` exists, and say so when it doesn't.
- guide: when the learner presses the recap's start lesson N button, it sends "Lesson M is done. Start lesson N of the getting-started walk.", and the agent runs `proj guide done --lesson M`, then `proj guide start --lesson N`.

## 0.81.0

### Removed (breaking)
- pageserve: the channel's long poll. `Spec.Stream` is gone: every channel loop (`<tool> channel` under pi, `<tool> watch` under Claude Code) posts presence, holds serve's `GET /api/events` open and claims with `POST /api/agent/claim` when it connects and on every `deliver` event; it never calls `GET /api/agent/wait`. `Spec.Wake` reads the claim's 200 body. A tool drops `Stream: true` from its spec and can delete its wait route. `Channel.Poll` no longer does anything; it stays so a caller that sets it still builds.
- conformance: `Server.Delivery` is gone. The `delivers` rule runs for every `Server` with `Channel` set, and fails, naming `Server.Send`, when `Send` isn't set.

### Added
- pageserve: `WaitOne(ctx, c, Wait{Session, Harness, Label, Root, Deadline})`, one Send for a tool's `wait` command (a session with no channel): it posts presence and keeps it fresh, listens on `/api/events`, claims on connect and on each `deliver`, and returns the first claimed body. At `Deadline` it returns `ErrNothingSent`; any other failure, a stream that ends included, it returns as it is.

## 0.80.1

### Fixed
- guide: lesson 2's servers step has the agent run `proj servers --json` (proj 0.36.0 and later) instead of asking the learner to read the servers tab out.

## 0.80.0

### Added
- guide: the getting-started walk has an intro, `guide/intro.md`, shown before lesson 1: what subaud.tools are, why you're here, what you'll make, how it works and the six lessons. `guide.Intro()` returns its title and markdown body. The loader refuses an intro with no title, a `<word>` placeholder outside code, a line telling the user to type a family command, or a lesson listed by number whose title doesn't match that core lesson's.
- guide: the getting-started skill says that when the walk starts at lesson 1 the lesson tab shows the intro first; the agent points to it in one line and waits for the learner to press Start.
- guide: the getting-started skill runs `proj guide start --lesson N` when the learner sends "Start lesson N of the getting-started walk." from a recap's start lesson N button.

### Fixed
- guide: lesson 2's add-the-project step opens proj's page as a tab first if it isn't open (the same `proj window` line as step 1), so the step works when step 1's tab was closed or never opened.

## 0.79.2

### Fixed
- guide: lesson 2's add-the-project step says where to do it: open the proj tab, then its folders tab, type `~/subaud` under add a root and press add root, then send the ask, which now says it's done.
- guide: the getting-started skill starts the walk at lesson 1 when the practice repo `~/subaud/practice` doesn't exist, rather than resuming at a later lesson that needs it.

## 0.79.1

### Fixed
- guide: lesson 2 works as written. proj treats a folder added on its page as a folder of projects, so the practice repo now lives at `~/subaud/practice`: lesson 1 makes it there, lesson 2 adds `~/subaud` and opens `practice/try`, and lesson 4 opens `practice/later`. Lesson 2's `proj window` line names the `--socket` and `--pane` it needs.

## 0.79.0

### Added
- pageserve: `Where.Session` (`tmux_session`), the tmux session a pane belongs to. When it is set, `TerminalOf` and `TerminalGo` pass `proj terminal --session`, so proj (0.34.0 and later) opens that session's main pane when the pane id is gone or now belongs to another session.

## 0.78.0

### Added
- localweb/page: `guideAsks(el, o)` draws what an empty front page says: the page tool's one-line summary from the guide, its asks each with Copy (the Guide's ask rows), and More in the Guide, which opens `openGuide()`. It loads the same `/api/kit/guide` as the Guide, and leaves `el` as it was (resolving `false`) when the guide has no section for the tool or doesn't load. PAGE-STANDARD.md: an empty front page shows its tool's asks.

### Changed
- guide: the getting-started walk is a tutorial, not a quiz. The loader refuses a `**Choose:**` list, `Step` has no choices, and every lesson's choose step is gone, its point folded into the step after it. The core walk is six lessons going through proj, diazo and galley: lesson 3 is now Plan with diazo (the start's rounds, the understanding, decisions, a principle from a note, reversing a call, the spec, dropping a task) and lesson 5 Write with galley (instructions on a passage and the whole document, a hand edit, Chat, Revise, History, Approve, Share). Lesson 2 is now Your sessions with proj (proj's page and its tabs, a project and its session, Chrome or Ghostty, the servers, saving a layout and restoring a session, scratch and creel), lesson 4 Build and finish with diazo (the Build view, a step only you can do, sign-off, the wrap-up, sharing the record, picking a plan up in a new session) and lesson 6 diazo and galley together (the spec reviewed in galley as a diazo step, approved there, shown on diazo's page as edited after approval with its diff). Every lesson from 2 on keeps the tool's real page open beside the terminal and goes back and forth on purpose, and the getting-started skill says so. Sessions talk and Find waste with muda, still offered, are lessons 7 and 8.

## 0.77.0

### Added
- pageserve: stream-and-claim delivery, opt-in. With `Spec.Stream` set, the channel loop (`<tool> channel` under pi, `<tool> watch` under Claude Code) stops long-polling `GET /api/agent/wait`: it keeps posting presence, holds serve's `GET /api/events` open with its token, and calls `POST /api/agent/claim` (`{session, root}`) once each time the stream opens and on every `deliver` event, claiming again until serve answers 204, and pushes each claimed Send through `Push` as the long poll did. An idle channel asks serve nothing but presence. A dropped stream or a new serve goes through the loop's existing retry, and the claim on connect brings anything sent meanwhile. `Client.Listen` reads the stream; it gives up a stream quiet past serve's heartbeats.
- pageserve: `Delivery`, serve's half, wired with the tool's own `Claim` and `Covered`: `ServeClaim` is the claim route (the tool's claim body with 200, or 204), `Touch`/`Present`/`Sessions` keep presence in memory with a TTL (`DefaultPresenceTTL`, 90s), a session's covered scopes are found once and kept until it lapses or `Forget`, `Deliver` emits `deliver` (the tool calls it when it records a Send or takes a delivery back) and closes `Wake` (for a tool's kept long poll), and one timer, set to the next presence lapse, emits `deliver` so a gone owner's project can be taken over, and once more a TTL later for a takeover the store still held at the lapse. Nothing ticks per session. `Take` is one claim, for a tool's own route.
- conformance: the `delivers` rule, for a `Server` with `Delivery` and a `Send` hook: two `<tool> watch` sessions on a fresh serve; three Sends queued before they connect all arrive, a Send reaches exactly one, after the session that took it is killed the next reaches the other within `PresenceTTL` and 5s, and a Send recorded as serve restarts arrives. `Folder` makes the project folder.

Nothing changes for a tool that doesn't set `Spec.Stream` or `Server.Delivery`.

## 0.76.3

### Changed
- localweb: the sign-in cookie lasts a year (`Max-Age`), so a page's sign-in survives quitting the browser and a bookmarked page works after a restart. It stays `HttpOnly`, `SameSite=Strict`, per port, on 127.0.0.1 only.

## 0.76.2

### Fixed
- guide: the two family skills load in pi. Their descriptions held ": " in an unquoted YAML value, so the front matter didn't parse and pi dropped both skills; a description is now written as a quoted string, and a test checks every front-matter value. `using-the-tools`' description now names the tools rather than the template text that was meant to list them.

## 0.76.1

### Fixed
- guide: lesson 1 no longer assumes kempt set up the machine. A suite installed through each tool's install line has no kempt.toml, so `kempt plan` and `kempt outdated` failed there; the lesson now asks each tool for its version, and updates through each tool's `update` (or `kempt update` where kempt manages the machine).

## 0.76.0

### Added
- record: the shared record of what this user has done across the family, one JSON file at `StateDir("subaud")/record.json`: lessons finished, tools used and named features reached, each with the date it first happened. `MarkLesson`, `MarkTool`, `MarkFeature` and `Read` (a missing file reads as empty); `Record.HasLesson`, `HasTool`, `HasFeature`. A mark holds an exclusive lock on `record.json.lock` around its read-modify-write and writes by rename, so two tools marking at once both land. Local only, nothing sent.
- guide: the family guide's text, embedded: one section per tool (`guide/tools/<name>.md`, front matter for its name, summary, `weight: core|light` and its asks; body sections When to reach for it, When to skip it, Where it sits, Pointers), how the tools fit together (`guide/fit.md`) and the walk's lessons (`guide/lessons/<n>-<topic>.md`, a title, a Goal and steps in learning-with-court's lesson shape, with an optional `**Choose:**` list). `Tools()`, `Lesson(n)`, `LessonNumbers()`, `Fit()` and `Named(text)`. Loading refuses a tool file missing a part (a core tool without Pointers too), a lesson step without its sentence, ask or Claude runs line, and any line that tells the user to type a family command. Placeholders are written ‹like this› (a markdown parser takes `<word>` for raw HTML), and loading refuses one written `<like this>` outside code. Full sections for diazo, galley, muda, proj, scratch, creel, muster and kempt, short entries for casebook, sift and cull; the four core lessons (what you have, sessions and windows, plan a change on diazo's page, review writing in galley) and two offered ones, each with an `**Offered when:**` line (sessions talk, find waste with muda).
- guide: `Skills()` renders the two family skills from the guide content, one template each (`guide/templates/*.md.tmpl`): `using-the-tools`, the agent's map (which tool a request calls for, how they hand off, introducing one tool at a time from the shared record, and when to offer the two later lessons), and `getting-started-with-subaud`, how to run the walk with `proj guide start`, `proj guide result` and `proj guide done`. Both say `owner: family`.
- skills: a family skill (front matter `owner: family`) is written by any tool, and replaces an existing copy only when that copy is family-owned too; `Install` and `Refresh` both keep the rule. `FamilyOwned(b)` reports it.
- pageserve: `<tool> skills install` installs the two family skills beside the tool's own.
- localweb/page: Guide on every page. `bar` has a Guide button left of the theme control (`BarHandle.guideControl`) that opens `openGuide()`: the family guide in a wide sheet, on the tool the page is (its summary, when to reach for it, when to skip it, and its asks each with Copy; where it sits and pointers behind More; its public guide page where one exists). Down the side, the installed tools (core first, the rest folded under Also installed), How they fit together and one link to subaud.tools. At 640px wide or less the side sits above. `guideView(data, o)` draws it; `/_kit/guide/` shows it as a page (`guidePage`).
- localweb/page: Show me around, lifted from casebook's first-run walkthrough. `tour(steps, o)` registers the page's tour and returns `{ start, startOnce, seen, steps }`: an overlay that takes every click and key outlines one control at a time with a note beside it (`placeNote`), → or next goes on, Esc or skip ends it, a step whose control doesn't appear (or whose `before()` says false) is skipped, and done or skipped it is marked seen under `o.seenKey` (default `kit.tour`). `registeredTour()`; the Guide offers Show me around on the page's own section when the page registered one.
- pageserve: every serve answers `GET /api/kit/guide` with the Guide's data (`guide.Data`): the tool it serves and every family tool whose command is on PATH.
- guide: `Data(tool, installed)` and `GuideData`, what the Guide draws, with each tool's public guide page where one exists.
- setupbundle: `Build` adds the family skills to every bundle at `files/skills/<name>/SKILL.md` (`FamilySkillPath`), and refuses a tool file at one of those paths. It adds no managed-file entries to setup.toml: kempt refuses two releases declaring the same managed file.

## 0.75.0

### Added
- localweb/page: `indexSection` takes `action`, a node drawn on the right of the section's name in one heading row (`div.kit-index-head`, name left, action right, on one line; a long name wraps rather than push the action out of a narrow column). The name is the same link or plain label as before. A section without an action is drawn exactly as before.
- The kit demo's left column has an Artifacts section with a **+ Add** action.

## 0.74.0

### Added
- localweb/page: `frame()` returns `foot(node | null)`, the one call that places a page's send bar. It puts `node` (a `sendBar`) in a `kit-sendfoot` made the centre column's last child, so call it after drawing the centre; a redraw that empties the centre takes it out, and the next call puts it back last. `foot(null)` takes it away. `sendBar` itself is unchanged.
- localweb/page: `.kit-sendfoot` locks the bar to the centre's bottom edge. While the centre holds one, it lays out as a column with no bottom padding. The bar is a solid band (`--kit-panel`, a line above) the column's full width. It sits on the bottom edge of a short page too, and stays at `bottom: 0` while a long page scrolls above it, so it is flush whatever bottom padding a tool sets and nothing is under it at the end. Inside it the bar loses its card look and is at most 880px wide, centred; at 640px wide or less its padding is 12px. The band cancels the kit's 24px side padding, so a page keeps that side padding for the band to span the column.
- localweb/page: while a footer is placed, the centre's other children keep a block's full width, so a centred wrapper (`max-width`, `margin: 0 auto`) does not shrink. The rule has no weight, so a width a tool gives a child wins.
- localweb/page: while a footer is placed, the last block's bottom margin becomes the 16px gap above the band, and sibling margins in the centre stop collapsing.
- The kit demo has `?view=sendshort` and `?view=sendlong`, and `?view=parts` places its bar with `foot`.
- PAGE-STANDARD.md: the Drafts row says the bar sits locked to the middle column's foot, placed with `frame`'s `foot`.

## 0.73.0

### Added
- localweb/page: `nextLine` takes `done`, the words for what the answer did (`Sent` unless given), so a page whose answers wait as drafts until Send can say so (cull: `Saved as a draft`). Pages that pass nothing are unchanged.

## 0.72.0

### Added
- localweb/page: `renderMarkdown(src, {headingIds})` and `slug(text)` (`prose.js`, from diazo's `prose.ts`): GitHub-flavoured markdown as HTML that is safe to set as innerHTML. Raw HTML comes out as text. A link goes only to http(s) or a `#fragment`. A mermaid fence is left as `<pre class="mermaid">`. `## `/`### ` headings get ids from their text unless `headingIds` is false, and a leading header block is not drawn. `.kit-prose` styles a rendered document.
- localweb/page: `marked` 18.1.1 is vendored as `/_kit/vendor/marked.esm.js`, with its licence beside it as `vendor/LICENSE.marked`, since the kit is loaded from `/_kit/` and not bundled. A test checks that the vendored file's header names 18.1.1, the version diazo's `web/package.json` names today; it does not read diazo's file. A kit module may now import `./vendor/<name>.esm.js` as well as `./<module>.js`.
- localweb/page: `decisionCard(o)`, `optionBlock(o)`, `evidenceList(entries, {source})` and `callRow(o)` (`decision.js`, from diazo's `card.ts`). The card has, in order: a header and its question; the problem with an example; options side by side, each with what it also needs and what it includes (folded); a bar under them; a **Since then** list of dated lines; the recommendation and why; what happens next; the agent's calls with Reverse; and the evidence, folded with its count. Card text that is a string is markdown, and a Node is drawn as it is. The caller passes every pill, note and press: the parts know no tool's states. `readOnly` leaves out every control. An entry's `url` links only to http(s) or a `#fragment`. A lone `callRow` (a call's own card) has no rule at its left, and takes its evidence between the facts and its buttons.
- localweb/page: `recordPage(o)`, `recordCard(el, o)`, `readOnly(el, more)`, `linkIds(root, known, link)`, `idPieces(text, known)`, `searchHits(entries, q)` and `embeddedData(id)` (`record.js`, from diazo's `record.ts`). A Record shows every card of a piece of work read-only on one page. A band holds the tabs with their counts and a search over every tab, with the index on the left, the tabs in the centre and the thread on the right. Each card's thread sits under it, ids in its text link between cards, and a link to a card opens its tab. The caller may draw the band, the index and the thread, decide with `route` whether a hashchange is the page's to follow, and write the address itself with `go`. `embeddedData` reads back the data a record file carries, and the file itself for a Download.
- localweb/page/build: `record-bundle.mjs` (`recordBundle({entry, css, outdir})`, from diazo's `build-record.mjs`). It bundles a tool's record entry with the kit inlined, not loaded from `/_kit/`, and puts its stylesheet after the kit's. A tool can then write one HTML file that opens from disk. Copy it as `eslint.base.mjs` and `probe.mjs` are copied. esbuild is the tool's own devDependency.
- The kit demo has `?view=decision` (a decided card with a Since then list and two calls, one reversed) and `?view=record` (a Record of the demo's cards). A test builds the demo's record file with `record-bundle.mjs` and opens it from disk in headless Chrome.

## 0.71.0

### Added
- splitpage: either side of the split can be closed, so the other fills the window. The divider has two arrows: ◀ closes the terminal, ▶ the tabs. A drag let go within 120px of an edge closes the side next to that edge. The closed side leaves a 28 × 64px handle in the accent color at the window's edge, inside the window, that opens the split at the width it had. Only one side closes at a time. A closed side lasts for the browser tab (`sessionStorage`: a reload keeps it, a new window opens split), and the divider's width is kept per page address (`localStorage`).
- splitpage: a closed side comes back by itself: text typed from a tab opened with `types` (lwc's Send to Claude) opens the terminal, then types as before; a tab opened in front opens the tabs, and so does any tab when there were none. Closing the last tab closes the tabs.
- splitpage: at 640px wide or less the page has no divider: a **Terminal | Pages** switch shows one side at a time, full width, entering and leaving as the window changes. A new window opens on Pages when there is a tab, else on Terminal. Typed text switches to Terminal, a tab opened in front (or the first tab) switches to Pages, and a tab opened behind puts a dot on Pages until Pages shows. Narrow never changes the wide layout's closed side or width. The page now says `width=device-width`, so a phone lays it out at its own width.

### Changed
- splitpage: while the terminal is closed (or Pages shows), the page neither fits the terminal nor sends a resize, so the program keeps its size and output; as the terminal shows again it is fitted and its real size is sent once. `window.splitPage`, its `fit` and `#term` keep their shape. Nothing changes in the Go API or the wire.

## 0.70.1

### Fixed
- splitpage builds for Windows again. Since 0.68.0 it imported pageserve, which is unix-only (`Setpgid`, `Flock`, `Kill`), to title a public tab from its tool's live entry, so any program importing splitpage failed to build for Windows. That lookup is now unix-only: on Windows a public tab opened with no title is named by its host (public addresses belong to hosted workspaces, which run on Linux). A test cross-builds splitpage for windows/amd64, so CI on Linux catches a unix-only import from now on. Nothing changes on Linux or macOS.

## 0.70.0

### Added
- splitpage: `OpenRequest.Behind` (`behind` on `POST /api/split/open`) opens a tab without showing it: the tab joins the bar and the tab that shows keeps showing, in one change, so the page never draws the new tab, not even for a moment. The new tab carries `Tab.New` (`new`) until it first shows (`Select`, a click on the page, or `Close` showing it as a neighbour), and the page marks it with a dot. An address already open is left as it is, and into a bar with nothing showing the tab shows. The client takes it as an option: `Open(base, token, session, address, title, splitpage.Behind())`. A caller that doesn't set it behaves as before.

## 0.69.0

### Added
- `PAGE_PUBLIC_HOME` (`localweb.PublicHomeEnv`): beside `PAGE_PUBLIC_DOMAIN`, it names the one tool whose public page is the bare domain, `https://<domain>`, so a hosted workspace's own address opens that tool. `localweb.PublicHome()` reads it; `PublicOrigin` gives that tool the bare domain and `PublicTool` maps the bare domain back to it, so pageserve's live entry advertises it there and splitpage accepts and titles a tab on it. Every other tool keeps `https://<tool>.<domain>`. With either setting unset nothing changes.

## 0.68.0

### Added
- Public page addresses on a hosted workspace, from one setting: with `PAGE_PUBLIC_DOMAIN` set (to the workspace's `<ws>.<domain>`), pageserve advertises a tool's page at `https://<tool>.<domain>`: the entry's `url` (token and all) and `base` are public, and a new `local` key keeps the loopback server, `http://127.0.0.1:<port>`, written whether the setting is set or not. `Entry.Loopback()` is the address callers on the machine use (`local`, or `base` on an older entry); the channel's `Client`, `Stop` and `conformance` call through it. `localweb.PublicDomain()`, `PublicOrigin(tool)` and `PublicTool(address)` read the setting.
- splitpage: with the setting set, a tab may hold `https://<tool>.<domain>` (one DNS label, no port) beside a loopback address; any other public address is refused. A public tab opened with no title is named from its tool's loopback server, found through the tool's live entry. The relay takes a public tab's messages from its own origin only.

With `PAGE_PUBLIC_DOMAIN` unset nothing changes.

## 0.67.0

### Fixed
- splitpage: the terminal socket opens over `wss:` on a page served over https, and `ws:` otherwise. It was always `ws:`, which a browser blocks on an https page as mixed content, so a split page behind https (a hosted workspace) never connected its terminal.

## 0.66.0

### Fixed
- `channelmcp`: a report whose event the tool doesn't know (one a newer harness added) is ignored without a log line, so pi no longer shows a `[channels] ... stderr` error on every turn in a tool built before the event existed. A malformed held, landed or activity report is still logged.

## 0.65.0

### Added
- page kit: `createKeys` takes `esc: [{label, close}]`, the page's Esc closers. On Esc, in a text field too, each `close()` is tried in order and the first that returns true takes the key; with none closing, Esc leaves the field as before. While a sheet or the `?` overlay is open, Esc stays the sheet's. The overlay lists each closer's label as an Esc row, in order, above the kit's own. A page passing no closers behaves as before.
- page kit: `createKeys` takes `search: fn`, binding `/` alone, without the list's j/k/↓/↑/o/↵/x keys. A page that also gives `list.focusSearch` gets a clash error.

## 0.64.0

### Added
- pageserve: `Servers()` lists every family page server on the machine (each tool's state folder with a `live/` folder, up or down), `Leftovers()` finds family serve, daemon and old owned `galley edit` processes no entry names, and `StartTool`, `StopTool`, `RestartTool` and `StopLeftover` act on them by tool name or pid.

## 0.63.0

### Added
- page kit: `thread`'s note takes `label`, the words on its button (default `Send note`), so a tool can say `Send`.

## 0.62.0

### Added
- page kit: `draftRow` (and each `draftList` row) has an Edit button before Delete. It focuses the words with the caret at the end; the row carries class `editing` while the box has the focus. Escape in the box puts back the words last saved, saves nothing and leaves the box. A tool picks it up by moving its tools-common pin.

## mermaidkit 0.3.0

### Fixed
- `check`: a diagram with a labelled node, a labelled edge or a state transition is no longer refused with "Object has no member 'addHook'". mermaid passes every label through DOMPurify, which has nothing to sanitize with outside a browser; when the bundle exports its DOMPurify (the shared entry does from tools-common 0.61.0) and it reports `isSupported` false, the Parser gives it pass-through methods. A bundle built from an older entry loads and checks as before.

## 0.61.0

### Added
- page kit: `threadMessage(m, attachments, render)` and `thread({..., render})` take an optional `render(m)` that draws a message's text; its body is `div.kit-thread-msg-text.kit-thread-msg-md`, laid out as normal blocks. With no renderer the thread draws plain text as before.
- `localweb/page/build/mermaid-entry.ts` also exports mermaid's DOMPurify, for `mermaidkit/check` 0.3.0. A tool picks it up by copying the entry again (its page-build step) and rebuilding its bundle.

## 0.60.0

### Changed
- page kit: the thread's message value for the person using the page is `from: 'user'` (was `'court'`), and its class is `kit-thread-msg user`. A tool that passes `'court'` must pass `'user'`. Comments and docs say "the user" instead of a personal name.

## 0.59.0

### Fixed
- `splitpage`: the tab bar no longer shows a vertical scrollbar at its right end when the system always shows scrollbars (macOS can), which pushed the reload button partly off the page. The tab list scrolls only sideways.

## 0.58.0

### Added
- `splitpage`: `Tabs.Replace(session, id, address)` moves a tab to a new address in place, keeping its id, title, pin, whether it types and whether it shows. It is the tool's call, not the page's: `Handler` doesn't serve it. lwc uses it when its lesson page comes back on a new port after Start it again, so the Lesson stays one tab. The page loads the new address in the tab's frame.
- `splitpage`: `window.splitPage.fit()` sizes the terminal to its panel again, for a tool's script that pads the terminal (lwc's first-run note makes room above it this way rather than covering its top rows).

## 0.57.0

### Changed
- `frame`: the thread stays where the reader left it. The toggle's remembered setting alone decides it, per tool and panel, and a setting already saved still applies.
- `narrowMode`'s `setCount`: a closed right strip shows its count at any width. The left strip's count stays narrow only.

### Removed
- Page kit, `bar`: Light / dark. `BarHandle.themeControl`, the bar's `theme` option and `initTheme`'s second argument go; take out what you pass. The page still follows the setting in Kempt.
- `frame`'s `setRightEmpty` and the per-card hold on a press. A tool that calls it drops the call when it bumps; its typecheck names it. `collapsible` keeps `folded` and `onPress`.

## 0.56.0

### Changed
- `shareMenu` (`localweb/page/assets/share.js`): the menu opens above its button when it would run past the window's foot and there is more room above, so a Share button in a bar at the foot of the window opens up. A button with room below opens down as before.

## 0.55.0

### Added
- `splitpage`: a tab may type into the terminal. `OpenRequest` and `Tab` gain `Types`; the page of a tab opened with it posts `{type: "send", text}` to the split page, and the text goes to the terminal as a paste with its control characters (ESC among them) and final line endings dropped, so it never runs by itself: the user presses Enter. The message counts only from that tab's frame and from its address's origin; any other window, origin or message is ignored. Any page at that origin can post as the tab, so a tool opens no untrusted page of that origin beside it. lwc's lesson panel uses it for Send to Claude.
- `splitpage`: `Config.Script` names a module in the tool's own assets, which the page loads once it has started, with `window.splitPage` (its terminal) already set. With no `Script`, nothing more loads. lwc's first-run note is such a script.

## 0.54.0

### Added
- `splitpage`: a link the terminal prints is clickable and opens in a browser tab of its own (xterm's web-links addon), so an outside site reaches the user from one click.
- `splitpage`: a tab opened with no title takes the title of its server's front page (a family tool's page is titled with the tool's name), read without the address's path or query; else its host and port.

### Changed
- `splitpage`: the tab bar is light and taller, and the tab that shows is white, bold and edged in blue. A tab's label and tooltip never show its address's query, so a tool's `?t=` token stays off the screen.

### Fixed
- `splitpage`: the reload button reloads a tab whose address has a `#` part (casebook's do); it puts a fresh frame in the tab's place instead of setting the same address again.

## 0.53.1

### Fixed
- `pageserve`: the channel no longer logs a report it can't post because no serve runs (`sift channel: report activity: sift serve isn't running`), as its loop already didn't. pi sends an activity report each time a session starts or stops working, so every session of a tool whose serve wasn't up printed it. Other failed posts are still logged, and the last activity still reaches serve once it starts.

## 0.53.0

### Fixed
- `pageserve`: the channel remembers the last `activity` report the harness sent and posts it again whenever its loop finds a new serve, and after a failed post once serve answers again, instead of dropping it. The harness re-sends activity only when it reconnects to the channel, which a serve restart doesn't cause, so a session working through a restart showed idle, then stalled. Other reports are unchanged.

## 0.52.1

### Fixed
- `splitpage`: a page opened with `take=1` in its address takes the terminal on its first connection only, then drops `take` from its address, so a reload or a window the browser restores no longer takes the session from another terminal (proj's own page did the same). `Config.Take`'s doc now says so.

## 0.52.0

### Added
- `splitpage`: the family's split page, lifted from lwc's workshop split view. One page holds the session's terminal (xterm.js over the tool's own websocket), a divider, and a bar of tabs, each one of our own `http://127.0.0.1:<port>` pages in a frame that stays loaded while hidden. `Page(Config)` is a tool's localweb `Assets`; `Tabs` holds each session's tabs and the one that shows, in memory, with `Handler()` serving `GET tabs`, `POST open`, `select` and `close`, and a `stream` of changes under `/api/split/`; `Open` is the client that opens a tab. Open refuses any address not on `127.0.0.1` and shows an address already open; a pinned tab can't be closed. `wire.go` is the terminal contract every backend keeps (binary bytes, a text resize, a replay first, close codes 4404, 4409 and 4410), with `wire.d.ts` generated by wiregen; it also requires each backend to refuse a websocket whose Origin is not its own host. A page takes its session from its own `?session=` and passes its query on to the socket, so one server can serve many sessions; with `Config.Take`, a page another view took offers Show it here, which reconnects with `take=1`. Tab frames allow `clipboard-write`. No tool uses it yet.

## 0.51.0

### Added
- `channelmcp.ReportActivity`: a harness reports whether its session is working (a turn or a background agent is running) as `{event: "activity", working: true|false}` over `notifications/channels/report`, and a Claude Code mod as `<tool> report activity working|idle`. Both reach `OnReport` and `ReportFunc` as the event `activity` with the token `ActivityWorking` or `ActivityIdle`; a malformed one is ignored and logged. held, landed and turn_ended are unchanged.
- The plugin mod reports `activity` once at session start and whenever the session starts or stops working: from `turn.start` to the main loop's `turn.complete`, and from each `agent.spawn` until that subagent's own `turn.complete`. A tool that ignores the event needs nothing.

### Fixed
- The plugin mod no longer runs `report turn-ended` when a subagent's run ends: only the main loop's `turn.complete` ends the turn.

## 0.50.0

### Added
- `narrowMode({ root, left, right })` in the page kit's frame: at 1080 wide or less a page that turns it on shows one thing at a time (the centre, or a side in its place, the other a strip), with a count slot on each strip. The fold and what is remembered of it are ignored and never written while narrow. Pages that don't turn it on are unchanged.

## 0.49.0

### Added
- `claudeplugin.Spec.Group`: an optional command group, so a tool's mod runs `<bin> <group> watch` and `<bin> <group> report`. A tool that sets none renders exactly as before.

## 0.48.0

### Added
- `needsPill({items, open})` returns `{el, set, close}`: the count of what needs the reader as a button. One item opens on a press, several open a menu naming each in the order given, none hides it. `set` with the same items leaves an open menu and its rows alone, so a live update takes nothing from under the pointer.
- `nextLine({left, next, open})`: the line after an answer, how many are left with a Next button naming the next, and no button at zero. It never moves the page.
- `arrive(el)`: shows `el` with its answer control on screen (the element marked `data-answer`, else a text box in it) and focuses a text box.

## 0.47.0

### Added
- `railTabs({tabs, open, name, onOpen})`: tabs with counts in the right column, one body shown at a time, inside the frame's thread column so its empty fold still folds the whole column. A press on a tab is remembered per tool; `setOpen(id)` shows a tab for the tool without changing what the reader chose. `setCount(id, n)` updates a count.
- `draftList({drafts, empty, onEdit, onDelete, onSelect, selected})` returns `{el, redraw}`: each draft's quoted item, its words edited in place (saved on blur or Enter), delete, and a press that tells the tool which item to show; with none, the tool's `empty` line. Mount `el` once and call `redraw` on live updates: a row keeps its box, focus, caret and unsaved words while its draft id is unchanged, and the tool's text never replaces words the reader hasn't saved.
- `remembered` (`get`, `set`, `remove`): the one guarded `localStorage` helper the frame and the tabs use, exported for a tool that remembers a reader's choice too.

## 0.46.0

### Added
- `pageserve.Show(where, url, events, page)` puts a page in the session's own Chrome window beside its terminal when it has one, and otherwise reuses or opens a tab, answering `window`, `reused` or `opened`; `TerminalOf`, `TerminalGo` and `Window` run `proj terminal` and `proj window` for a session's tmux location (`Where`). The channel sends `Identity.Where`; a tool's open call adds it with `Where.Into(body)`. Moved from diazo.
- `Options.OnStop(ctx)`: the tool's own shutdown, run after running requests have finished and before the entry is withdrawn, so a restart never overlaps a serve still writing. Requests and `OnStop` together are bounded at 4.5 s; past that `Run` logs it and exits.
- `Commands.SkillName` and `conformance.Server.SkillName`, for a skill not named after its tool (galley's `reviewing-a-document`).

### Changed
- `POST /api/stop` takes only the `X-Local-Token` header: a request carrying the token as a cookie alone is refused with 403, so a page served by the tool can't stop it. `conformance.Check` tests this.
- `localweb`'s `Wait` returns once running requests have finished, up to 2 s, rather than when the listener closes.

### Fixed
- The frame (`collapsible`, `frame`) draws where `localStorage` throws, such as a sandboxed mockup frame, and remembers nothing there.

## 0.45.1

### Fixed
- The thread column's fold toggle sits on the THREAD label's line at the column's right edge, as the index column's does, instead of on a row of its own above the label. The thread's title starts below it.

## 0.45.0

### Added
- The page kit's `shareMenu` takes a `ShareItem` with `heading: true`: a label over the items after it, styled as the kit's section labels, that is not a menuitem, cannot be pressed and is not in the tab order. A page without `kit.css` can set its colour with `--share-muted`.

## 0.44.0

### Added
- The page kit's front page and switcher parts, from diazo's: `keepElsewhere(bar, read)` keeps the bar's switcher current (one read at a time, the bar set only on a change), and `filterRow`, `statusPills` and `groupList` draw a front page's filters, status pills with counts and folding groups from plain values.
- `frame`'s `setRightEmpty(empty, card)`: the thread column folds to its strip when its card has no messages and opens on the first one. A fold Court makes holds on that card, in that tab, until the card changes; the card id must be unique across the tool.
- `pageserve.Commands.Around` wraps the channel's run, the channel command takes `--scope <dir>`, and `Spec.Scope` names the wait's root without gating the loop. After a torn poll the loop finds a new serve within moments, then looks once per `Retry`.

## 0.43.0

### Added
- `msgstate.Message`: a thread message as a server sends it to the kit's thread, for a page that keeps its messages anywhere.

## threadstore 0.1.0

### Added
- `threadstore`, a separate module on `sqlitedb`: threads, messages, drafts, Sends (batches) and deliveries under one delivery rule. A Send is delivered whole, a session can hold several, the owner belongs to the scope and a takeover moves the owner with its unanswered messages, and a reply settles all its messages or none. Every write has a form that joins the tool's own transaction. A tool takes `Migrations` by position into its own database's steps.

## 0.42.0

Every server gets the standard's server rules with no code of its own. See `PAGE-STANDARD.md`.

### Changed
- `pageserve.Run` keeps its token in `StateDir/token` (0600; a file others can read is replaced), watches its own binary and marks its entry stale when an install replaces it, keeps its tab list in `StateDir/tabs.json`, and puts `X-Tool-Build` (the version and a hash of the assets) on API responses.
- The channel calls `Client.Fresh` before each tool call; a tool stops calling it itself. Channels that find one stale serve at once replace it once.

### Removed
- Page kit, `bar`: Light / dark. `BarHandle.themeControl`, the bar's `theme` option and `initTheme`'s second argument go; take out what you pass. The page still follows the setting in Kempt.
- `pageserve.Options.Idle`, `Busy` and `Token`: a server never exits for being idle. On bumping, a tool removes them, and its own kept token, binary watch, tab setup and version header. A tool with its own `Options.Stream` (casebook) relays the `stale` event to its stream.

### Added
- `PAGE-STANDARD.md`: what a server and page must do, each rule naming the part that delivers it, and where each server stands.
- `pageserve/conformance`: `Check(t, Server)`, which a tool's tests run against its own serve.
- `Options.Tabs`, a callback handing a tool the tab list; the kit's `createApi` and `live` take `onNewBuild`, called once on a new build or a `stale` event.

## 0.41.0

### Added
- The page kit takes diazo's general page parts, so other tools can build diazo-shaped pages: `frame` and `collapsible` (three columns whose sides fold and are remembered per tool), `lineTip` and `wireTip` (the page's one pop-out), `indexRow`, `indexSection` and `attentionDot` (the left index), `thread` and `threadMessage` (a card's thread with its note box), `stageTrack`, `stagePill`, `workingLine` and `waitBadges` (the band), and `questionButton`, `QUESTIONS`, `createDrafts` and `sendBar` (drafts sent together). They take plain values and callbacks and know nothing of any one tool. Their classes are `kit-` classes in kit.css; the demo shows them at `?view=parts`.

## 0.40.0

### Added
- `hookconfig.Remove` removes only declared exact command-hook spellings under their event and matcher, preserving unrelated siblings and group fields. `Count` inspects those same identities without mutation for attributable duplicate-registration checks.
- `skills.OwnsWithMarkers` adds exact frontmatter string markers to the existing name ownership rule; `Owns` retains name-only behavior.

## 0.39.0

### Added
- The page kit's bar has `setSectionsShown(shown)`, which shows or hides its section buttons, so one bar can stay on screen across pages that have sections and pages that don't.

## 0.38.0

### Added
- `setupbundle.Source` and `BundleCommand` provide the shared build-only `setup-bundle --version X.Y.Z --out PATH` command. Producers supply canonical declaration bytes and a scoped filesystem; nil assets mean an intentionally empty bundle filesystem, not a fallback to local files.
- `skills.UserTargets()` returns portable default user skill destinations from the same harness table the direct installer uses, without reading HOME or environment overrides.

## 0.37.0

### Added
- `skills.Owns(name, body)` exposes the existing skill installer's ownership check so declarative setup can recognize a tool-installed skill without copying its frontmatter parser.

## 0.36.0

### Added
- `setupbundle`: a tool release's setup bundle, `<tool>_setup.tar.gz`, published beside its binaries. `Build(tool, version, manifest, files)` writes `setup.json` (`format: 1`, tool, version), `setup.toml` and each regular file of `files` under `files/`, with the same bytes for the same input; `Read` returns a `Bundle` (`Tool`, `Version`, `Manifest`, `Files`) and refuses another `setup.json` format, a symlink or other non-regular member, and any path outside `files/`. The root module remains stdlib-only.

## 0.35.0

### Changed
- The page kit's card header (`.kit-card-head`) is one line at a fixed 18 px, with or without a state pill: a `.kit-pill` in it is sized to the line, so moving between cards never shifts what is under the header. Nothing wraps; the key (`.kit-card-key`, pushed right) gives way first, then the crumb (`.kit-card-crumb`), each with an ellipsis. `card()` makes a string head its crumb. Headers that were about 13 px grow to 18 px.

## 0.34.0

### Added
- `sessiontheme`: shared window hues and persistent session shade slots, deterministic dark terminal palettes, pi 1.4 theme JSON rendering, and the typed resolved-theme query/header contract. The root module remains stdlib-only.

## 0.33.1

### Fixed
- A channel's wait loop logs each delivery the tool's `Wake` refuses (`<tool> channel: refused delivery: ` with its size and field names, never their values) instead of dropping it silently. diazo's channel dropped its overdue-wait wakes this way and left no trace.

## mermaidkit 0.2.0

### Changed
- The diagram check moved to its own package, `github.com/subaud-tools/tools-common/mermaidkit/check`: `check.NewParser(check.Bundle{...})` and `(*Parser).Check(text)`, otherwise as in 0.1.0. A tool that checks diagrams changes its import path (diazo); one that renders keeps `mermaidkit.Render` as it was (galley). `mermaidkit.Bundle` and `check.Bundle` are one type, so a tool that does both builds it once.
- Why: in one package, a tool that only renders carried mermaid's whole JavaScript parser too, and one that only checks carried the markdown renderer. Now each links only what it uses. A program that only calls `Render` builds 5.1 MB stripped on darwin/arm64, down from 12.2 MB with 0.1.0 (galley's binary had grown by 6.7 MB, 32%, when it took up 0.1.0), and one that only checks drops goldmark.

## 0.33.0

### Added
- `wiregen`: writes a page tool's `wire.d.ts` from its Go view structs and checks the committed file, the generator galley, diazo and casebook each carried in their `wire_test.go`. `Generate(roots, Options)` and `CheckCommitted(path, roots, Options, update)` (the drift test: an error naming the first differing line, or with `update` the file rewritten); `Options` holds the tool's `Header`, the `Regenerate` command its errors name, and `AllowUnknown`. It is the union of the three: a named string type with `Values()` is a union (wrapped one value per line past 80 columns, as prettier writes it), untagged embedded structs are promoted (pointer or not), `omitzero` is optional, a `[]byte` (base64) and a type with `MarshalText` are `string`, references are followed across packages, maps are `Record<K, V>` unless the file declares a type named `Record` (then `{ [key: K]: V }`), and two Go types with one TypeScript name, or a field it can only call `unknown` (an interface, a `json.RawMessage`, a type with its own `MarshalJSON`, named in the error), are refused unless `AllowUnknown`.
- `mermaidkit`, a separate module (`github.com/subaud-tools/tools-common/mermaidkit`, tagged `mermaidkit/vX.Y.Z`, because it needs goja and goldmark): diazo's diagram check and galley's themed page. `NewParser(Bundle)` (refusing an empty `Global`) and `Check(text)` parse a diagram with mermaid's own parser in goja and returns mermaid's reason (its first two lines). `Render(md, Theme, Bundle, docDir)` turns markdown into one self-contained HTML page (sidebar, local images embedded, the bundle inlined only when a diagram needs it) with `Theme`, `Palette`, `Font`, `BaseTheme()`, `ReadTheme(name, dir)` and `ImageTypes`. `Bundle{JS, Global}` is the tool's own built bundle and its esbuild `--global-name`; `Render` too refuses an empty `Global`. `just verify-extra` gates it as it does sqlitedb.
- `localweb/page/build/mermaid-entry.ts`: the mermaid bundle's entry a tool's build copies.
- `localweb/page/build/eslint.base.mjs`: the family's eslint rules (defect classes only), as `base({ root, ignores, testFiles, maxTestFiles, ambientGlobals })` for a tool's `eslint.config.mjs`: `root` is the tool's `import.meta.dirname`; `testFiles` (default `['*.test.ts']`, `[]` for none) are linted in a default project, `maxTestFiles` raises that project's cap (an error with `testFiles: []`); `ambientGlobals` (default on) turns `no-undef` off for `.ts`.
- `localweb/page/build/probe.mjs`: a browser probe's scaffolding, `check`, `counts`, `until` (4000 ms by default), `sleep`, `onCleanup` and `cleanup` (in the order added, so the browser closes before the serve fixture stops), `launchOrSkip({ required })` (null with no chromium, a failure when `required`, by default `KIT_BROWSER=required`), `run(main, { after })` (cleanup, then `after`, whose checks count, then the count and exit 1 on a failed check) and the geometry helpers `drawn`, `inside`, `sideBySide`. `just verify-slow` tests both in a scratch tool.

## 0.32.1

### Fixed
- `<tool> report` gives up after 5 seconds (`pageserve.ReportTimeout`). It ran on the client's 90-second long-poll timeout, so a serve that took the connection and never answered held the Claude Code plugin's hook that long.

### Added
- `Commands.Open`: opens the page for `<tool> serve` instead of the system opener, so a tool's own switch to keep the browser closed covers it.

## 0.32.0

### Added
- `update` prints the tool site's notice after its own output: it GETs `<site>/notice.txt` (ungated, 1 second timeout) and prints the trimmed text, cut to 2 KB, to stderr. No notice, an error or an empty body prints nothing and never fails the update. `App.PrintNotice` does the same for a tool that replaces `update`.
- `pageserve` does what casebook's own shell did, each as a hook or field a tool sets (a tool that sets none behaves as before):
  - `StatusError.ErrCode`: the JSON body's `code` (`"unknown_session"`), so two answers with one status can be told apart.
  - `Spec.PresenceBody(Identity)`: the body the channel posts to `/api/agent/presence`; `Identity.PID` is the harness's pid (the channel's parent); `Channel.Announce(ctx, client)` posts it, for a tool call that re-registers.
  - `Spec.OnServe(ctx, ch, entry)`: runs in the wait loop when the serve it reaches is a new process (a tool tells the agent what the restart interrupted), and the loop registers presence with it.
  - `Options.Stream`: answers `GET /api/events` instead of the `Events` log, for a page that streams from the tool's own event bus.
  - `Options.Busy`: while it answers true, serve stays up past `Idle` (for a page whose open tab should keep its serve alive).
  - `Options.Entry(*Entry)`: edits the entry before it is written (the server's own `StartedAt`); `Entry.Reopened` (`reopened`, omitted when false).
  - `Client.Passive()`: a copy of a client that never starts serve.

### Fixed
- `<tool> <command> -h` and the man page name the command when its `Synopsis` gives only the arguments: `Usage: diazo skills install [--agent NAME]…`, not `Usage: diazo install [--agent NAME]…`. A `Synopsis` that already starts with the command's name prints as before. Every pageserve command, and `login`, had lost its name.

### Changed
- An ungated binary whose site refuses `/dl/<tool>/latest` with 403 or 404 (a gated `/dl` refusing an unsigned request) says the site refused it with that status and, in case the site now needs a signed-in machine, names https://subaud.tools/account/ and the site's install command (`curl -fsSL https://<site>/install.sh | sh`), and `update` exits 1. A gated binary's errors are unchanged.
- A page tool's channel no longer restarts a page server that stopped after being idle; the next tool call starts it. The channel's wait loop, its reports, `<tool> watch` and `<tool> report` never start serve, so serve's idle exit (8 hours in cull and sift) now happens, and while no serve runs the loop logs nothing.

## 0.31.1

### Fixed
- `pageserve.Run` calls `OnStart` before it writes the entry, so a channel that finds a running serve finds the tool's own start-up done. Before, a channel could call the tool's API in the moment between the entry and `OnStart` (cull's page URL was still unset).

## 0.31.0

### Added
- `pageserve`: the page-tool server shell diazo, sift, cull and casebook
  each carried a copy of, with galley's registry, so each tool keeps only
  its own routes and channel tools. Built on `channelmcp`, `harness`,
  `localweb` and `skills`; the tool's name parameterizes every message.
  - `Entry`: the superset of a one-page tool's advert (`url`, `base`,
    `token`, `pid`, `version`, `stale`, `started_at`) and galley's registry
    entry (`v`, `url`, `room`, `page`, `pid`, `owner`), under the same JSON
    names, with the fields one of them never had omitted when empty, so
    each file keeps its shape and an old binary still reads a new one's.
  - `Live{Tool, Dir}` (`LiveFor(tool)` is `StateDir(tool)/live`): `Write`,
    `Remove`, `Claim` (an flock on the sibling `<room>.lock`: exactly one
    channel owns an unowned or orphaned entry), `List`/`Inspect` (reap dead
    pids, drop a second entry for one URL, report every file declined as a
    `Problem`; an entry from a newer version is reported and left alone),
    session presence (`AnnounceSession`, `WithdrawSession`, `SessionLive`),
    `LogDir`, `Token`, and per-page port hints (`LastPort`,
    `SaveLastPort`). Moved from galley's `internal/registry`.
  - A one-page tool's entry, `live/serve.json`: `Running`, `Advertise`,
    `Withdraw`, `ErrNotRunning`.
  - `Events`: the event log the page kit's `live()` reads, `Emit`,
    `Cursor`, and the `Poll` and `Stream` handlers, with `Tabs` check-ins.
  - `Run(ctx, Options)`: the serve process: one per machine (under
    `serve.lock`), its entry while it runs, `/api/events`, `/api/poll`,
    `/api/stop`, the idle exit, and an `OnStart` hook for the tool's own
    steps. `Process{Live, Args, Dir}.Start`/`Ensure` start it in the
    background; `Stop` stops it.
  - `Client` (`Do`, `Report`, `Fresh`, `StatusError`, `ErrNoServe`,
    `Query`) and `Channel` (`New`, `ForSession`, `Run`, `Watch`, `Root`)
    from a tool's `Spec`: its tools, its project root, how it reads a wait's
    answer (`Wake`), and whether its serve takes presence.
  - `Commands`: the `serve`, `channel`, `watch` and `report` commands from
    a tool's `Spec`, `Process` and hooks; `SkillsCommand(tool, skill)` is
    `<tool> skills install [--agent NAME]…`.

## 0.30.0

### Added
- `Config.Product`: the product a gated tool's `update` asks `/links` for,
  when one product covers several tools (tackle's six). Left empty it is
  `Name`, as before.

## 0.29.0

### Fixed
- `login`: a sign-in whose code expired (its time passed, or the service
  says so) is replaced in the same run, printing a new code to type, instead
  of ending with an error and nothing to act on. A denied sign-in still stops
  and says to run login again.

## 0.28.0

### Added
- `Config.Gated`: a tool whose `/dl` is closed to anyone. Its `update`
  fetches `latest`, the tarball and the `.sha256` through signed links from
  the access service; with no token, or one the service refuses, it says to
  run `<tool> login`, and for a tool the account doesn't own it names the
  account page. Ungated tools are unchanged and never ask for links.
- `auth.Link(ctx, product, path)`: a five-minute signed download URL from
  `POST /links`, asked with the machine's token. No token is
  `auth.ErrNotSignedIn` (nothing is asked), a refused one
  `auth.ErrSignInRefused`, a product not owned `*auth.NotOwnedError` with the
  account page.
- `login --wait`: signs in in one run, waiting while the machine is allowed
  (what `login` did in 0.26.0).

### Changed
- `login` signs in over two short runs, so nothing waits on a person. The
  first prints the URL and code, saves the sign-in at
  `ConfigDir("subaud")/pending` (mode 600) and exits 0; the next asks once
  and, once the machine is allowed, saves the token. A run while it is still
  pending says so and exits 0; a denied or expired code is dropped, and the
  next run starts over. `auth.Client.Login` is now the two-run sign-in;
  `auth.Client.LoginWait` is the one-run sign-in.

## 0.27.0

### Added
- The Claude Code mod reports held: when a line with a `report` token is
  submitted and `prompt.submit` has not resolved a second later (the agent is
  mid-turn, and the prompt waits for the turn to complete), it runs
  `<bin> report held <token>` in the session, on the same chain as every
  other report, so held always reaches the server before that line's landed.
  A line with no token runs nothing. A tool's plugin must be regenerated to
  get it.
- `channelmcp.ReportCommand` accepts `<tool> report held <token>` and
  delivers `ReportHeld` with the token.

## 0.26.0

### Added
- `login` and `logout`, built-in commands every tool inherits. `login` signs
  the machine in to the subaud.tools account by device code: it prints a URL
  and a code to type there, polls until the machine is allowed, denied or the
  code expires, and stores the machine's token at `ConfigDir("subaud")/token`
  (mode 600), shared by every tool. `logout` removes the machine from the
  account and deletes the token; it keeps the file on a network error.
- `auth`: `auth.Token()` returns `$SUBAUD_TOKEN`, else the stored token, for
  downloaders. The API base is fixed in code, so the environment can't send
  the token elsewhere.

## 0.25.0

### Added
- `localweb/page`: `submitOnEnter(field, submit)` in the kit's new `enter.js`
  (re-exported by `kit.js`, typed in `kit.d.ts`): a plain Enter calls
  `submit` and prevents its new line; Shift-Enter, a held (repeating) Enter
  and an IME's Enter (`isComposing` or keyCode 229) keep the key's usual
  meaning. It imports nothing, so a page can copy it alone. galley's contract,
  moved into the kit so every family page that takes a message uses one rule.

### Changed
- `noteField` commits on Enter through `submitOnEnter`: a held Enter,
  Shift-Enter and keyCode 229 no longer commit.

## 0.24.0

### Added
- `skills`: a tool's embedded agent skill, installed and kept current.
  `Install(name, body, agents, out, errw)` writes `body` as
  `<skills dir>/<name>/SKILL.md` for each agent named (claude-code, codex,
  pi), or for each harness whose home exists (`CLAUDE_CONFIG_DIR`,
  `CODEX_HOME`, `PI_CODING_AGENT_DIR` when absolute, else `~/.claude`,
  `~/.codex`, `~/.pi/agent`): exit 2 with no harness, 1 when any harness
  failed. Moved from tackle's `skills/install.go` (diazo's is a copy), with
  its rules: the skills directory may be a symlink, nothing beneath it may
  be, an existing SKILL.md is replaced only when its `name:` is the tool's,
  and each write is a fresh file renamed into place with the old mode.
- `skills.Refresh(name, body)`: for each harness whose home exists,
  rewrites the installed copy of the tool's own skill when it differs from
  `body`, and returns the paths it rewrote. It never creates a missing skill
  and skips a foreign one (another `name:`, or a symlink beneath the skills
  directory); a matching copy is not touched. A tool calls it when its
  channel starts.

## 0.23.0

### Added
- `msgstate`: the one lifecycle of a page message (sent, with_agent, working,
  answered, declined, failed, no_reply), each state's label, `Final(s)` and
  `Allowed(from, to)` for the moves the lifecycle spec draws. `State` has a
  `Values()` method, so a tool's wire generator emits it as a union.
  `Acknowledge(from, to)` is for the agent's replies: it lets a message still
  `sent` (its landed report not in yet) be settled or marked working.
- Page kit `messagePill(state, line)`: a message's state pill
  (`.kit-pill[data-state]`, one variant per state in the kit's colours) with
  its label and the line under it. The labels come from `msgstate.js`
  (`MESSAGE_STATES`), generated from `msgstate`; a test fails when they drift.
  The demo page shows every state.
- `channelmcp.Handler.OnReport(event, token)`: the server accepts the client
  notification `notifications/channels/report` with
  `{"event": "held"|"landed"|"turn_ended", "report": "<token>"}` (held and
  landed need the token) and hands it to OnReport, in order. A malformed
  report is ignored and logged; with no OnReport, reports are ignored. The
  token rides on an event as the meta key `report` (`channelmcp.MetaReport`),
  and each `<tool> watch` line also prints it as a top-level `report` field.
- `channelmcp.ReportCommand(deliver)`: `<tool> report landed <token>` and
  `<tool> report turn-ended`, mounted with `app.Register`. It reads the
  session as watch does, hands the report to the tool's own `deliver`
  callback, prints nothing, and does nothing in a bridge child.
- The Claude Code mod reports back: when a line's prompt starts a turn
  (`prompt.submit` resolves without a drop) it runs `<bin> report landed
  <token>` with the line's `report` token, and on a `turn.complete` after one
  of its lines landed it runs `<bin> report turn-ended`, both in the session,
  one report at a time so they reach the server in order. A failed report goes
  to the debug log and is not retried. A tool's plugin must be regenerated, and
  its binary must mount `ReportCommand` in the same release.

## 0.22.0

### Fixed
- localweb: the sign-in cookie is named per port (`<tool>_token_<port>`), so
  two serves of one tool on one machine (a branch build beside the live one)
  no longer sign each other's page out. A browser's old `<tool>_token` cookie
  is ignored.

## 0.20.0

### Added
- Page kit `bar()`: an optional `brand.href`. With it the brand is a link
  there (a tool's home page), drawn in the bar's own colour and underlined
  only on hover or focus; without it the brand is plain text, as before.

## 0.19.0

### Added
- `localweb.CanShare()` (macOS only) and `localweb.PutFile(path)`, which puts
  the file itself on the macOS clipboard so a paste attaches it; the path is
  an argument to the script, never part of its text. Moved from galley.
- Page kit `share.js`: `shareMenu(button, items, onPick)` builds a Share ▾
  button's menu from `{label, act}` items, right-aligned under the button,
  closing on a pick, an outside click, Esc or a resize; with the labels
  (`SHARE_*`), `sharedLine(path)` and `SHARE_REPLY_MS`. It imports nothing
  else from the kit, so a page can bundle it alone. Moved from galley.
- Page kit `share.css`: styles the menu through `--share-*` properties
  (ground, ink, line, hover, lift, font) that default to the kit's tokens;
  `kit.css` imports it.

## 0.18.0

### Added
- `channelmcp.StartWatch(w, tool)`: the one start every tool's `<tool> watch`
  makes. In a bridge child (the harness Child rule: `AGENT_SESSION_CHILD=1`
  with a non-empty `AGENT_SESSION_ID`) it prints `{"stop": reason}` and
  reports don't run (the caller exits 0); otherwise it returns the `Lines`
  writer for the tool.
- `channelmcp.NewLinesFor(w, tool)`: each line also carries `text`, the whole
  prompt (`<tool> event`, a ` key=value` per meta pair, a newline, the
  content), exactly what the 0.17.0 mod builds. `content` and `meta` stay, so
  plugins installed from 0.17.0 keep working against a new binary. The line
  format is additive. `NewLines` (no tool name) writes no `text`.

### Changed
- The Claude Code mod is a thin shim, since kempt updates a tool's binary but
  not its installed plugin: it submits each line's `text` word for word, and
  on a `stop` line logs the reason and never restarts `watch`. It no longer
  formats events or reads the environment; the binary decides both. Each
  tool regenerates its plugin and calls `StartWatch` from its `watch`.

## 0.17.0

### Fixed
- A tool's Claude Code mod stays quiet inside pi's claude-bridge, where the
  bridge stamps `AGENT_SESSION_CHILD=1` with an `AGENT_SESSION_ID` on the
  Claude Code children it spawns. The event belongs to the hosting pi session,
  which its own channel carrier delivers, so the mod no longer spawns
  `<tool> watch` there and submits a second turn. Each tool regenerates its
  plugin to pick this up.

## 0.15.0

### Added
- `channelmcp.Pusher`, the interface a tool's wait loop sends events to;
  `*Server` satisfies it. `channelmcp.Lines` is a second Pusher that writes
  each event as one JSON line, `{"content":...,"meta":{...}}`, for
  `<tool> watch`, refusing the same meta keys `Server.Notify` refuses.
- `harness.Capture.IsClaude`: the resolved session is Claude Code's own
  (`CLAUDE_CODE_SESSION_ID` won the rule, not a bridge child).
- `claudeplugin`: renders a tool's Claude Code plugin from a `Spec`:
  `plugin.json` (no `version`, so Claude Code versions it by commit),
  `.mcp.json` running `<bin> channel`, and a mod (`hooks/hooks.json`,
  `hooks/register.js`) that runs `<bin> watch` for the session, starts a turn
  with each event (a meta value with whitespace, a quote or `=` is quoted, so
  it stays one value on the header line), resubmits a dropped one from `turn.complete`, and restarts
  `watch` when it ends. `AssertCurrent` fails a tool's test when its
  committed plugin differs and names the regenerate command.

## 0.13.1

### Fixed
- `live`: a hidden tab closes its event stream and polls nothing; shown
  again it reopens from its cursor. Browsers allow about six connections to
  one host, so a stream per background tab froze every tab of a tool.

## 0.13.0

### Added
- `localweb.Config.Token`: a tool can hand in the token to use (64 hex
  characters) instead of a new one per start, so its open tabs keep working
  across a restart. Empty keeps today's behaviour.

## 0.12.0 (sqlitedb 0.2.0)

### Changed
- Module path is now `github.com/subaud-tools/tools-common` (and
  `github.com/subaud-tools/tools-common/sqlitedb`); CI pins
  `subaud-tools/tools-actions` `go-ci@v0.11.0`.
- Adopted the .tools family CI standard: the standard `justfile` (family
  `justfile.head` verbatim plus `tools-common` slots), `lefthook.yml`, a
  standard `ci.yml` (tools-actions `go-ci@v0.10.1` gate plus `extra` and
  `browser` jobs that fold in the stdlib-only guard, the `sqlitedb` module
  checks, and the `localweb/page` browser tests), and `.github/dependabot.yml`.
- Cleared the family Go gate's lint findings (bodyclose, errcheck, gosec,
  staticcheck, unparam) with no change to the exported API or behaviour.

## v0.11.0 (2026-09-28)

### Added
- `localweb/page`: `list({search: {placeholder?, value?, onInput}})`, a search
  field in the list header (kit tokens: mono, 6px, hairline), and the handle's
  `setSearch(text)` (no `onInput`). `onInput` fires on every input, no
  debounce. `/` focuses it: a family default registered only when the list
  has search, so a page's own `/` clashes. In the field only Esc acts: it
  clears the text first, then leaves the field.

## v0.10.1 (2026-09-28)

### Fixed
- `localweb/page` review fixes for v0.10.0:
  - `sheet({returnFocus})`: if the opener left the page while the sheet was
    open, focus goes to `returnFocus`, else the main region (`main`,
    `[role=main]` or `.kit-read`), else body, instead of nowhere.
  - `list.setItems` paints once, even when it drops rows that left the list.
  - The `?` overlay closes on a click anywhere in it again.
  - `Selection.range` docs: if either end is not in `orderedIds`, it toggles
    the target.
- Tests: the destroyed-list test now fails if `destroy()` doesn't unsubscribe,
  and the harness's `eq` refuses DOM nodes (it compared them as `{}`, so the
  focus assertions were vacuous; they now compare identity, and pass).

## v0.10.0 (2026-09-28)

### Added
- `localweb/page`: `createSelection()`, a selection store several views bind
  to (`ids`, `has`, `toggle`, `range(anchorId, id, orderedIds)`, `all`,
  `deselect`, `clear`, `anchor`, `onChange`), and `list({selection})`, plus the
  handle's `selection` and `destroy()`. A list without one creates its own, so
  existing callers are unchanged.
- `sheet({title, body, actions, onClose})` → `{el, close()}`: a modal sheet
  with a backdrop, Esc and backdrop-click to close, focus containment and
  return, and page keys suspended while open; `sheetOpen()`.

### Changed
- The list's toggle, range and by-id logic now lives in the selection store.
  A range anchor is an id, so shift-range works across a re-render.
- The `?` overlay is built on `sheet` (it gains the backdrop and focus
  handling); `?` or Esc still closes it.

### Fixed
- The kit's browser tests no longer flake when headless Chrome runs the page
  without window focus (focus events are fired explicitly in the tests).

## v0.9.1 (2026-09-28)

### Fixed
- `localweb/page`: a 401 poll is `stale` even if a stream opened while the
  poll was in flight (it used to be dropped as out of date, leaving `live`).
- `setLive` picks its label without relying on a second fallback; `staleText`
  applies only to `stale`.
- `.kit-app` scrolls sideways below its minimum width instead of overflowing
  (reading column minimum 320px). Removed a dead branch in the Esc binding.

## v0.9.0 (2026-09-28)

### Added
- `localweb/page`, for casebook's page and cull's review page:
  - Stale session: `ApiError.isStale`, `createApi({onStale})` (called once),
    a `stale` status from `live()` on a 401 poll (it stops for good), and
    `bar({staleText})` for the tool's own wording.
  - `.kit-app` grid (bar; list | reading column | optional `.kit-rail`).
  - Selection by row id across pages: `selectedIds()`, `selectAll(ids)`,
    `deselect(ids)`, `clearSelection()`. Tested to 500 rendered rows.
  - `setStatus(text, {tone})` and `setLive(state, text)`.

### Changed
- Keys: `⌥` bindings match the physical key (macOS changes the character);
  while the `?` overlay is open only `Esc` and `?` act; a key another handler
  already took (`preventDefault`) is left alone.
- List selection is by identity, so a row that leaves the list stays selected
  by id until `deselect`/`clearSelection`; `onSelect` fires when the id set or
  the rendered selection changes.

## v0.8.2 (2026-09-28)

### Fixed
- `man` escapes double quotes and a leading `.` or `'` on a line. A quoted
  synopsis (muster's `send <target> "body"`) had its quotes eaten by `.B` and
  was split into separate arguments; a help line starting with `.` would have
  been read as a roff request.
- `help <cmd>` and `<cmd> -h` print the command's one-line summary between the
  usage line and the long help (it was only in the grouped list).

## v0.8.1 (2026-09-28)

### Fixed
- A command that declares `Subcommands` gets `-h` from tools.App only as
  `<cmd> -h`. Any other first word goes to `Run`, so a mistyped sub-verb
  (`galley ledger bogus -h`) is rejected by the command instead of exiting 0
  with the parent's help (v0.8.0 intercepted it).

## v0.8.0 (2026-09-28)

### Added
- `Command.Subcommands`: a command's own sub-verbs (galley `ledger
  sync|rebuild|stats`, muster `standing ...`). `<cmd> -h` shows the command's
  help, now with a `subcommands:` line; `<cmd> <sub> ... -h` is passed through
  to `Run` so the sub-verb prints its own flags. `commands --json` carries a
  `subcommands` array. Before this, a command with sub-verbs had to leave its
  Synopsis and Help empty, or `-h` never reached the sub-verb.
- Additive: commands without Subcommands behave as before.

## v0.7.0 (2026-09-27)

### Added
- `Config.About`: an optional overview. `help` prints it above the command
  list, and `man` uses it as the DESCRIPTION (blank-line paragraphs become
  `.PP` breaks). Bare invocation stays the short usage on stderr, exit 2.
  galley uses it for its push/pull and channel guidance.
- Additive: without `About`, `help` and `man` are unchanged.

## v0.6.0 (2026-09-27)

### Added
- `Command.Aliases`: extra words that dispatch to the same command, resolved
  by `Dispatch`, `help <alias>` and `<alias> -h`. `HelpFor` prints an
  `aliases:` line and `CommandsJSON` an `aliases` array (empty when none);
  grouped usage and `man` list only the canonical name.
- `Register` panics when a name or alias is already taken by a different
  command. Re-registering a `Name` (overriding a built-in) replaces its
  aliases.
- Additive: nothing in v0.5.0 changes for tools that set no aliases.

### Docs
- README lists all five built-in commands (`man` and `commands` were missing).

## v0.5.0 (2026-09-27)

### Added
- New package `localweb/page`: the family's galley-style local page kit, for
  docket's workbench and cull's label page. `page.With(toolFS)` serves the
  kit's embedded assets under `/_kit/` beside a tool's own page
  (`localweb.Config{Assets: page.With(webFS)}`). The assets are plain CSS and
  vanilla ES modules, with no build step and no node:
  - `kit.css`, the only place the `--kit-*` tokens are declared (one
    `light-dark()` block). Tools set only `--tool-signal-*` and
    `--tool-agent-*`, which default to tackle rust and wire.
  - `theme`, `keys`, `api`, `live` (SSE with a 2 s poll fallback) and `dom`
    (bar, list panel, facts, cards, buttons, code block, fold, note field),
    re-exported by `kit.js` and typed by `kit.d.ts`.
- Additive: nothing in v0.4.0 changes, and the root module stays stdlib-only.

### CI
- The kit's JS tests run in headless Chrome from `go test`. The `test` job
  sets `KIT_BROWSER=required`, so a missing browser fails instead of skipping.

## sqlitedb v0.1.0 (2026-09-27)

### Added
- New module `github.com/schuettc/tools-common/sqlitedb`: the family's SQLite
  conventions in one place, from casebook's working-state database, galley's
  ledger index and muster's store. `Open(ctx, path, Options)` with WAL, a 5 s
  busy timeout, one connection, foreign keys (on unless `NoForeignKeys`), files
  `0600` and a `0700` parent directory; `user_version` migrations as `Step`s
  (`func(ctx, *sql.Tx) error`, with `SQL` for plain statements), one
  transaction each; `*NewerError` for a newer database; `AdoptUnversioned` and
  `ErrUnversioned` for existing unversioned databases; `(*DB).Tx` and
  `(*DB).Version`. Pins `modernc.org/sqlite` v1.59.0.
- Several processes may open one new database at the same moment: the switch
  to WAL is retried while SQLite reports it busy, and migrations take the
  write lock at the start of each step and re-read the version, so each step
  runs exactly once.
- Paths are percent-encoded into the SQLite URI, so `?`, `#` and `%` in a
  path name that exact file.

### CI
- New `sqlitedb` job (gofmt, vet, `test -race`, build in the submodule) and a
  `stdlib-only` job that fails if the root module gains a dependency.
