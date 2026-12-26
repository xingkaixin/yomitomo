---
title: Release Notes
description: Yomitomo release notes.
sidebar:
  hidden: true
---

## 0.19.1

Released: 2026-12-26

- Added a unified overlay scrollbar system across desktop and docs, along with reader search match markers, conversation turn quick-jump rails, horizontal table scrollbars, and restrained number transitions with tabular alignment.
- Refined typography weights, optical sizing, and line measure across desktop and web, removed the top-right page ribbon decoration, shortened the assistant writing cue to a brief pencil sound, and softened highlight and distillation cues.
- Accelerated long-article search, EPUB/PDF reading, reading memory indexing and background scans, quick search, exact-URL local web article reuse, bulk deletion, WeRead sync, pricing refreshes, and idle animation CPU usage.
- Fixed the bilingual translation confirmation dialog layering, reader Q&A header and empty-state layout, recolored highlight reindexing, and large-library backfill limits; aligned DashScope `deepseek-v4.1-flash` output limits and upgraded Node 24.24.0, `pi-ai` 1.12.0, and workspace dependencies.

[View 0.19.1 release notes](/en/changelogs/v0-19-1/)

## 0.19.0

Released: 2026-12-21

- Added URL import recovery actions (Retry, interactive **Open in browser** capture with a clearable isolated session, and **Paste text** preserving the source URL), plus library multi-select mode with a floating bulk action bar for collections, pinning, and local deletion.
- Expanded reader shortcuts with modifier chords, per-action disabling, and a dedicated Reader Q&A shortcut; added keyboard (`Enter` / `Space`) and single-click activation to the App Lock slide handle and required current PIN verification when changing PIN.
- Accelerated bilingual translation (in-place DOM patching), reading stats (SQLite pre-aggregation), and full backups (worker sanitization and streamed asset I/O), added synthesized Web Audio interaction sounds for desktop and web, decluttered dense layouts, and improved keyboard accessibility.
- Improved `yomitomo.app` conversion and locale guides, aligned DashScope `glm-5.2` output limits with models.dev, and upgraded Electron 45.8.2, `pi-ai` 1.10.0, Astro 7.5.2, and transitive security overrides.

[View 0.19.0 release notes](/en/changelogs/v0-19-0/)

## 0.18.6

Released: 2026-12-13

- Added offline quick search (`Cmd/Ctrl+K`) across saved reading and library home actions to resume your latest unfinished read or revisit a quote directly.
- Replaced timed onboarding with an interactive offline sample reading (*A Night Walk at Chengtian Temple*), added "Find related" on saved highlights and discussion quotes, scoped published distillations by book or collection, and added round-trip evidence navigation from Ask Library citations.
- Added lightweight micro-interactions across the stats heatmap, reading-memory progress line, backup receipt, assistant halftone toggle, and discussion capsules, alongside wide narrow-layout, overflow, tooltip, and library-refresh fixes.
- Redesigned `yomitomo.app` around an interactive coastal reading demo, aligned Volcengine output limits with models.dev, and upgraded Electron 45.6.2, Effect 4.2.1, `pi-ai` 1.8.0, and security overrides.

[View 0.18.6 release notes](/en/changelogs/v0-18-6/)

## 0.18.5

Released: 2026-12-06

- Accelerated desktop performance across heavily annotated articles, cold startup, ebook background pagination and cross-chapter page turns, and large library catalog queries.
- Eliminated layout shifts across desktop, reader, and website surfaces, and fixed portaled reader toolbar popovers rendering behind article content.
- Redesigned the general settings volume slider, refined elastic entrance and exit motion across overlays and dialogs, and removed deprecated `gemini-4-argon` from the Gemini preset.
- Adapted the website for mobile Safari, touch devices, and PWA installation, and upgraded Electron 45.6.0, Effect 4.2.0, `pi-ai` 1.7.0, and workspace dependencies.

[View 0.18.5 release notes](/en/changelogs/v0-18-5/)

## 0.18.4

Released: 2026-11-29

- Fixed restoring minimized discussion windows from reader bookmark capsules on Windows so they reopen directly without hanging or slipping behind the main window.
- Kept the reading library status filter, sort selector, and add button horizontal on narrow windows instead of stacking vertically.
- Served installers and update feeds from Cloudflare R2 with GitHub Releases fallback, and improved website download CTAs, multilingual guides, and incremental test tooling.

[View 0.18.4 release notes](/en/changelogs/v0-18-4/)

