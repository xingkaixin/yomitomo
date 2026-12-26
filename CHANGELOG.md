# Changelog

## 0.19.1 - 2026-12-26

### Features

- Added a unified overlay scrollbar system with theme tokens across desktop and `yomitomo.app` docs, plus in-document search match markers, conversation turn quick-jump rails in reader Q&A and discussions, horizontal scrollbars for wide article tables, and restrained number transitions with tabular alignment across library, stats, review, and sedimentation views. (#1195)
- Shortened the assistant thought writing cue from a looping track to a brief one-shot pencil sound and softened highlight and distillation stamp cues. (#1196)
- Refined typography weights, inline code sizing, optical sizing, and line measure across the reader, discussion windows, settings, and website docs, and removed the top-right page ribbon decoration from reader and onboarding pages for a cleaner reading surface. (#1197, #1221)
- Updated DashScope preset `maxOutputTokens` for `deepseek-v4.1-flash` to `393,216` to match models.dev.

### Performance

- Accelerated reading and in-document interactions: normalized search text in spans to cut first-search latency on long articles (#1203), limited mounted side-rail annotation cards before first layout (#1204), kept unchanged reader chat history out of draft input updates (#1198), sped up EPUB anchor matching and skipped citation link resolution for uncited assistant threads (#1210, #1201), binary-searched article outline bounds (#1216), and stopped cloning full PDF page metadata per page in EmbedPDF worker requests (#1200).
- Indexed reading memory evidence FTS5 rowids by entry ID, non-null supersession links, published distillations, and collection scopes to speed up annotation writes, deletions, article cleanup, and collection-scoped review pages (#1208, #1215, #1218); resumed evidence backfill and orphan scans with cursors between batches and eliminated duplicate coverage scans (#1213, #1206); and skipped note search in quick search when 50 title hits already fill results (#1202).
- Reused an existing complete web article locally on an exact canonical URL match without re-fetching (#1211), skipped redundant DOM reparsing for escaped plain text imports (#1205), kept the library shelf live during bulk deletion and refreshed home previews once at the end (#1217), skipped unchanged WeRead book metadata during sync (#1207), reused prepared SQLite statements during model price refreshes (#1212), and stopped App Lock shimmer and discussion quote marquee animations after initial playback to reduce idle CPU usage (#1219).

### Fixes

- Kept the bilingual translation confirmation dialog and popover rendered above the blurred reader surface using root-level modal z-index and `--app-reader-*` tokens. (#1223)
- Fixed the reader Q&A panel header alignment and empty-state layout, and hid New Session and Clear Session actions when the active session has no messages. (#1224)
- Reindexed highlights in search and reading memory when recolored and avoided stale vector writes (#1220), bounded one-time annotation backfill queries for large libraries to stay within SQLite parameter limits (#1199), and yielded between reading memory evidence projection batches (#1214).

### Engineering

- Upgraded Node to 24.24.0, `@earendil-works/*` (`pi-ai`, `pi-durable`, `chord`, `pi-schema`) to 1.12.0 (raising `gemini-4-carbon` output limit to 65,536), Effect and `@effect/vitest` to 4.2.2, `@tanstack/react-hotkeys` to 1.1.0, `@vitejs/plugin-react` to 6.4.0, `oxlint` to 1.99.0, `oxfmt` to 0.84.0, Vite to 8.4.6, Astro to 7.5.3, `@astrojs/starlight` to 0.43.4, Wrangler to 4.177.0, and compatible workspace dependencies; added same-major transitive security overrides (`css-what`, `domutils`, `es-toolkit`, `parse5`, `postcss-selector-parser`) and regenerated `THIRD_PARTY_NOTICES.md`. (#1222)

## 0.19.0 - 2026-12-21

### Features

- Added URL import recovery actions and interactive browser capture: when direct web import fails or hits sign-in or anti-bot walls, choose **Retry**, **Open in browser** (opens an isolated capture window where you can sign in and click **Import this page**; the session closes on App Lock, is excluded from complete backups, and can be cleared under Settings > Data Management), or **Paste text** with the source URL preserved. (#1186)
- Added multi-select mode and a floating bulk action bar in the reading library so you can select items across a page or collection to batch add to collections, remove from a collection, pin or unpin, or delete local items while safely skipping read-only WeRead records. (#1188)
- Expanded reader shortcut customization to support modifier chords (such as `Alt+Q`), per-action disabling, system-reserved shortcut protection, and a customizable **Reader Q&A** shortcut (`Q` by default when no text is selected). (#1189)
- Added keyboard (`Enter` / `Space`) and single-click activation to the App Lock slide-to-unlock handle alongside drag-to-unlock, with `prefers-reduced-motion` support. (#1185)
- Added synthesized Web Audio interaction sounds across desktop controls and the `yomitomo.app` landing page (with a mute toggle in the nav), and replaced bundled tonal feedback MP3s (import success, thought completion, and sound preview) with synthesized Web Audio playback. (#1174, #1175)
- Decluttered dense UI layouts across settings, provider cards, reading memory status, local and WeRead reading stats, AI diagnostics, sedimentation, and review views, and aligned dark-mode hairlines and shared chrome dividers. (#1157)
- Updated DashScope preset `maxOutputTokens` for `glm-5.2` to `131,072` to match models.dev.

### Performance

- Patched bilingual translation nodes in place with a cached block index instead of rebuilding surrounding DOM during paragraph translation updates. (#1190)
- Pre-aggregated reading statistics in SQLite and returned a fixed-size IPC snapshot instead of sending raw rows to the renderer. (#1164)
- Offloaded full-backup database sanitization to a worker thread and streamed backup/restore asset I/O to keep the main process responsive on large libraries. (#1166)
- Batched Reading Memory review queries and pre-filtered asset pages to speed up review preparation. (#1160)
- Shared a lazy text index and discussion lookup map when generating passage and discussion links in assistant replies. (#1184)

### Fixes

- Required verifying the current PIN before updating the App Lock PIN. (#1158)
- Restricted navigation and network requests inside the headless rendered web-import window to prevent unsafe redirects or schemes while keeping proxy compatibility. (#1159)
- Improved keyboard navigation, screen-reader semantics, and form controls across desktop and web: synced the document `lang` attribute, centralized focus-visible ring tokens, adopted Base UI `Select`, `Tabs`, and `RadioGroup` primitives, flattened nested interactive rows, added a shared search input with accessible field labels, migrated masthead tooltips to `ReaderTooltip`, and aligned website cover button `aria-label` text. (#1169, #1170, #1171, #1172, #1178, #1182, #1187)

### Engineering

- Improved `yomitomo.app` landing conversion and SEO with Windows/mobile download CTAs, locale-tailored guides, top download promos on WeRead guides, and responsive 960 px day/night backgrounds. (#1156)
- Upgraded Electron to 45.8.2, `@earendil-works/*` (`pi-ai`, `pi-durable`, `chord`, `pi-schema`) to 1.10.0, `@base-ui/react` to 1.10.0, TypeScript 7 to 7.1.2, Astro to 7.5.2, pnpm to 12.30.1, `oxlint` to 1.98.0, `oxfmt` to 0.83.0, `jsdom` to 31.3.0, and workspace dependencies; added transitive security overrides (`cross-spawn`, `semver`, `unzipper`, `vue`, `brace-expansion`, `tar`) and regenerated `THIRD_PARTY_NOTICES.md`. (#1173)
- Migrated renderer shortcuts to `@tanstack/react-hotkeys`, migrated IPC schemas to Zod v4 APIs and UI components to React 19 ref and form event types, extracted shared ebook indexing, mention autocomplete, library card menu/pin, and native keyring helpers, removed dead exports, and tightened macOS CI runner usage. (#1154, #1155, #1162, #1163, #1165, #1168, #1177, #1179, #1180, #1181, #1183)

## 0.18.6 - 2026-12-13

### Features

- Added offline quick search (`Cmd/Ctrl+K` or main-window search button) across local titles, authors, collections, highlights, original thoughts, published distillations, and synced WeRead notes, with keyboard navigation and direct jump to collections, source annotations, or local WeRead notes. (#1150)
- Added resume-reading and quote-revisit actions on the default first page of the library, surfacing the latest in-progress local document with chapter or page progress and opening blind review directly from an original excerpt while hiding empty shelf counts. (#1147)
- Replaced the timed onboarding sequence with an interactive offline sample edition of Su Shi's *A Night Walk at Chengtian Temple*, letting new readers try highlighting, note-taking, and prewritten discussions in memory—or import material and enter the library immediately. (#1146)
- Added "Find related" directly on saved highlight cards, published distillation cards, and beside discussion quotes, opening the existing related-reading lookup in the main reader while excluding the original anchor. (#1148)
- Added source and collection scoping for published distillations before counting and pagination, added round-trip navigation between Ask Library citations and their underlying evidence, and simplified reading-memory model download and index status displays. (#1149)
- Added lightweight micro-interactions across desktop surfaces: legend filtering, 7-day streak highlighting, live detail status bar, and arrow-key grid navigation on the reading stats stamp heatmap; an interruptible spring progress line for reading memory; a warm paper sweep receipt card on full backup completion; and sticky detach resistance with wider center-line hysteresis for floating discussion capsules. (#1143)
- Added a halftone particle reveal and dissolve transition when toggling assistants between active and resting in Settings, with light/dark halftone tokens and `prefers-reduced-motion` support. (#1142)
- Updated Volcengine preset `maxOutputTokens` (`262,144` for `doubao-seed-2-1-*` and `393,216` for `deepseek-v4-1-flash-260910`) to match models.dev.

### Fixes

- Improved text overflow, tooltips, and narrow layouts across reader, settings, AI Trace, library, stats, WeRead reader, discussion, and sedimentation windows: added instant consecutive tooltip switching, truncation-only tooltips, middle ellipsis preserving distinguishing tails for file paths, filenames, and model IDs, a `+N` overflow menu on avatar stacks, responsive container queries, and scrollable highlight quotes. (#1144)
- Stabilized library resume and review actions across page transitions and catalog refreshes, preserved visible catalog state when pinning cached items, and ignored superseded source loads while keeping error reporting for active requests. (#1151)

### Engineering

- Redesigned `yomitomo.app` around an interactive coastal reading demo with a day/night scene, scroll-driven book, six selectable companions, searchable library demo, searchable docs, filterable blog, and expandable release timeline; improved docs conversion and discovery with footer download CTAs, a shared high-contrast locale banner, desktop-app UTM attribution, and `/llms.txt`. (#1141, #1152)
- Upgraded Electron to 45.6.2, Effect to 4.2.1, `@earendil-works/*` (`pi-ai`, `pi-durable`, `chord`, `pi-schema`) to 1.8.0, `framer-motion` to 15.0.2, pnpm to 12.28.0, and workspace dependencies; updated transitive security overrides (`undici`, `fast-uri`, and `ws` 8.23.1 for GHSA-37g9-w4hg-h9qr) and regenerated `THIRD_PARTY_NOTICES.md`. (#1145)

## 0.18.5 - 2026-12-06

### Features

- Redesigned the general settings volume slider with a recessed capsule track, tactile knob, velocity-driven spring squash-and-stretch, morphing speaker icon, floating value bubble, permanent numeric readout, off-grid keyboard stepping (`Arrow` ±5%, `Shift+Arrow` ±1%), and `prefers-reduced-motion` support. (#1137)
- Refined entrance and exit transitions across dropdowns, popovers, the reader selection toolbar, centered dialogs, the reading relations drawer, tooltips, and source-aware discussion windows with trigger-aligned motion, crisp exit timing, and `prefers-reduced-motion` support. (#1133)
- Updated preset models: removed deprecated `gemini-4-argon` from the Gemini preset.

### Performance

- Virtualized reader side-rail annotation cards by viewport band while keeping active, editing, exiting, and pending-assistant cards mounted, cutting open latency, main-thread long tasks, scroll frame gaps, and font-resize work on heavily annotated articles. (#1138)
- Sped up cold startup by deferring background runtimes, app menu setup, and log pruning until after the library catalog is ready, pipelining catalog prefetch in parallel with initial store load, and skipping eager Recharts chunk preloading; cached per-connection SQLite catalog counts and short-circuited empty summary queries to accelerate browsing and search in large libraries. (#1138)
- Accelerated ebook background pagination with a 3-worker pool and header-only image dimension placeholders instead of decoding full bitmaps, expanded the bounded EPUB ZIP cache to 64 MiB, and prefetched the next section on the last page of a chapter for faster cross-chapter page turns. (#1138)

### Fixes

- Eliminated layout shifts across desktop, reader, and website surfaces by preserving media dimensions on imported web articles, aligning bilingual translation skeletons, locking widths on busy buttons and composers, reserving form feedback slots, showing the library skeleton during initial load, adding `tabular-nums` and `scrollbar-gutter: stable`, and calibrating fallback web fonts. (#1136)
- Fixed portaled reader toolbar popovers rendering behind the article surface by adding a fallback z-index value. (#1138)

### Engineering

- Adapted `yomitomo.app` for mobile Safari, touch devices, and home-screen installation with a PWA manifest and icons, touch-isolated hover styles, foldable mobile bottom navigation and docs dock, and Safari status-bar color fixes. (#1134)
- Upgraded Electron to 45.6.0, Effect to 4.2.0, `@earendil-works/*` (`pi-ai`, `pi-durable`, `chord`, `pi-schema`) to 1.7.0, pnpm to 12.25.1, and workspace dependencies, set `minimumReleaseAge: 0` in `pnpm-workspace.yaml`, and refreshed `THIRD_PARTY_NOTICES.md`. (#1135)
- Enforced desktop IPC helper usage and the Radix import ban in `.oxlintrc.json`, updated the translation privacy boundary in `docs/product.md`, and trimmed developer documentation. (#1139)

## 0.18.4 - 2026-11-29

### Fixes

- Fixed restoring minimized discussion windows from reader bookmark capsules on Windows by showing, raising, and focusing the window directly, aborting in-progress minimize transitions, and timing out unresponsive snapshots so hidden windows no longer hang or fall behind the main window. (#1130)
- Kept the reading library status filter, sort selector, and add button on a single horizontal row down to 980 px and wrapped them cleanly into two horizontal rows at 760 px and below instead of stacking vertically at minimum window width. (#1129)

### Engineering

- Served installers and update feeds from Cloudflare R2 (retaining the latest 5 stable releases) with automatic fallback to GitHub Releases, and added a workflow to sync published releases to R2. (#1127, #1128)
- Improved website hero download links, docs download CTAs, multilingual SEO guides, sitemap pruning, and GitHub/download click tracking. (#1125, #1126)
- Added local incremental Vitest scripts (`test:since-last-run`, `test:changed`) and optimized CI desktop test sharding to skip unrelated shards. (#1131)

## 0.18.3 - 2026-11-27

### Features

- Added Sign in with ChatGPT as an OAuth provider preset so eligible ChatGPT accounts can run models without an API key. OAuth credentials stay in the OS keyring and are excluded from complete backups, tokens refresh automatically, and all ChatGPT model configs share one account connection. (#1116)
- Added model-aware thinking effort settings in provider configuration, clamping choices to the levels each model supports and fixing `gpt-6.2-sol` clamping. (#1116)
- Replaced the synthesized first-launch background music with an audio track. (#1119)
- Updated preset models: removed deprecated `kimi-k2.6` from Moonshot (defaulting to `kimi-k3.1-pro`) and aligned `maxOutputTokens` for DashScope (`qwen3.7-plus`) and Volcengine (`doubao-seed-2-1-lite-260915`, `doubao-seed-2-1-pro-260915`, `deepseek-v4-1-flash-260910`) with models.dev.

### Performance

- Deferred main-process startup imports and SQLite setup, split renderer startup, and prefetched the library catalog to reduce launch latency. (#1120)
- Added a top-k fast path for library catalog queries and sped up EPUB ZIP loading and chapter layout. (#1120)
- Shrunk website landing images, CSS, and build assets to reduce transfer bytes. (#1120)

### Fixes

- Fixed the startup update check overwriting concurrent settings writes (such as provider routes) by patching only `lastSeenVersion`. (#1123)

### Engineering

- Upgraded `@earendil-works/*` (`pi-durable`, `pi-ai`, `chord`, `pi-schema`) to 1.6.1, Effect to 4.1.5, Electron to 45.5.0, pnpm to 12.23.0, and upstream dependencies; removed the temporary Gemini 4 fallback superseded by `pi-ai` 1.6.1 and refreshed third-party notices. (#1123)
- Redesigned the website landing hero background and unified footer, refined landing SEO and author blog links, and aligned trilingual landing, documentation, and blog copy. (#1117, #1118, #1121, #1122)

## 0.18.2 - 2026-11-21

### Fixes

- Fixed the library status filter, sort order, and page-size selectors displaying raw internal values (`all`, `recent`, `24`) instead of localized labels before the dropdown is opened. (#1114)

### Engineering

- Deployed the website directly with `cf deploy ./dist` and upgraded Wrangler to 4.165.0. (#1113)

## 0.18.1 - 2026-11-20

### Features

- Minimizing a discussion window now returns it to a folded-bookmark capsule in the reader instead of the Dock or taskbar. Opening the capsule restores the same window and unsent reply. Drag the capsule group to any corner of the reader; the minimize and restore animation stays continuous when the window extends past the reader. (#1084, #1085, #1091)
- Press ⌘F / Ctrl+F to search the current web article, ebook, or PDF. The selection menu adds a one-click Highlight that saves without opening the composer. In-article anchors and footnotes scroll within the reader, and passage links in discussion or distillation windows open the article in the main window and briefly mark the passage. (#1100)
- Edit your own thoughts and replies after saving; AI replies and highlighted excerpts stay unchanged. Each highlight can have its own color from the card menu or discussion header. (#1101)
- Export or copy Markdown for an article's notes, a distillation, or WeRead book notes. Highlights, thoughts, discussions, and published distillations are kept verbatim. (#1102)
- Failed assistant replies show the cause, such as a missing model, invalid key, insufficient balance, rate limiting, or network failure, with a retry button and a link to model settings. Reader Q&A can stop generation, start, switch, or clear sessions, and copy answers. The embedded WeRead reader hides while a dialog is open and keeps its reading position. (#1104)
- Reading memory links directly to the local model download or provider setup when it is not ready, and shows model download and indexing progress. Library questions keep up to 20 entries of session history and can be copied as Markdown with citations. Provider configurations can be duplicated; the API key is copied into a separate keychain entry. (#1105)
- Drag EPUB, AZW3, MOBI, PDF, TXT, or Markdown files onto the library to import them, or use File > Import Text. Card menus add Add to Collection and Edit Info for title and author. Sort the library by recently updated, title, progress, or annotation count, and filter by unread, reading, finished, or annotated. When a local PDF or ebook file is missing, choose it again from the reader. (#1107)
- Translate the current PDF page into a bilingual overlay; this first version targets single-column text PDFs and rejects scanned pages without a text layer. PDFs add a dark eye-care filter, fit-width, fit-page, and 100% presets, and ⌘/Ctrl + / − / 0 zoom shortcuts. (#1108)
- Added OpenRouter and Vercel AI Gateway provider presets. (#1111)

### Performance

- PDF import and thumbnail rendering run in a worker thread instead of the main process. The reader releases the PDF file buffer once it is loaded, and full-book text is sent to the assistant only when text or the outline changes. (#1096)
- SQLite uses `synchronous = NORMAL` and a busy timeout, runs `VACUUM` in the background after startup, and drops an obsolete index that slowed reading-progress writes. (#1097)
- Reading memory shares one embedding worker for queries and indexing, with queries served first, and speeds up the review query. (#1098)
- Bilingual translation sends only the finished paragraph on each update instead of the whole translation, and web reader highlight layout avoids recomputing on every render. (#1095)

### Fixes

- Backup and restore no longer fail as busy while WeRead sync, translation, or imports wait on the network. Quitting no longer hangs on stalled background work. (#1097)
- EPUB reading-memory search, thread reading, and reply links follow the assistant's readable range, so they no longer expose notes from unread chapters. (#1082)
- Replies to a thought deleted in another window are rejected and keep the draft. Switching assistants no longer drops a reply that has just arrived, and a single-book WeRead refresh during a full sync no longer loses new notes. (#1088, #1089, #1090)
- Assistant sessions no longer skip a message after the app exits mid-delivery, and retracting a comment in one discussion no longer affects another. Reader Q&A syncs across windows without overwriting newer replies, and database restore stops active assistant and reading-memory work first. (#1092, #1093, #1099)
- Web article import uses separate timeouts for direct fetching and browser rendering and retries empty single-page app shells with rendering. EPUBs with `%` in file paths import correctly, and import failures show specific reasons. (#1095)
- Diagnostic log entries written during log cleanup are no longer lost, and the agent log is capped at 10 MB. (#1094, #1095)

### Engineering

- Upgraded Effect to 4.1.4, Electron to 45.3.3, better-sqlite3 to 13.2.0, pnpm to 12.21.0, and Astro, Vite, DOMPurify, and other dependencies; refreshed third-party notices. Type-aware linting now uses tsrs, cutting median lint time from about 8 s to 3 s. (#1086, #1087)
- Added an offline exporter for reading-memory human review templates and a local task for emulated-AI debugging. (#1083, #1110)

## 0.18.0 - 2026-11-13

### Features

- Rebuilt the library as a bookshelf with book covers and collection crates. Drag books into a crate, pick items inside a collection, and browse pages with sliding transitions; empty collections explain how to add your first items. (#1054–#1061, #1074, #1075, #1077)
- Replaced the previous themes with light, dark, and system appearance. Existing choices retain their light or dark tone; settings and the theme switch now sit in the sidebar footer, while font size and reading width live in the reader toolbar. (#1032, #1045, #1053)
- Refreshed the sidebar, reader, settings, assistants, statistics, Reading Memory, and separate conversation windows with shared surface styles. Discussions use message bubbles, highlights use hand-drawn underlines, and numbered footnotes connect annotation cards to the text. (#1033–#1044, #1046, #1052, #1076)
- Opened WeRead's web reader inside Yomitomo as an optional setting. Revisit highlights in a compact reader or expand it to read; navigating in compact mode leaves the account's reading position unchanged. (#1050)
- Added an animated first-launch introduction with music, redesigned file import, and refreshed feedback sounds. Reader opening, book deletion, AI results, and top-center notifications now show the progress of the action. (#1031, #1056, #1062–#1068)
- Updated preset models and sized context and output limits per model, preventing thinking models from exhausting the old 4,096-token output cap before answering. Fixed cost estimates for Moonshot, Zhipu, and mainland DashScope. (#1072)
- Added Gemini 4 Hydrogen and Carbon presets with supported thinking levels and a 65,536-token output limit. The default Gemini model remains unchanged; Hydrogen's xhigh setting currently uses high while pi-ai adds transport support.

### Performance

- Released EPUB chapter documents after navigation and read compressed entries in larger chunks, reducing retained chapter memory and loading work for image-heavy books. (#1029)

### Fixes

- Restored navigation through distillation review suggestions, independently scrollable change previews, and links back to the source. Assistant citations show readable excerpts instead of internal paragraph IDs, including older replies; user-written text is preserved. (#1080)
- Forwarded keyboard shortcuts from EPUB body content to the reader, and restored window dragging from the gap above the content panel. (#1069, #1070, #1071)
- Ignored stale provider and WeRead connection-test results, prevented overlapping manual library sync, and followed the WeRead skill version requested by the gateway. (#1021, #1028, #1048)
- Fixed late theme saves and assistant errors affecting newer state, kept import progress visible when cancellation is refused, and reported app-lock failures. (#1022, #1024, #1027)
- Correctly ended failed assistant runs, tightened new-thought and organize-discussion retries, and indexed evidence added during the final background indexing pass. (#1023, #1025, #1026)
- Isolated keychain entries for isolated data directories so test or alternate profiles do not reuse the main profile's credentials. (#1051)

### Engineering

- Upgraded Electron to 45.2.3, Node.js to 24.22.3, pnpm to 12.18.0, Effect to 4.1.3, and pi to 1.5.2; updated dependencies, third-party notices, and undici security patches. (#1072, #1073, #1078)
- Kept tests focused on product and data guarantees, documented product boundaries, removed unused WeRead statistics fields, and added a preset-model release check. (#1020, #1030, #1049, #1072)
- Updated website previews, screenshots, and three-language help for the current desktop interface. (#1079)

## 0.17.0 - 2026-11-03

### Features

- Added the Blue Ink light theme, with cool white paper, fountain-pen blue, and pencil-drawn frames and rules across the library, settings, stats, Reading Memory, assistants, dialogs, and reader UI. Book content is left undecorated. (#1007)
- Redesigned the first-launch screen with a language switch and an example of a highlight, a thought, and an assistant reply. It explains that reading works without AI, and its import entries now cover AZW3 and MOBI. (#1006)
- Switching a card between annotation and distillation now plays a 3D card flip with a paper sound on publish. Stacked cards fan from the top corner, and committing a distillation on long annotation rails no longer stalls the reader. (#1008)
- Replaced the app icon and website logo, and redesigned the website with a new landing page, documentation layout, and 404 pages. Website font downloads shrink by 67–90%. (#1011, #1012)

### Performance

- Rendered PDF pages directly on canvas, cutting memory use by 24–27% when opening large PDFs and 24–35% while scrolling, and speeding up the first frame. (#999)
- Removed base64 images left in EPUB chapters imported by earlier versions. On a sample library, chapter data dropped from 53 MB to 4.4 MB, and turning pages in large books no longer inflates memory. (#1000)
- Imported up to three ebooks at once, cutting batch import time roughly in half. (#1018)
- Downloaded web article images concurrently, so one slow image no longer delays the rest; favicons time out after 3 seconds. (#1017)
- Read keychain secrets off the main thread, removed an extra keychain read from every assistant reply, and removed a model call made before each assistant thought. (#1014, #1015)
- Parallelized cache cleanup at startup, backup file hashing, and the first ebook open. (#1016)

### Fixes

- Fixed task model settings for existing users: tasks without their own model now follow the default model, show "Inherit default model", and assistants no longer report a missing route when only a default model is set. (#1005)
- Kept PDFs at the top of the first page when opening, so annotations near the top are visible immediately. (#1004)
- Smoothed annotation rail cards as they enter, leave, and move while scrolling, so dense pages no longer jump or flicker. (#1003)
- Made switching stacked annotation cards move only the swapped cards, and kept short back cards visible behind taller ones. (#1002)
- Made the reader table of contents retract when closing instead of turning translucent. (#1001)

### Engineering

- Moved renderer state into zustand stores, reducers, and TanStack Query, and restricted direct state and effect hooks in renderer code. (#983–#997)
- Upgraded Electron to 45.2.1, Node.js to 24.22.2, Effect to 4.1.1, and pi to 1.5.0, picked up patched undici releases, and turned off pi attribution headers on provider requests. (#979, #998, #1013)
- Sped up CI with parallel jobs and change-based skips, made oxlint suspicious and perf rules blocking, and added a packaged startup benchmark. (#978, #980, #1009)
- Tightened README and website wording. (#981, #982)

## 0.16.6 - 2026-10-21

### Fixes

- Upgraded Electron to 44.9.2 so the app no longer trusts the eMudhra intermediate certificate authorities whose private keys were compromised. Attackers holding those keys can no longer impersonate HTTPS services the app connects to, such as AI providers, WeRead sync, and the Windows update feed. (#976)

## 0.16.5 - 2026-10-17

### Features

- Assistants now keep a conversation memory for each document, so thread replies, highlight thoughts, and Reader Q&A build on earlier exchanges. They look up the outline, chapters, full-text search, Reading Memory, and discussion threads as needed. In EPUBs, a highlight opens its whole chapter, and questions without a selection stop at reading progress. (#971)
- Assistant replies keep running after a window closes and resume after restart, and assistants mentioned together reply in parallel. Text written before tool calls is kept, and each tool step is shown in discussions and Reader Q&A. The fast/deep execution mode setting is removed. (#971)
- Turned passages and discussions cited in replies into underlined links that move the reader to the passage or open the discussion. (#971)
- Distillation review continues the reviewer's conversation for the document, and the model can correct invalid review items instead of failing the review. (#972)
- Updated preset models to current releases, removed retired model IDs, and reorganized the local Reading Memory settings card. (#972)

### Fixes

- Applied thinking and temperature settings per model from the pi-ai catalog, so models such as Claude 5, Gemini 3.8, and GPT-6 no longer receive parameters they reject; temperature applies only when thinking is off. (#972)
- Made long provider model lists scroll instead of squeezing rows and clipping the footer. (#972)

### Engineering

- Moved assistant replies, distillation review, translation, reading judgment, mention routing, and connection tests onto pi-ai and pi-durable, removing the AI SDK tool-loop runtime and the legacy comment stream. (#971, #972)
- Removed unused annotation generation, agent review, reading context, and memory view code. (#972, #973)

## 0.16.4 - 2026-10-13

### Fixes

- Fixed EPUB annotation jumps during book opening, repeated-text anchors, and selections across line breaks; ignored PDF selection text that arrives after the selection changes. (#950, #951, #962)
- Prevented duplicate annotations from repeated save actions and kept translation annotations when retranslation fails before starting. (#956, #967)
- Fixed custom Anthropic proxy URLs and treated interrupted AI streams as failures; deep-to-fast fallback now discards the incomplete deep reply. (#952, #957)
- Applied assistant and visibility filters before limiting memory search results, and checked nearby duplicate thoughts before limiting matches. (#958)
- Preserved search highlight positions after case folding, including text whose lowercase form changes length. (#965)
- Counted annotations, discussions, and distillations on the day they happened, preserving historical activity and reading streaks when an article is reopened. (#953)
- Rejected WeRead sync results after the API key changes and retried the value that failed to save. (#964, #966)
- Prevented late model-list responses from overwriting provider edits or another provider's settings. (#968)
- Preserved legacy API keys when keyring migration is unavailable and stopped using old keyring credentials after key removal or backup restore. (#954)
- Closed discussion and distillation windows when the app locks, canceling the AI requests they started. (#949)
- Denied permission requests and popups from pages loaded for article import. (#948)
- Used full URL digests for new web article IDs to avoid collisions while keeping existing article IDs. (#959)
- Restored the mobile documentation sidebar and kept keyboard focus inside the website reading demo dialog. (#955, #960)

### Engineering

- Completed third-party notices for code shipped with the desktop app and checked them before release packaging. (#963)
- Aligned network and privacy documentation with telemetry, model pricing requests, and actual app lock behavior. (#961)
- Upgraded Electron to 44.7.0, pnpm to 12.11.2, and runtime/build dependencies and CI actions, retaining the model runtime versions required by installed Reading Memory models. (#969)

## 0.16.3 - 2026-10-09

### Performance

- Deferred startup modules and heavy import dependencies, bounded cover caches, and resized assistant images to reduce startup work and memory use. (#931, #932, #933, #942, #943)
- Reduced reader re-renders, article recomputation, and whole-document scans during text operations. (#934, #935)
- Replaced Reading Memory background polling with notifications and avoided repeated model hashing and search buffer copies. (#936, #937)
- Separated article bodies from metadata so saving reading progress no longer rewrites full book content; settings saves also avoid loading article summaries. (#938, #940)
- Preferred system CJK fonts for the interface and appended log lines with fewer file operations. (#939, #941)

### Fixes

- Preserved web reader text selections while annotations update. (#944)
- Fixed web article imports being rejected under fake-IP proxies such as Clash and Surge; private network articles also no longer require a separate setting. (#946)
- Restricted desktop packages to build outputs and runtime resources to avoid bundling unnecessary project files. (#930)

### Engineering

- Improved website search and download tracking, and migrated website and Worker deployments to the cf CLI. (#922, #926)
- Reduced test startup overhead, removed low-value tests, and cached CI tasks. (#923, #924, #925)
- Centralized shared dependency versions, consolidated project documentation, and removed unused selection routing and daily quote code. (#927, #928, #929, #945)

### Upgrade notes

- Back up your data before upgrading. This release migrates the database to reader level 4; v0.16.2 and earlier cannot open it afterward. To downgrade, restore a compatible backup made before upgrading. (#938)

## 0.16.2 - 2026-10-03

### Features

- Added complete backup and restore for the database, original ebooks and PDFs, and PDF thumbnails. Backups exclude API keys; restores verify file checksums and keep a safety backup. (#913)
- Replaced the welcome introduction with a first-reading guide that opens EPUB, PDF, or web imports directly. Reading and manual annotations still work without AI setup. (#910)
- Added one default model for reading, review, and translation, with optional per-task overrides. (#912)

### Performance

- Reduced repeated annotation card rendering and date formatting, and reused highlight elements when changing font size. (#920)
- Paused hidden library catalog queries while reading and removed a redundant initial query. (#915, #918)
- Moved ebook import parsing into a Worker and released idle local embedding processes to reduce main-process work and memory use. (#916, #917)
- Deferred annotation text map construction until fallback matching needs it. (#914)

### Fixes

- Canceling a translation now aborts the underlying model request. (#907)
- Failed WeRead sync batches cancel remaining requests instead of leaving them running. (#906)
- Clarified that library questions search saved reading records, excluding full document text and unpublished distillation drafts. (#911)

### Engineering

- Scoped background tasks and local inference with Effect to coordinate cancellation and cleanup. (#908, #909)
- Added library query and annotation card performance measurements to guide optimizations. (#918, #919, #920)

## 0.16.1 - 2026-10-01

### Features

- Added ShadLingo light and dark themes with pure white and deep blue reading paper. (#903)
- Added compact library and reader samples to theme and paper choices, so you can compare appearances before selecting. (#904)

### Fixes

- Fixed PDF engine loading in a Worker by resolving the WASM URL before loading, and restored the document loading indicator. (#903)
- Fixed light/dark category switching to restore the remembered reading paper instead of replacing it with the theme default. (#904)

### Engineering

- Upgraded Electron to 44.5.0, pnpm to 12.8.1, and runtime and build dependencies. (#902)

## 0.16.0 - 2026-10-01

### Features

- Switched macOS updates to Sparkle and added reading-themed DMG artwork. The first upgrade from an older version still downloads a full ZIP; after installation and restart, subsequent releases can use delta updates with full-package fallback. (#893)

### Performance

- Reused normalized text and offset maps for the current document to reduce repeated work when changing reader search queries. (#894)
- Moved the PDF engine into a Worker to reduce work on the UI thread. Opening a PDF prioritizes text from the current and neighboring pages; full-document text is prepared on demand for search and assistant actions that need it. (#895, #896)
- Bound temporary semantic search candidate lists to reduce Reading Memory query memory usage in large libraries. (#899)
- Cached fingerprinted website assets for a year to reduce downloads on repeat visits. (#890)

### Fixes

- Allowed readers to enter the app immediately on first launch without completing every onboarding page, with AI setup available later. (#897)
- Improved mobile website product previews and platform labels on download buttons. (#892)
- Clarified local reading data, remote AI requests, and database backup boundaries; corrected documentation to describe manual copying of individual entries instead of unsupported whole-book exports. (#898, #900)

### Engineering

- Upgraded Electron to 44.3.0, pnpm to 12.3.4, and runtime and build dependencies. (#889, #891)
- Added signed Sparkle feeds, delta release assets, and macOS update smoke tests while retaining ZIPs, blockmaps, and latest-mac.yml for older clients. (#893)

## 0.15.1 - 2026-09-05

### Features

- Added responsive decorative section backgrounds and tactile paper textures across the website hero, companion cards, article margins, and shared footer. (#882)
- Expanded scenario guides across English, Simplified Chinese, and Japanese with in-depth workflows for Readwise migration, local Ollama companions, Zotero academic research, and Obsidian knowledge graphs, upgraded for helpful content SEO. (#883)

### Performance

- Optimized website fonts and media loading: subsetted CJK web fonts dynamically to slash font bundle size by over 93%, provided responsive multi-density WebP screenshots and avatar variants, and added explicit image aspect dimensions to boost mobile LCP. (#882)

### Fixes

- Fixed blog and documentation sidebar visibility layers above the shared footer, keeping table of contents and reading progress visible when reaching page ends. (#882, #883)

### Engineering

- Upgraded Electron, pnpm (11.25.0), and runtime/build dependencies to secure releases with zero known vulnerabilities. (#886)
- Upgraded test runner to Vitest 5 and improved preload module test isolation. (#885)
- Scoped repository and desktop agent guidance to clarify main/renderer architecture boundaries. (#884)

## 0.15.0 - 2026-08-31

### Features

- Added Reading Memory: a local-first semantic evidence and retrieval system that projects notes and highlights into versioned embeddings, supporting direct model downloads from ModelScope and Hugging Face with isolated child-process inference. (#865–#870, #872, #880)
- Added scoped library questions with citation-bound judgments, allowing you to query across your reading notes and sources, verify claims against source excerpts, and hand off cited thoughts directly into conversation drafts. (#871, #873, #875)
- Added reading evidence relations across Web, EPUB, and PDF formats, connecting current reading selections to related evidence cards with accurate source jumping (including PDF coordinates) and explicit privacy consent. (#874)
- Added a blind judgment review flow to record append-only evidence evaluations and establish release quality gates with directional retrieval validation. (#876, #877, #878)
- Added privacy-friendly Umami visit tracking on the landing page. (#864)

### Performance

- Isolated native embedding inference in a dedicated child process, decoupled vector indexing from SQLite database leases, and capped batch sizes and bitmap allocations to keep reading and memory usage bounded. (#847, #848, #868, #870, #872)

### Fixes

- Serialized WeRead synchronization, preserved setting mutation order, applied saved credentials before draft resets, and reconfigured sync handlers cleanly after database restores. (#844, #855, #859, #862, #863)
- Bound chat requests and annotation updates strictly to their source article, preserved active text selections across reading-progress saves, and included recent conversation history. (#839, #840, #842, #852, #854, #873)
- Preserved catalog pages, filters, and imported sources across reimports and catalog edits, and fingerprinted complete ebook files to prevent collisions across editions. (#841, #845, #849, #850, #858)
- Guarded pending manual settings saves against draft resets, serialized provider additions and deletions, and restored interrupted translation sessions while matching the active target language. (#843, #846, #851, #853, #856)
- Guarded background work during database restores, recovered post-restore cleanup, and preserved active download state across update checks. (#838, #857, #860, #861)

### Engineering

- Built comprehensive release quality gates, directional retrieval benchmarks, blind judgment evaluation workflows, and isolated package test fixtures for Reading Memory. (#867, #870, #876, #877, #878)
- Optimized help documentation and scenario guides across English, Simplified Chinese, and Japanese. (#879)

## 0.14.1 - 2026-08-25

### Features

- Added Japanese across the desktop app, assistant personas, website, documentation, and release notes, with language switching available alongside Simplified Chinese and English. (#775)
- Added live background update progress with transferred size, total size, and speed in the update dialog and header; closing the dialog no longer hides download state, and differential downloads use stable sequential range requests. (#833)

### Performance

- Removed runtime reader CSS compaction, batched streaming deltas and model-price backfills, and reduced duplicate catalog queries so reading, streamed responses, and large-library refreshes do less repeated work. (#782, #791, #810, #818)

### Fixes

- Prevented stale distillation writes, resolved nested comment threads, validated reading-memory payloads, restored failed comment edits, kept chat activity timestamps in sync, reconciled failed reader persistence, and stopped recursive reader updates. (#776, #796, #798, #802, #805, #817, #834)
- Preserved database, settings, credentials, articles, catalog revisions, and active import dialogs across failed restore, save, delete, and migration paths; corrupt source content now reports an actionable error. (#794, #795, #800, #801, #803, #804, #806, #819, #820)
- Validated every invoke argument without changing schema parsing behavior, returned structured import errors, and allowed trusted inline-image assistant avatars across IPC. (#788, #797, #816, #835)

### Engineering

- Simplified ownership and lifecycle boundaries across import dialogs, reader formats, annotations, navigation, settings, the desktop store, IPC contracts, AI generation, distillation, and Library sessions. (#777–#780, #783–#787, #789–#790, #792, #799, #807–#809, #811–#815, #822–#830)
- Reorganized oversized test suites, replaced brittle source-string assertions, expanded real-SQLite coverage, and upgraded upstream dependencies. (#781, #793, #821, #831, #832)
- Updated native SQLite verification and macOS preparation for `better-sqlite3` prebuilt binaries, and moved native checks into the desktop build so release packaging failures surface in PR CI. (#837)

## 0.14.0 - 2026-07-31

### Features

- Made article identity and source reading explicit across web articles, ebooks, PDFs, and text imports, so translation, progress, and annotations stay attached to the same source as it moves through the app. (#732, #733, #736, #770)
- Deepened assistant task orchestration and unified the tool-loop entry point, keeping streamed work attached to the renderer that started it and making model enumeration bounded. (#738, #739, #755, #759, #772)

### Performance

- Paginated the SQLite catalog and reused lexical, chapter-prefix, text-range, and assistant indexes to reduce repeated scans in large libraries and long reading sessions. (#711, #712, #713, #726–#730, #761)
- Batched WeRead snapshot writes per chunk and split reader utilities so PDF and ebook paths do less unrelated work. (#742, #756)

### Fixes

- Kept PDF selections anchored while scrolling, showed newly imported text without requiring a restart, and opened the update prompt before loading its release note. (#760, #765, #766)
- Budgeted text-import and Kindle decoding work, validated event and stream IPC, authorized inbound IPC by window role, and made database restore lifecycle transitions explicit. (#751–#754, #709)
- Made asynchronous logger writes, source lifecycle changes, and credential replacement recoverable instead of leaving partial state after a failure. (#706–#708)

### Engineering

- Centralized desktop IPC descriptors, preload domains, article reconciliation, app-session ownership, and app-lock reads to narrow cross-layer contracts. (#714, #720, #725, #744, #758, #767, #768)
- Unified author identity, translation sessions, catalog item variants, annotation acceptance, and source-reader seams; removed unused package exports and migrated icons to Hugeicons. (#716, #718, #723, #735, #737, #740, #743, #745–#750, #771)
- Expanded desktop UI/E2E characterization around PDF translation, article memory persistence, and preload-facing behavior, and clarified the release gate documentation. (#757, #762–#764)

## 0.13.0 - 2026-07-20

### Features

- Added a Distillation library: a dedicated, searchable place that gathers every published distillation across your books into one read-only list, with full-text search, source context, and one tap back to the original annotation. (#663, #665)
- Added chapter-level bilingual reading to the EPUB reader, rendering the cached translation alongside the original text per chapter, reusing your existing translation provider and restoring automatically after a restart. (#664)
- Redesigned collection cards as fan-out covers: recent covers stack like a hand of cards and spread open on hover or focus, so mixed content inside a collection is easy to read at a glance. (#672)
- Refined feedback animations across the app: reading-progress now renders on the compositor for smoother scrolling, settings save feedback is a restrained entrance instead of an oversized bounce, and first-run empty states guide you in with a gentle reveal. (#666)

### Performance

- Restored a paged catalog so startup no longer loads the entire library at once, using a unified index and trigram search that stay responsive on large libraries. (#651)
- Sped up WeRead sync with parameter-safe batched detail inserts, and made large collections group members linearly instead of copying on every add. (#657, #655)
- Reduced reader work for large annotation rails, EPUB anchor resolution, and reading-context range lookups. (#654, #653, #652)

### Fixes

- Kept collection navigation in sync so switching scope no longer briefly shows the previous collection's contents. (#673)
- Restored localized import error details and card-menu states in the Library, and stopped the menu trigger from disappearing on focus change. (#667)
- Restored draft change detection so newer settings can be saved, and retried failed saves with the exact values from the failure. (#674)
- Serialized reading-progress writes and kept unsaved progress for retry after IPC failures, so progress is no longer lost. (#648)
- Required authoritative WeRead sync data before applying changes, so incomplete responses can no longer overwrite local notes. (#647)
- Throttled PIN verification with a shared cooldown to resist brute-force attempts. (#649)
- Validated external JSON responses from providers and pricing data before use, and patched vulnerable production dependencies. (#671, #658)

### Engineering

- Migrated the workspace to Effect v4, enforcing v4 runtime semantics and preserving typed failures. (#668, #669, #670)
- Hardened favicon fetching, coordinated credential deletion, and used fresh article snapshots with awaited annotation persistence across reader write paths. (#646, #650, #645, #644)
- Reorganized reader, AI, annotation, WeRead, IPC, and desktop store boundaries for clearer ownership and narrower writes. (#643, #659–#662, #675–#703)

## 0.12.0 - 2026-07-14

### Features

- Added an assistant execution-mode slider in model routing, letting you choose between fast responses and deeper tool-backed verification for reader annotations, follow-up questions, and co-reading tasks. (#618)
- Rebuilt collection-picker drag and drop with keyboard handles, localized announcements, and a button fallback, while keeping collection organization behavior consistent across input methods. (#616)
- Made the Library grid respond to its available content width, so cards and loading skeletons use the same layout from compact to wide windows. (#634)
- Refreshed the website with scroll-driven reveals, a localized mobile product preview, a clearer evidence-chain layout, and richer structured data for product and scenario pages. (#619, #632, #637, #638)

### Performance

- Simplified website reveal animations to reduce duplicated observers and animation work while preserving progressive enhancement. (#622)

### Fixes

- Hardened web-article imports against DNS rebinding and reserved-address bypasses by binding requests and rendered imports to validated IP addresses. (#623)
- Removed API key fragments from AI runtime logs; logs now record only the provider identity and whether credentials are configured. (#624)
- Made database restore atomic by validating a temporary copy before replacement, retaining a rollback snapshot, and reopening the previous database if switching fails. (#625)
- Kept reading statistics accurate when annotation details are not loaded by storing thought and discussion totals separately on article summaries. (#626)
- Made keyboard chat shortcuts open and close immediately, while pointer interactions retain interruptible panel motion. (#630)
- Improved reduced-motion behavior, muted-text contrast, keyboard skip navigation, and image layout stability on the website. (#631, #636, #640)

### Engineering

- Upgraded command-line typechecking to native TypeScript 7 while keeping the Astro website on TypeScript 6 until its compiler API supports TypeScript 7. (#615)
- Updated pnpm and workspace dependencies, fixed desktop resource-path resolution for Vite shared chunks, and added desktop E2E to the documented local CI gate. (#617, #627)
- Narrowed desktop IPC registrar dependencies, refreshed annotation data-flow documentation, clarified shell/library style ownership, simplified Library transitions, compacted the app header, and unified default theme surfaces around warm paper neutrals and a shared cinnabar accent. (#628, #629, #633, #635, #639, #641)

## 0.11.0 - 2026-07-05

### Features

- Added fan-stacked annotation cards with shuffle behavior, making dense annotation rails easier to scan while keeping overlapping notes reachable. (#590)

### Fixes

- Disabled telemetry heartbeats during automation so local and CI E2E runs do not send desktop heartbeat events. (#591)

### Engineering

- Added desktop UI harnesses, isolated E2E test data, and expanded E2E coverage for library import, reader navigation, annotations, progress, settings, AI, EPUB/PDF import, and responsive layouts. (#592–#605)
- Split the desktop renderer App shell, web source helpers, PDFium document logic, reader search navigation, and selection adjustment rules into shared, test-covered boundaries. (#606, #607, #610, #611, #612)
- Split reader conversation CSS, removed legacy style overrides, documented desktop style ownership, and decomposed article repository domains. (#608, #609, #613)

## 0.10.0 - 2026-06-28

### Features

- Added a Text content type to the Library. You can paste text directly or upload `.txt` / `.md` files (multiple at once). Import detects the encoding, infers a title and author for you to confirm, and renders Markdown YAML front matter as a metadata block at the top of the content. Text gets its own manuscript cover and can be filtered by type and added to collections. (#588)
- Added privacy boundary notices to import and model routing. The import dialog states that files stay on this device and are not uploaded, while model routing settings state that, once configured and used, the relevant content is sent to the endpoint you set. (#587)
- Added draggable endpoint handles to selections, so text selected in web articles, ebooks, and PDFs can be extended or shrunk from either end. (#584, #585, #586)
- Added ebook click-to-page hot zones, with smoother table-of-contents hover and jump navigation. (#565, #558, #559)
- Added an adaptive ebook spread layout, and the default PDF zoom now adapts to window width while reserving space for the annotation rail. (#556, #555)
- Added a localized production application menu on desktop whose items follow the system language. (#563)

### Performance

- Reduced reader rendering hotspots for smoother scrolling and interaction. (#564)
- Reduced repeated ebook pagination measurement work. (#557)

### Fixes

- Disabled double-click selection in article and PDF content, so page-turn taps no longer trigger word or paragraph selection. (#582, #583)
- Fixed wider covers being squeezed after a refresh; the cover ratio is now restored correctly from cached images. (#581)
- Hardened desktop security boundaries and locked the renderer store while the app is locked. (#567, #562)
- Routed dark reader colors through theme tokens, preserved the WeRead synckey with zero thoughts, and aligned update-dialog progress and triggers. (#561, #560, #554)

### Engineering

- Split the desktop store modules, refactored several sedimentation-window and reader components by responsibility, added tests for critical reader paths, and updated workspace dependencies. (#580, #569–#579, #568, #566)

## 0.9.2 - 2026-06-26

### Fixes

- Preserved production-minified search clear animation durations in the Library, so `1s` / `.4s` CSS values are interpreted as seconds instead of milliseconds and the clear dissolve no longer ends too early. (#552)

## 0.9.1 - 2026-06-25

### Features

- Reworked search and Ask affordances to use in-place morph and dissolve transitions: the reading-library search (main list and collections) and reader search gained dedicated clear actions, and the reader chat panel now shares a bottom-right morph with the Ask button, all reduced-motion-safe. (#541, #542, #544)

### Fixes

- Sped up restoring the last-read PDF page and let progress-slider jumps cancel a stale saved-page restore. (#549, #550)
- Broadcast article saves from sedimentation windows to the main window so Library summaries no longer go stale after distillation edits. (#548)
- Stabilized annotation-rail scrolling, kept web-translation drag selection visible, aligned the discussion mention-chip caret, and honored reduced motion in the source reader. (#547, #546, #538, #537)
- Kept the dock icon source consistent and soft-deleted reading memory (FTS rows and projections) for annotations and comments removed during a full article save. (#536, #535)
- Hardened telemetry heartbeat ingestion by rejecting non-JSON and oversized requests and constraining `clientDay` before writing Analytics Engine rows. (#545)

### Engineering

- Exposed app theme tone, split desktop style files, and switched annotation persistence to explicit save operations to reduce coupling. (#543, #539, #534)

## 0.9.0 - 2026-06-24

### Features

- Reworked the Library into one mixed reading list for web articles, ebooks, PDFs, WeRead items, and collections, with pinned items, session-aware type filters, richer empty states, multi-source add actions, collection cover previews, and import-completion motion. (#492, #493, #494, #495, #496, #499, #500, #515)
- Deepened distillation review and draft organization with single-pass structured streaming, organized discussion drafts, proposal validation, inline proposal previews, draft anchor highlighting, assistant mention chips, refined reader chat controls, and redesigned annotation/distillation cards. (#482, #485, #486, #488, #489, #491, #501, #520)
- Added automatic WeRead sync, clearer WeRead sync copy, provider model routing setup, automatic update checks with a persistent update entry, and an opt-out anonymous desktop heartbeat for active version/system distribution. (#506, #507, #483, #516, #510)
- Refreshed product presentation with the new brand mark, updated reader screenshots/help docs, the mobile docs TOC bottom sheet, and stronger keyboard/modal lifecycle behavior in the website masthead and reader demo. (#497, #519, #521, #490, #529, #530)

### Performance

- Reused lexical document frequencies in related-passage scoring to reduce repeated corpus scans. (#504)
- Reduced SQLite growth by deduplicating ebook content, avoiding repeated inline avatar storage, and adding database cleanup. (#512)
- Added Chromium cache maintenance and a 90-day log-retention default to keep long-running local data smaller. (#514, #511)

### Fixes

- Restored stable web-article translation selection and consumed reader focus navigation only once. (#481, #502)
- Kept failed assistant requests and WeRead settings reset timers from lingering in active or saving states. (#484, #517)
- Restored PDF highlight clicks linking back to annotation/distillation surfaces and cleaned long ebook titles while hiding pending page totals. (#513, #509, #508)
- Stabilized reader tooltip delay sharing, App Lock reduced-motion shimmer behavior, import-completion motion, and website reader-demo visual details. (#522, #526, #528, #498)

### Engineering

- Split reading-library home boundaries and source-reader web translation/debug boundaries to reduce cross-feature coupling. (#503, #505)
- Established shared popup and motion contracts across Base UI popups, page transitions, segmented controls, copy-icon swaps, inline composers, and reader-demo modals. (#523, #525, #527, #524, #531, #530)
- Tightened dev app lifecycle handling when the parent process exits, refreshed post-0.8.0 docs, and stabilized distillation sound assertions. (#487, #519, #518)

## 0.8.0 - 2026-06-20

### Features

- Added AZW3 and MOBI ebook import and reading alongside EPUB, including Kindle metadata, cover, chapter extraction, original source preservation, Foliate MOBI support, and text-based annotation location for Kindle content. (#473, #474)
- Improved Data Management settings with clearer local data, log, and database entries, log retention and clearing controls, and safer database backup and restore flows. (#458)
- Added a website FAQ section backed by shared bilingual data and FAQPage JSON-LD, and expanded structured data with Organization publisher information and screenshot URLs. (#479)

### Performance

- Made ebook pagination incremental, deferred PDF text indexing, avoided extra PDF source-buffer copies, and paginated the local article catalog for larger libraries. (#449, #447, #448, #469)
- Bounded reading-memory substring fallback and lazy-loaded assistant diagnostics trace details to keep long histories and trace views responsive. (#471, #472)
- Reduced packaged app size by tightening desktop build resources, using WOFF2 reading fonts, and compressing bundled assistant persona imagery. (#476)

### Fixes

- Hardened import and lock boundaries by blocking local/private-network article imports by default, limiting article HTML responses to 5MB, limiting oversized EPUB decompressed entries, preserving backup targets, and enforcing App Lock on guarded IPC. (#445, #442, #443, #444, #441)
- Kept reader state more stable across width changes and search interactions, including annotation layout recalculation and more responsive in-reader search. (#466, #465)
- Fixed library source counts, PDF header author overflow, update-check toast feedback, import success dialog timing, and the unsupported AZW3/MOBI annotation selector. (#475, #459, #468, #457, #477)

### Engineering

- Split IPC contract/schema fragments, preload API fragments, persistence boundaries, source reader wiring, settings draft state, reader style bundles, and assistant reading tools to reduce desktop coupling. (#454, #455, #451, #452, #456, #450, #453)
- Switched annotation persistence to single-row writes and retired provider key fallback behavior after keyring-backed provider storage became the only supported path. (#446, #461)
- Added Electron launch smoke coverage to CI, app-updater tests, CI-aligned `mise run check`, release-guide download worker checks, UI primitive status docs, and Astro 6.4.6. (#467, #463, #462, #464, #460, #470)

## 0.7.2 - 2026-06-17

### Features

- Added an optional app lock in Settings, including PIN setup, lock-screen unlock, secure keyring-backed PIN storage, and lock feedback sound. (#438)
- Added paragraph-level translation feedback for web articles so translated paragraphs show clearer state when translation results are applied. (#437)
- Improved reader table-of-contents navigation with active-section highlighting, automatic focus for the active item, and smoother TOC toggle animation. (#432, #434, #435)
- Routed website downloads and app update checks/assets through the Cloudflare download worker, including update manifests, release assets, blockmaps, and Analytics Engine event capture. (#430)
- Refined website loading and visual presentation with the indigo ink palette and optimized landing-page resource loading. (#427, #429)

### Fixes

- Stabilized reader chat streaming so in-flight assistant messages keep their session state and render consistently during updates. (#439)
- Kept the copy label visible after copying a selection so feedback does not disappear immediately after the copy action. (#431)

## 0.7.1 - 2026-06-17

### Fixes

- Fixed packaged desktop assistant avatars rendering as cropped `file://` text instead of images in reader chat, annotation discussion inputs, add-thought flows, and distillation review discussions.

## 0.7.0 - 2026-06-16

### Features

- Added desktop language switching, split app locale resources, bilingual website documentation, and localized assistant persona presentations so UI, docs, and assistant copy stay aligned for Chinese and English usage. (#324, #326, #327, #356, #374)
- Added persistent reader chat, in-reader full-text search, a unified floating toolbar, a redesigned article header, polished empty-note states, adaptive annotation layouts, smooth stacked annotation card switching, and unified selection highlight/underline emphasis. (#314, #315, #321, #322, #329, #330, #394, #418)
- Added bilingual web-article translation with cascade cleanup of related translation annotations on delete or retranslate, and enforced assistant response language near final prompts. (#407, #406, #414)
- Continued deepening annotation and discussion flows with inline selection-input actions, root-assistant reply routing, distillation draft and review-proposal UX, distillation transition motion, an ink-writing ceremony for add-thought runs, and assistant writing animations. (#251, #316, #323, #336, #337, #411, #420)
- Reworked Settings and Library information architecture with customizable library content sources, source-aware dialogs, direction-aware transitions, assistant usage in stats, the dusk indigo theme, and remembered paper tone selections; redesigned assistant card grids and profile detail dialogs, and moved setting descriptions into info tooltips. (#260, #261, #262, #263, #264, #274, #332, #349, #409)
- Added release-notes dialogs, local annotation writes, redesigned PDF/web media covers, and ebook import cover feedback; extended hand-drawn ink visuals to the reader paper picker and theme dialog, and replaced the brand subtitle with phonetic pronunciation. (#258, #273, #275, #382, #383, #384)
- Added unified toast feedback (including WeRead sync), sound-effect controls with volume, and audible/visual feedback for highlights, copy, library import/delete, distillation commits, and assistant thought playback. (#385, #386, #387, #389, #390, #403, #404, #412, #415, #393)
- Migrated AI, WeRead, article import, model pricing, inline images, and annotation memory flows to Effect orchestration, with validated desktop IPC inputs and structured IPC errors. (#265, #266, #267, #268, #269, #270, #271, #375, #376)
- Expanded the website with a reader-style landing page, blog scenario articles, and assistant header stickers. (#338, #346, #421)

### Performance

- Reused EPUB indexes, reading-memory views, and precomputed annotation-match context; pushed assistant summary aggregation to SQL; and optimized reading-memory queries plus article-repository batch operations. (#281, #279, #280, #298, #303, #305)
- Memoized Markdown rendering in the renderer to reduce repeated layout work in discussion and annotation cards. (#372)
- Deepened the article-source import lifecycle and source-reader workspace split to reduce state coupling during import, open, and cross-source reading. (#296, #301, #352, #396)

### Fixes

- Fixed Settings and Reader polish across settings surfaces, menu layout, titlebar text constraints, reader titlebar, annotation cards, assistant cards, and dialog close hit areas. (#311, #312, #320, #325, #328, #332, #344)
- Fixed reading-library list cards, web cover toolbar overlays, flat-cover progress bars, PDF cover ratios, PDF TOC overlay styling, and reader viewport height stability. (#254, #256, #292, #318, #319, #334, #341)
- Fixed annotation-rail grouping by geometry, dense-rail proximity to highlights, distillation card anchoring to the rail, annotation navigation state, and annotation delete surfaces. (#388, #392, #413, #417, #335, #419)
- Fixed discussion avatar spacing, the add-thought composer, assistant reply-queue animation, preserved disabled-assistant reply rules, and thought deletion sync on cards. (#252, #253, #272, #313, #333, #405, #419)
- Fixed assistant contributions missing from stats summaries, SQLite native-root isolation and runtime dependency packaging, article summary count scope, repeated memory-backfill retries, data-restore failure paths, and article import worker failure coverage. (#276, #277, #293, #299, #307, #308, #368, #416, #425)
- Sanitized web-article HTML with DOMPurify and Markdown before HTML injection, and enabled the renderer sandbox. (#350, #366, #367)
- Fixed website landing-page responsive layout and product-carousel horizontal scrolling. (#256, #347)
- Limited pronunciation triggers to the phonetic label and unified reader toolbar tooltip copy. (#408, #410)

### Engineering

- Split desktop main, renderer, source reader, settings, PDFium, reader shell, global CSS, and domain-scoped store normalizers. (#282, #284, #285, #286, #287, #288, #289, #296, #317, #400)
- Split shared/core/AI domain modules, assistant runtime, reading-context provider, stream IPC, and explicit public exports, with added runtime and import tests. (#290, #291, #297, #302, #303, #369, #371, #397, #398, #399, #401, #402)
- Migrated UI primitives to Base UI and removed Radix; aligned typography, theme tokens, semantic z-index, and reduced-motion preferences. (#339, #340, #342, #343, #357, #358, #359, #360, #361, #362, #363, #364)
- Replaced hold-to-delete with confirm dialogs; centralized date formatting; added E2E smoke baseline, store-normalizer, and IPC/agent tests. (#351, #373, #378, #380)
- Added workspace typecheck to CI; macOS release pipelines now sign, notarize, and validate notarized apps; added native-root verification, a PR template, and output-directory ignore rules. (#300, #306, #355, #422, #423, #424)
- Updated pnpm and dependencies and refreshed desktop module-path documentation. (#365, #379)

## 0.6.0 - 2026-06-01

### Features

- Added the reading memory foundation, writing paragraphs, selections, threads, and annotation memory from the reading process into local storage, then prioritizing existing reasoning chains in later assistant generation. (#166, #167, #168, #169, #170, #171, #172, #173, #174, #175, #176, #177, #178, #179)
- Upgraded the AI assistant runtime into a traceable tool-call flow with selection actions, thread replies, co-reading tool loops, invocation diagnostics, and a deep runtime migration to AI SDK. (#182, #183, #184, #185, #186, #187, #201, #202, #242)
- Upgraded annotation discussions into a standalone discussion window and insight flow, supporting assistant participation, insight drafts, review-assistant feedback, published insight cards, and insight statistics. (#225, #226, #227, #228, #229, #230, #231, #232, #235, #236, #237, #238, #241, #243, #248)
- Added the desktop theme contract, theme selector, and reader paper background controls to unify reading visuals across web articles, EPUBs, and PDFs while preserving original PDF page colors on dark paper. (#204, #205, #210, #211, #233, #234, #239)
- Improved reading library and import workflows with web article covers and progress, batch file import, polished import dialogs, card statistic tips, and cleaned PDF/EPUB display metadata. (#209, #216, #218, #219, #220, #221, #222, #223, #224)

### Performance

- Cached lexical related passages to reduce repeated related-passage retrieval during long-article and long-book co-reading. (#215)
- Optimized article import to avoid blocking UI responsiveness during imports. (#246)
- Skipped duplicate annotation memory backfills to avoid rerunning the same historical data migration after startup. (#212)

### Fixes

- Fixed PDF annotation anchors, list text overflow, PDF dark paper colors, EPUB arrow-key paging, and reader header dragging regressions. (#191, #199, #200, #239, #244)
- Fixed duplicate thoughts, thread memory sources, and tool-call stability issues in reading memory and the assistant runtime. (#180, #181, #188)
- Fixed reading library page-size persistence, WeRead detail covers, ebook chapter note counts, ebook header cover hover, and implicit annotation metadata inference. (#196, #206, #208, #214, #247)
- Polished annotation cards, assistant avatars, annotation actions, keyboard shortcut tooltips, cover hover, the About page, theme paper, and general UI interactions. (#190, #192, #193, #194, #195, #203, #245)

### Engineering

- Enabled type-aware linting and updated dependencies, extracted selection context utilities, migrated the deep runtime to AI SDK, and reduced duplicated runtime-boundary logic. (#189, #213, #242)
- Removed the old focus co-reading flow and trimmed native module files from desktop build artifacts to reduce release package redundancy. (#197, #249)
- Updated user documentation, website download sections, and third-party license notices so website version entry points match the desktop app's built-in open-source license information. (#217, #240, #249)

## 0.5.0 - 2026-05-26

### Features

- Added desktop PDF import and reading, including local PDF library import, outline support, selection, unified annotation visuals, assistant dock, and PDF-focused co-reading. (#122, #123, #124, #125, #130, #131, #133, #134)
- Added WeRead note sync, reading statistics, and API key setup guidance so WeRead insights can be brought into Yomitomo's local reading library. (#139, #140, #159)
- Completed more reading basics with keyboard paging, bundled reading fonts, and autosave status feedback for settings, making daily EPUB, PDF, and settings workflows more stable and visible. (#141, #145, #153)
- Changed the desktop article update flow to typed IPC and partial article patches, reducing disruption to reading state, settings drafts, and multi-window sync from full store replacement. (#117, #118, #119, #120, #121)

### Performance

- Optimized desktop startup, statistics page loading, secondary module preloading, and reduced full-store reads during imports. (#112, #113, #137, #142)
- Added indexes for EPUB context and indexed range queries to reduce repeated scan cost for long-book chapter location, context retrieval, and annotation generation. (#143, #161)
- Reduced reader annotation scans and layout work during scrolling, and added PDF open performance tracing to help locate large-document loading bottlenecks. (#115, #138, #144)

### Fixes

- Fixed PDF selection, outline behavior, annotation flow, and PDF thought expansion alignment. (#130, #136, #162)
- Fixed reader body font-size inheritance, external link opening, animation layout cost, medium-width annotation layout, and assistant menu clipping. (#110, #114, #116, #146, #160)
- Fixed the desktop profile dialog closing after save and a file import dialog regression risk, with related test coverage added. (#109, #155)

### Engineering

- Split desktop article summary records, store persistence, article settings, main IPC registration, file import dialogs, PDFium reader utilities, and source reader session boundaries to reduce coupling between the main process and reader. (#135, #147, #148, #149, #150, #151, #154, #156)
- Split shared type exports and reader-ui module boundaries, and centralized agent annotation actions to reduce cross-package import surface and duplicated action logic. (#152, #157, #158)
- Cleaned PDF.js dependencies and function-scope warnings, and added docs for reader interaction flow, agent theater data flow, and desktop store patch rules. (#127, #128, #129, #132)
- Added dev resource isolation, release proxy worker, website docs/changelog pages, and an animated logo experiment to improve release and website infrastructure. (#107, #108, #111, #126)

## 0.4.0 - 2026-05-21

### Features

- Added the desktop app update flow and connected the About page, onboarding page, and website download entry points to GitHub Release artifacts. (#51, #100, #101)
- Added the `apps/web` product website with the Yomitomo landing page, macOS / Windows download links, SEO metadata, sitemap, robots, and social preview images. (#94, #100, #101)
- Added data management to Settings, including opening the data directory, logs, and database file, backing up/restoring SQLite data, and showing clear prompts for incompatible database versions. (#93, #95, #96)
- Changed provider settings to store API keys securely, support explicitly viewing saved keys, fetch model lists, configure task routing, and simplify the model settings form. (#52, #97, #98, #99)
- Upgraded reader thoughts and discussions with selection `@assistant` routing, review-assistant comments, annotation discussion cards, floating outlines, dual note sidebars, and pending assistant states. (#78, #85, #90, #91, #102, #104)

### Changes

- Removed the post-reading output flow so the product focus converges on source anchors, thought threads, comment discussions, and assistant co-reading. (#76)
- Split the reading library into web article and EPUB ebook entry points, optimizing the home layout, return source, library cards, and EPUB import record size. (#54, #86, #87, #88)
- Further polished reader layout and interactions, including source reader layout, annotation connector lines, thought counts, co-reading controls, avatar hover, and thought input interactions. (#77, #83, #84, #89, #103, #105)

### Performance

- Reused DOM text indexes for EPUB reading to reduce repeated computation during paging, page updates, and annotation rendering. (#74, #79, #80)
- Optimized annotation hot paths, runtime import hotspots, and reading library article payload loading to reduce startup and interaction cost for large books and large libraries. (#81, #82, #92)

### Fixes

- Fixed EPUB annotation rendering, paging speed, page position restoration, page updates, and stacked annotation connector-line stability. (#72, #73, #74, #75, #79)
- Fixed provider name retention after API key deletion, dev database migration history retention, database compatibility error display, and target annotation ownership preservation. (#71, #93, #95, #103)
- Fixed lost source state after returning to the reading library, invisible pending assistant states, thought-input interaction details, and co-reading control states. (#84, #88, #104, #105)

### Engineering

- Split main app state, source bookcase, settings panels, reader components, annotation comment input, assistant annotation queue, agent runtime, provider settings, and EPUB runtime boundaries to reduce core UI and runtime complexity. (#53, #55, #56, #58, #60, #61, #63, #65, #66, #68, #69, #70)
- Extracted reading card workflow state, source agent request pipeline, and code health hotspot boundaries, and added a runtime performance hotspot audit document. (#57, #62, #64, #67, #82)

## 0.3.0 - 2026-05-15

### Features

- Added local EPUB import and reading to the desktop app, including import dialogs, cover and chapter metadata persistence, and opening ebooks through the Foliate reader. (#26, #27, #47)
- Added structured book indexes, paragraph-aware text anchors, and segment-level annotation tasks to the EPUB reading flow so annotations, highlights, and AI targets bind reliably to chapters, paragraphs, and segment ranges. (#28, #29, #34, #36)
- Added spoiler range control, reading context packaging, selection context, thread-first reply context, descriptor routing, and EPUB reading memory to AI co-reading to reduce context drift in long books. (#30, #31, #32, #33, #35, #37)
- Added same-chapter lexical related passages, an evaluation matrix, and long-segment splitting to EPUB co-reading to improve chapter routing, evidence recall, and long-paragraph co-reading stability. (#39, #40, #41)
- Added the assistant reading dock, scroll-edge blur, annotation navigation shortcuts, long-annotation collapse, and assistant dock animation to the reader. (#20, #21, #42, #43, #44)
- Added customizable selection copy and add-annotation shortcuts in settings, reused by both the web reader and EPUB reader. (#25)

### Performance

- Added EPUB performance metrics for import, indexing, annotation generation, and key reader steps. (#45)
- Reduced EPUB highlight recomputation to lower repeated compute cost during paging, scrolling, and annotation changes. (#46)

### Fixes

- Fixed embedded reader height, unstable focus in close-reading assistant controls, and excessive automatic annotations in short-article scenarios. (#22, #23, #24)
- Fixed reading library groups going out of sync after sort order changes. (#48)
- Corrected desktop third-party license notices and the production dependency list. (#49)

### Engineering

- Added the Turbo `typecheck` task to orchestrate TypeScript type checks across workspace packages. (#38)

## 0.2.0 - 2026-05-11

### Features

- Added URL-based web article import to the desktop reading library, with persisted body images during import and basic reader body typography. (#1)
- Added selection copy shortcuts, annotation action/type icons, and right-side annotation filters to the reader, making highlights, annotations, and evidence easier to scan. (#6, #8, #9)
- Made message send shortcuts configurable in settings and kept the behavior consistent across reader send, cancel, and prompt text. (#5, #11)
- Added asynchronous annotation type and reading intent inference for user annotations, and allowed `@assistant` messages to be split into multi-assistant task plans. (#13)
- Added the focused co-reading flow with chapter cards, manual assistant assignment, chapter messages, and article-analysis-based routing generation. (#14)

### Fixes

- Fixed persisted user annotation intent and shortcuts, restored shortcut hints, single-click annotation card expansion, and SubmitShortcutKeys component layout. (#7)
- Fixed provider editor select menus being covered by the dialog overlay in compact layouts. (#10)
- Fixed assistant reading chapters omitting the beginning of the body and shallow footer headings distorting chapter planning. (#12)
- Fixed overlong automatic annotation labels and user annotation comment restoration after merging focused co-reading. (#13, #14)
- Fixed lint/format tasks running as single root-level tasks instead of workspace-package-level orchestration. (#3)

### Documentation

- Updated development agent documentation for lint/format workflows, and cleaned Chrome extension references, privacy text, third-party notices, and distribution materials. (#2, #3)

### Miscellaneous

- Removed the Chrome extension workspace, runtime, desktop pairing bridge, and store assets so the product line converges on the desktop app. (#2)
- Added GitHub Actions CI to run lint, format check, tests, and build on PRs and pushes to main, with the check timezone pinned. (#4)

## 0.1.0 - 2026-05-10

Yomitomo's first release provided a local-first AI reading companion experience. The desktop app imported articles, saved reading data, managed LLM providers and reading assistants, and provided reading, annotation, and statistics workflows.

### Core Features

- Article reader: import articles and use reading view, outline, font size, content width, and the annotation sidebar.
- Highlights and annotations: select text to create highlights, add annotation types, continue comments, and maintain discussion threads.
- AI reading assistants: configure reading assistants so they can generate annotations or replies around the source text, selections, and discussions.
- Proactive close reading: select one or more assistants to orchestrate close reading and annotations for article chapters.
- Reading library: save article body text, original-source links, annotations, comments, and reading state.
- Reading statistics: produce local reading trends by article, annotation, and discussion insight.
- Local-first: reading data, provider configuration, and assistant configuration stay on the user's machine.

### Desktop App

- Built on Electron with reading library, settings, assistants, providers, statistics, and log views.
- Uses SQLite to store articles, annotations, comments, providers, and assistants.
- Supports OpenAI-compatible, OpenAI Responses, Anthropic, Gemini, and other LLM providers.
- Supports creating and managing reading assistants and review assistants, each connected to a specific provider and model.
- Supports reviewing and managing reading materials centrally in the desktop app.
- Supports review assistants for checking factual attribution, evidence chains, and coverage.