## 0.18.3

Released: 2026-11-27

- Added Sign in with ChatGPT as an OAuth provider preset so you can use your ChatGPT account without an API key.
- Added model-aware thinking effort settings and updated preset models and output limits for Moonshot, DashScope, and Volcengine.
- Sped up desktop launch, library catalog queries, and EPUB loading and layout, and switched first-launch music to an audio track.
- Fixed the startup update check overwriting concurrent settings writes, upgraded Electron, Effect, and pi-ai, and refreshed website visuals and docs.

[View 0.18.3 release notes](/en/changelogs/v0-18-3/)

## 0.18.2

Released: 2026-11-21

- Fixed the library status filter, sort order, and page-size selectors displaying raw internal values instead of localized labels before opening.

[View 0.18.2 release notes](/en/changelogs/v0-18-2/)

## 0.18.1

Released: 2026-11-20

- Minimized discussion windows become bookmark capsules in the reader that dock to any corner.
- Added one-click highlights, ⌘F search, thought editing, per-highlight colors, and Markdown export.
- The library supports drag-and-drop import, sorting, and status filters; PDFs add page translation and a dark filter.
- Failed assistant replies can be retried, OpenRouter and Vercel AI Gateway presets are added, and PDF and database work is faster.

[View 0.18.1 release notes](/en/changelogs/v0-18-1/)

## 0.18.0

Released: 2026-11-13

- Rebuilt the library as a bookshelf with collection crates and unified light, dark, and system appearance.
- Added an embedded WeRead reader and refreshed onboarding, file import, motion, and sounds.
- Fixed distillation review navigation, readable citations, EPUB shortcuts, and chapter memory cleanup.
- Updated preset models and output limits, including Gemini 4 Hydrogen and Carbon.

[View 0.18.0 release notes](/en/changelogs/v0-18-0/)

## 0.17.0

Released: 2026-11-03

- Added the hand-drawn Blue Ink light theme and redesigned the first-launch screen, app icon, and website.
- Annotation and distillation cards flip; the annotation rail, stack switches, and table of contents move more smoothly.
- Large PDFs use about a third less memory, legacy EPUB data shrinks, and batch ebook imports take about half the time.
- Fixed task models not following the default model for existing users.

[View 0.17.0 release notes](/en/changelogs/v0-17-0/)

## 0.16.6

Released: 2026-10-21

- Upgraded Electron to 44.9.2 to stop trusting compromised eMudhra intermediate certificates, preventing impersonation of AI providers, WeRead sync, and the Windows update feed.

[View 0.16.6 release notes](/en/changelogs/v0-16-6/)

## 0.16.5

Released: 2026-10-17

- Assistants keep a conversation memory per document and look up the source, Reading Memory, and discussions as needed, following reading progress in EPUBs.
- Replies continue after a window closes and resume after restart; assistants reply in parallel and show their tool steps.
- Cited passages and discussions in replies become clickable links; the fast/deep execution mode setting is removed.
- Updated preset models and fixed thinking and temperature parameters for new models and scrolling in long model lists.

[View 0.16.5 release notes](/en/changelogs/v0-16-5/)

## 0.16.4

Released: 2026-10-13

- Fixed EPUB annotation anchors, selections across line breaks, and delayed PDF selection text.
- Prevented duplicate annotation saves, preserved notes when retranslation cannot start, and fixed AI stream errors.
- Fixed reading activity dates, WeRead sync, and stale responses overwriting provider settings.
- Fixed credential compatibility and app lock window cleanup, and restored the mobile docs sidebar.

[View 0.16.4 release notes](/en/changelogs/v0-16-4/)

## 0.16.3

Released: 2026-10-09

- Reduced startup work and memory used by cover caches and assistant images.
- Reduced repeated work in the reader, Reading Memory, and reading progress saves.
- Preserved text selections during annotation updates and allowed private network article imports.
- Back up before upgrading: v0.16.2 and earlier cannot open the migrated database.

[View 0.16.3 release notes](/en/changelogs/v0-16-3/)

## 0.16.2

Released: 2026-10-03

- Complete backups include the database and original ebooks and PDFs, with verified restore.
- Import directly from the first-reading guide and start AI setup with one default model.
- Reduced work for dense annotations, library queries, and ebook imports; idle local inference processes release memory.
- Fixed request cancellation for translation and failed WeRead sync, and clarified the scope of library questions.

[Read the 0.16.2 release notes](/en/changelogs/v0-16-2/)

## 0.16.1

Released: 2026-10-01

- Added ShadLingo light and dark themes with pure white and deep blue reading paper.
- Theme and paper choices show library and reader samples; switching light/dark categories restores the remembered paper correctly.
- Fixed PDF Worker loading failures and restored the document loading indicator.

[View 0.16.1 release notes](/en/changelogs/v0-16-1/)

## 0.16.0

Released: 2026-10-01

- Introduced Sparkle on macOS for delta updates in subsequent releases; the first upgrade from an older version still uses a full package.
- Moved PDF work into a Worker, prepared full text on demand, and reduced repeated search work and Reading Memory query memory usage.
- Enabled immediate entry on first launch, clarified privacy, backups, and manual copying, and improved mobile website previews.

[View 0.16.0 release notes](/en/changelogs/v0-16-0/)

## 0.15.1

Released: 2026-09-05

- Added paper-textured decorative backgrounds across the website and sliced font payload by 93% with dynamic CJK subsetting.
- Expanded in-depth reading scenario guides covering Zotero research, local Ollama companions, Readwise migration, and Obsidian graphs.
- Upgraded Electron, runtime, and Vitest tooling to secure releases, and fixed table-of-contents layering near page footers.

[View 0.15.1 release notes](/en/changelogs/v0-15-1/)

## 0.15.0

Released: 2026-08-31

- Added Reading Memory: local vector embeddings with isolated process inference, scoped library questions, and citation-bound judgments.
- Explore connected evidence directly from reading selections across Web, EPUB, and PDF, with source jumping and draft handoffs.
- Serialized WeRead sync, protected catalog pagination and filters across edits, and preserved text selections during progress saves.

[View 0.15.0 release notes](/en/changelogs/v0-15-0/)

## 0.14.1

Released: 2026-08-25

- Added Japanese across the desktop app, assistant personas, website, and documentation, with switching between three interface languages.
- Update downloads continue in the background while the dialog and header keep size and speed visible.
- Fixed recursive reader updates, annotation and persistence failures, and lost Library import, delete, and query state.

[View 0.14.1 release notes](/en/changelogs/v0-14-1/)

## 0.14.0

Released: 2026-07-31

- Article identity and source reading are now explicit across web articles, ebooks, PDFs, and text imports, keeping translations, progress, and annotations attached to the right source.
- Assistant task orchestration is deeper and streamed work stays with its originating window; paged catalog and reused indexes make large libraries and long reading sessions lighter.
- Fixed PDF selection while scrolling, text imports that needed a restart, update-dialog timing, and import, Kindle-decoding, and IPC safety boundaries.

[View 0.14.0 release notes](/en/changelogs/v0-14-0/)

## 0.13.0

Released: 2026-07-20

- A new Distillation library gathers every published distillation into one searchable list, with full-text search and a jump back to the source annotation.
- The EPUB reader adds chapter-level bilingual reading alongside the original text, restoring automatically after a restart.
- Collection cards become fan-out covers that spread open on hover or focus, and app feedback animations feel smoother and more restrained.
- A paged catalog keeps large libraries responsive at startup, plus fixes for collection navigation, import feedback, progress saving, and PIN throttling.

[View 0.13.0 release notes](/en/changelogs/v0-13-0/)

## 0.12.0

Released: 2026-07-14

- Assistant execution mode can switch between fast responses and deeper verification across annotations, follow-ups, and co-reading.
- Collection organization gains keyboard drag and drop with announcements, and the Library grid adapts to available width.
- Database restore is now atomic and recoverable, while web imports and API-key logging have tighter security boundaries.
- The default theme aligns around warm paper and cinnabar; the website adds a mobile product preview, scroll motion, and accessibility improvements.

[View 0.12.0 release notes](/en/changelogs/v0-12-0/)

## 0.11.0

Released: 2026-07-05

- Annotation cards gain fan-stacked shuffle behavior so dense rails are easier to scan.
- Automation runs no longer send real telemetry heartbeats.
- Desktop E2E coverage now spans library import, reader navigation, annotations, progress, settings, AI, EPUB/PDF import, and responsive layouts.
- Reader, PDFium, web source, style, and article repository boundaries were split to reduce future change risk.

[View 0.11.0 release notes](/en/changelogs/v0-11-0/)

## 0.10.0

Released: 2026-06-28

- The Library adds a Text type: paste text or upload `.txt` / `.md`, with a manuscript cover, type filter, and collection support.
- Selections gain draggable endpoint handles, and import and model routing show privacy boundary notices.
- Ebook click-to-page hot zones and adaptive spread layout, with PDF default zoom adapting to window width.
- Disabled double-click selection, fixed covers being squeezed after a refresh, and hardened desktop security boundaries.

[View 0.10.0 release notes](/en/changelogs/v0-10-0/)

## 0.9.2

Released: 2026-06-26

- Fixed Library search clear duration parsing in production builds, so the dissolve transition no longer ends too early.
- This is a patch release for the Library search experience.

[View 0.9.2 release notes](/en/changelogs/v0-9-2/)

## 0.9.1

Released: 2026-06-25

- Library and reader search gained clear actions, and the Ask panel now uses in-place morph and dissolve transitions.
- Last-read PDF page restore is faster and steadier, and Library summaries sync right after distillation edits.
- Fixed annotation-rail scrolling, web-translation drag selection, mention-chip caret alignment, and leftover reading memory after deletion.

[View 0.9.1 release notes](/en/changelogs/v0-9-1/)

## 0.9.0

Released: 2026-06-24

- The Library is now a mixed list across content types, with collections, pinned items, session-aware type filters, and fuller empty states.
- Distillation review now streams structured suggestions that can be previewed, accepted, or dismissed in the draft.
- WeRead can sync automatically, the app can check for updates automatically, and local storage, cache maintenance, and reader details are steadier.

[View 0.9.0 release notes](/en/changelogs/v0-9-0/)

## 0.8.0

Released: 2026-06-20

- Added AZW3/MOBI ebook import and reading, with better annotation location for Kindle content.
- Made large libraries, ebook pagination, PDF opening, and assistant diagnostics feel lighter.
- Hardened web import, EPUB decompression, App Lock, and database backup boundaries while clarifying Data Management settings.

[View 0.8.0 release notes](/en/changelogs/v0-8-0/)

## 0.7.2

Released: 2026-06-17

- Added App Lock so a PIN can protect the local reading workspace and be managed from Settings.
- Improved paragraph translation feedback, active table-of-contents focus, and smoother TOC toggle motion.
- Routed website downloads and app updates through the Cloudflare download worker with download/update analytics.

[View 0.7.2 release notes](/en/changelogs/v0-7-2/)

## 0.7.1

Released: 2026-06-17

- Fixed packaged assistant avatars rendering as `file://` text instead of images.
- Covers reader chat, annotation discussion inputs, add-thought flows, and distillation review discussions.

[View 0.7.1 release notes](/en/changelogs/v0-7-1/)

## 0.7.0

Released: 2026-06-16

- Language switching, reader chat/search, bilingual web-article translation, unified toasts and sound effects, hand-drawn theme visuals.
- Deeper distillation and discussion motion; reworked Settings and Library IA; signed and notarized macOS releases.
- HTML sanitization and renderer sandbox; fixes for annotation rail, stats, imports, and more.

[View 0.7.0 release notes](/en/changelogs/v0-7-0/)

## 0.6.0

Released: 2026-06-01

- Added the reading memory foundation and traceable AI assistant tool runtime.
- Added annotation discussion windows, distillation flow, distilled cards, and review assistant feedback.
- Improved reader paper themes, library import, license notices, and desktop package size.

[View 0.6.0 release notes](/en/changelogs/v0-6-0/)

## 0.5.0

Released: 2026-05-26

- Added PDF import and reading, including outlines, selection, annotations, assistant dock, and focused PDF co-reading.
- Added WeRead note sync, reading stats, and API key setup docs.
- Improved startup, stats, EPUB index queries, and annotation scrolling performance.

[View 0.5.0 release notes](/en/changelogs/v0-5-0/)

## 0.4.0

Released: 2026-05-21

- Added the desktop app update flow and product website.
- Improved provider settings, reader discussion experience, and data management.
- Optimized EPUB reading, annotation hot paths, and library loading performance.

[View 0.4.0 release notes](/en/changelogs/v0-4-0/)

## 0.3.0

Released: 2026-05-15

- Added local EPUB import and reading.
- Added EPUB reading context, anchors, and AI co-reading.
- Improved EPUB highlights, pagination, and reader interactions.

[View 0.3.0 release notes](/en/changelogs/v0-3-0/)

## 0.2.0

[View 0.2.0 release notes](/en/changelogs/v0-2-0/)

## 0.1.0

[View 0.1.0 release notes](/en/changelogs/v0-1-0/)
