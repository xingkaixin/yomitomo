# Third Party Notices

This file lists third-party packages, Go modules, Rust crates, vendored components, and bundled fonts distributed with Yomitomo Desktop.
It is generated from pnpm, Go, Cargo, vendor upstream, and bundled font metadata with:

```bash
pnpm licenses:generate
```

The project source code is licensed under MIT. Third-party packages, Go modules, Rust crates, vendored components, and bundled fonts remain under their own licenses.

pnpm packages are the dependency closures of:

- `@yomitomo/desktop` dependencies and the devDependencies bundled into the app
- the `dependencies` of workspace packages matched by `@yomitomo/desktop...`

Go modules are the linked dependency closures of `apps/desktop/cmd/yomitomo` across macOS (`darwin/arm64`) and Windows (`windows/amd64`).

Rust crates are the normal and build dependency closures of `apps/desktop/native/yomitomo-embed`.

Desktop devDependencies used only to build or test the app are excluded:

- `@tailwindcss/postcss`
- `@vitejs/plugin-react`
- `postcss`
- `vite`
- `vitest`

Type declarations and the TypeScript compiler are excluded wherever they appear:

- `@types/*`
- `@cloudflare/workers-types`
- `typescript`

Vendored components are discovered from:

- `apps/desktop/src/renderer/src/vendor/*/UPSTREAM.md`

Bundled font notices are discovered from:

- `apps/desktop/resources/licenses/fonts/THIRD_PARTY_FONT_NOTICES.md`

## License Summary

| License | Packages |
| --- | ---: |
| (BSD-2-Clause AND MIT) | 1 |
| (MIT OR Apache-2.0) AND Unicode-3.0 | 1 |
| (MIT OR CC0-1.0) | 1 |
| (MPL-2.0 OR Apache-2.0) | 1 |
| 0BSD | 1 |
| Apache-2.0 | 16 |
| Apache-2.0 OR MIT | 19 |
| Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT | 2 |
| BSD-2-Clause | 8 |
| BSD-2-Clause OR Apache-2.0 OR MIT | 2 |
| BSD-3-Clause | 11 |
| BSL-1.0 | 1 |
| ISC | 18 |
| MIT | 172 |
| MIT AND ISC AND BSD-3-Clause | 1 |
| MIT OR Apache-2.0 | 83 |
| MIT OR Apache-2.0 OR LGPL-2.1-or-later | 1 |
| MPL-2.0 | 1 |
| OFL-1.1 | 11 |
| Unicode-3.0 | 18 |
| Unlicense OR BSD-3-Clause | 1 |
| Unlicense OR MIT | 6 |
| Zlib | 2 |
| Zlib OR Apache-2.0 OR MIT | 2 |

## Packages

| Package | Versions | License | Homepage |
| --- | --- | --- | --- |
| @babel/helper-string-parser | 7.29.20 | MIT | [link](https://babel.dev/docs/en/next/babel-helper-string-parser) |
| @babel/helper-validator-identifier | 7.29.20 | MIT | [link](https://github.com/babel/babel#readme) |
| @babel/parser | 7.29.21 | MIT | [link](https://babel.dev/docs/en/next/babel-parser) |
| @babel/runtime | 8.1.8 | MIT | [link](https://babel.dev/docs/en/next/babel-runtime) |
| @babel/types | 7.29.20 | MIT | [link](https://babel.dev/docs/en/next/babel-types) |
| @base-ui/react | 1.10.0 | MIT | [link](https://base-ui.com) |
| @base-ui/utils | 0.6.0 | MIT | [link](https://github.com/mui/base-ui#readme) |
| @date-fns/tz | 1.5.0 | MIT | [link](https://github.com/date-fns/date-fns#readme) |
| @descript/web-audio-js | 0.15.3-patched.6 | MIT | [link](https://github.com/descriptinc/web-audio-js/) |
| @dnd-kit/abstract | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @dnd-kit/collision | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @dnd-kit/dom | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @dnd-kit/geometry | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @dnd-kit/react | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @dnd-kit/state | 0.5.4 | MIT | [link](https://github.com/clauderic/dnd-kit#readme) |
| @embedpdf/core | 2.15.1 | MIT |  |
| @embedpdf/engines | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs/engines/introduction) |
| @embedpdf/fonts-arabic | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-hebrew | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-jp | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-kr | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-latin | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-sc | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/fonts-tc | 1.0.0 | OFL-1.1 | [link](https://www.embedpdf.com/docs) |
| @embedpdf/models | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/pdfium | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs/pdfium/introduction) |
| @embedpdf/plugin-bookmark | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-document-manager | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-interaction-manager | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-render | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-scroll | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-selection | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-viewport | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/plugin-zoom | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @embedpdf/utils | 2.15.1 | MIT | [link](https://www.embedpdf.com/docs) |
| @floating-ui/core | 1.8.1 | MIT | [link](https://floating-ui.com) |
| @floating-ui/dom | 1.8.1 | MIT | [link](https://floating-ui.com) |
| @floating-ui/react-dom | 2.1.10 | MIT | [link](https://floating-ui.com/docs/react-dom) |
| @floating-ui/utils | 0.2.13 | MIT | [link](https://floating-ui.com) |
| @hugeicons/core-free-icons | 4.5.2 | MIT | [link](https://hugeicons.com) |
| @hugeicons/react | 1.1.11 | MIT | [link](https://hugeicons.com) |
| @jridgewell/gen-mapping | 0.3.13 | MIT | [link](https://github.com/jridgewell/sourcemaps/tree/main/packages/gen-mapping) |
| @jridgewell/remapping | 2.3.5 | MIT | [link](https://github.com/jridgewell/sourcemaps/tree/main/packages/remapping) |
| @jridgewell/resolve-uri | 3.1.3 | MIT | [link](https://github.com/jridgewell/resolve-uri#readme) |
| @jridgewell/sourcemap-codec | 1.6.0 | MIT | [link](https://github.com/jridgewell/sourcemaps/tree/main/packages/sourcemap-codec) |
| @jridgewell/trace-mapping | 0.3.31 | MIT | [link](https://github.com/jridgewell/sourcemaps/tree/main/packages/trace-mapping) |
| @mixmark-io/domino | 2.3.0 | (BSD-2-Clause AND MIT) | [link](https://github.com/mixmark-io/domino#readme) |
| @mozilla/readability | 0.6.0 | Apache-2.0 | [link](https://github.com/mozilla/readability) |
| @preact/signals-core | 1.15.0 | MIT | [link](https://preactjs.com) |
| @reduxjs/toolkit | 2.17.0 | MIT | [link](https://redux-toolkit.js.org) |
| @standard-schema/spec | 1.1.0 | MIT | [link](https://standardschema.dev) |
| @standard-schema/utils | 0.3.0 | MIT | [link](https://github.com/standard-schema/standard-schema#readme) |
| @sveltejs/acorn-typescript | 1.0.13 | MIT | [link](https://github.com/sveltejs/acorn-typescript#readme) |
| @tanstack/hotkeys | 1.1.0 | MIT | [link](https://tanstack.com/hotkeys) |
| @tanstack/query-core | 5.109.0 | MIT | [link](https://tanstack.com/query) |
| @tanstack/react-hotkeys | 1.1.0 | MIT | [link](https://tanstack.com/hotkeys) |
| @tanstack/react-query | 5.109.0 | MIT | [link](https://tanstack.com/query) |
| @vue/compiler-core | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/compiler-core#readme) |
| @vue/compiler-dom | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/compiler-dom#readme) |
| @vue/compiler-sfc | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/compiler-sfc#readme) |
| @vue/compiler-ssr | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/compiler-ssr#readme) |
| @vue/reactivity | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/reactivity#readme) |
| @vue/runtime-core | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/runtime-core#readme) |
| @vue/runtime-dom | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/runtime-dom#readme) |
| @vue/server-renderer | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/server-renderer#readme) |
| @vue/shared | 3.5.48 | MIT | [link](https://github.com/vuejs/core/tree/main/packages/shared#readme) |
| @xmldom/xmldom | 0.9.12 | MIT | [link](https://github.com/xmldom/xmldom) |
| acorn | 8.19.2 | MIT | [link](https://github.com/acornjs/acorn) |
| adm-zip | 0.6.1 | MIT | [link](https://github.com/cthackers/adm-zip) |
| aria-query | 5.3.1 | Apache-2.0 | [link](https://github.com/A11yance/aria-query#readme) |
| audio-type | 1.0.2 | MIT | [link](https://github.com/hemanth/audio-type#readme) |
| axobject-query | 4.1.0 | Apache-2.0 | [link](https://github.com/A11yance/axobject-query#readme) |
| biquad-coeffs-webaudio | 1.2.0 | MIT | [link](https://mohayonao.github.io/biquad-coeffs/) |
| biquad-coeffs-webaudio-v1 | 1.2.0 | MIT | [link](https://github.com/mohayonao/biquad-coeffs/) |
| biquad-coeffs-webaudio-v2 | 1.2.0 | MIT | [link](https://github.com/mohayonao/biquad-coeffs/) |
| boolbase | 2.0.0 | ISC | [link](https://github.com/fb55/boolbase) |
| boolean | 3.2.0 | MIT | [link](https://github.com/thenativeweb/boolean#readme) |
| cargo:ahash | 0.8.17 | MIT OR Apache-2.0 | [link](https://github.com/tkaitchuck/ahash) |
| cargo:aho-corasick | 1.1.5 | Unlicense OR MIT | [link](https://github.com/BurntSushi/aho-corasick) |
| cargo:allocator-api2 | 0.2.22 | MIT OR Apache-2.0 | [link](https://github.com/zakarumych/allocator-api2) |
| cargo:anes | 0.1.6 | MIT OR Apache-2.0 | [link](https://github.com/zrzka/anes-rs) |
| cargo:anstyle | 1.0.15 | MIT OR Apache-2.0 | [link](https://github.com/rust-cli/anstyle) |
| cargo:arbitrary-chunks | 0.4.1 | Apache-2.0 OR MIT | [link](https://github.com/Nessex/arbitrary-chunks) |
| cargo:autocfg | 1.5.2 | Apache-2.0 OR MIT | [link](https://github.com/cuviper/autocfg) |
| cargo:base64 | 0.13.1, 0.22.1 | MIT OR Apache-2.0 | [link](https://github.com/marshallpierce/rust-base64) |
| cargo:bit-set | 0.8.0 | Apache-2.0 OR MIT | [link](https://github.com/contain-rs/bit-set) |
| cargo:bit-vec | 0.8.0 | Apache-2.0 OR MIT | [link](https://github.com/contain-rs/bit-vec) |
| cargo:bitcannon | 0.1.1 | Apache-2.0 | [link](https://github.com/huggingface/tokenizers) |
| cargo:bitflags | 2.13.2 | MIT OR Apache-2.0 | [link](https://github.com/bitflags/bitflags) |
| cargo:bitvec | 1.1.1 | MIT | [link](https://bitvecto-rs.github.io/bitvec) |
| cargo:block-pseudorand | 0.1.2 | Apache-2.0 OR MIT | [link](https://crates.io/crates/block-pseudorand) |
| cargo:bumpalo | 3.20.4 | MIT OR Apache-2.0 | [link](https://github.com/fitzgen/bumpalo) |
| cargo:bytemuck | 1.25.2 | Zlib OR Apache-2.0 OR MIT | [link](https://github.com/Lokathor/bytemuck) |
| cargo:byteorder | 1.5.1 | Unlicense OR MIT | [link](https://github.com/BurntSushi/byteorder) |
| cargo:cast | 0.3.0 | MIT OR Apache-2.0 | [link](https://github.com/japaric/cast.rs) |
| cargo:cc | 1.16.0 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/cc-rs) |
| cargo:cfg-if | 1.0.5 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/cfg-if) |
| cargo:chacha20 | 0.10.2 | MIT OR Apache-2.0 | [link](https://github.com/RustCrypto/stream-ciphers) |
| cargo:chiapos-chacha8 | 0.1.0 | Apache-2.0 OR MIT | [link](https://crates.io/crates/chiapos-chacha8) |
| cargo:ciborium | 0.2.2 | Apache-2.0 | [link](https://github.com/enarx/ciborium) |
| cargo:ciborium-io | 0.2.2 | Apache-2.0 | [link](https://github.com/enarx/ciborium) |
| cargo:ciborium-ll | 0.2.2 | Apache-2.0 | [link](https://github.com/enarx/ciborium) |
| cargo:clap | 4.6.10 | MIT OR Apache-2.0 | [link](https://github.com/clap-rs/clap) |
| cargo:clap_builder | 4.6.10 | MIT OR Apache-2.0 | [link](https://github.com/clap-rs/clap) |
| cargo:clap_lex | 1.1.2 | MIT OR Apache-2.0 | [link](https://github.com/clap-rs/clap) |
| cargo:colored | 3.1.1 | MPL-2.0 | [link](https://github.com/mackwic/colored) |
| cargo:cpufeatures | 0.3.2 | MIT OR Apache-2.0 | [link](https://github.com/RustCrypto/utils) |
| cargo:criterion | 0.5.1 | Apache-2.0 OR MIT | [link](https://bheisler.github.io/criterion.rs/book/index.html) |
| cargo:criterion-plot | 0.5.0 | MIT OR Apache-2.0 | [link](https://github.com/bheisler/criterion.rs) |
| cargo:crossbeam-deque | 0.8.8 | MIT OR Apache-2.0 | [link](https://github.com/crossbeam-rs/crossbeam/tree/master/crossbeam-deque) |
| cargo:crossbeam-epoch | 0.9.21 | MIT OR Apache-2.0 | [link](https://github.com/crossbeam-rs/crossbeam/tree/master/crossbeam-epoch) |
| cargo:crossbeam-utils | 0.8.23 | MIT OR Apache-2.0 | [link](https://github.com/crossbeam-rs/crossbeam/tree/master/crossbeam-utils) |
| cargo:crunchy | 0.2.4 | MIT | [link](https://github.com/eira-fransham/crunchy) |
| cargo:dary_heap | 0.3.9 | MIT OR Apache-2.0 | [link](https://github.com/hanmertens/dary_heap) |
| cargo:displaydoc | 0.2.7 | MIT OR Apache-2.0 | [link](https://github.com/yaahc/displaydoc) |
| cargo:either | 1.19.0 | MIT OR Apache-2.0 | [link](https://github.com/rayon-rs/either) |
| cargo:equivalent | 1.0.3 | Apache-2.0 OR MIT | [link](https://github.com/indexmap-rs/equivalent) |
| cargo:errno | 0.3.15 | MIT OR Apache-2.0 | [link](https://github.com/lambda-fairy/rust-errno) |
| cargo:fancy-regex | 0.19.2 | MIT | [link](https://github.com/fancy-regex/fancy-regex) |
| cargo:fastrand | 2.5.0 | Apache-2.0 OR MIT | [link](https://github.com/smol-rs/fastrand) |
| cargo:find-msvc-tools | 0.1.18 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/cc-rs) |
| cargo:foldhash | 0.2.0 | Zlib | [link](https://github.com/orlp/foldhash) |
| cargo:funty | 2.0.0 | MIT | [link](https://github.com/myrrlyn/funty) |
| cargo:futures-core | 0.3.34 | MIT OR Apache-2.0 | [link](https://rust-lang.github.io/futures-rs) |
| cargo:futures-task | 0.3.34 | MIT OR Apache-2.0 | [link](https://rust-lang.github.io/futures-rs) |
| cargo:futures-util | 0.3.34 | MIT OR Apache-2.0 | [link](https://rust-lang.github.io/futures-rs) |
| cargo:fxhash | 0.2.1 | Apache-2.0 OR MIT | [link](https://github.com/cbreeden/fxhash) |
| cargo:getrandom | 0.4.4 | MIT OR Apache-2.0 | [link](https://github.com/rust-random/getrandom) |
| cargo:half | 2.7.1 | MIT OR Apache-2.0 | [link](https://github.com/VoidStarKat/half-rs) |
| cargo:hashbrown | 0.16.1 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/hashbrown) |
| cargo:hermit-abi | 0.5.3 | MIT OR Apache-2.0 | [link](https://github.com/hermit-os/hermit-rs) |
| cargo:hifijson | 0.5.1 | MIT | [link](https://github.com/01mf02/hifijson) |
| cargo:icu_collections | 2.3.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_locale_core | 2.4.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_normalizer | 2.3.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_normalizer_data | 2.3.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_properties | 2.3.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_properties_data | 2.3.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:icu_provider | 2.4.0 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:is-terminal | 0.4.17 | MIT | [link](https://github.com/sunfishcode/is-terminal) |
| cargo:itertools | 0.10.5, 0.15.0 | MIT OR Apache-2.0 | [link](https://github.com/rust-itertools/itertools) |
| cargo:itoa | 1.0.19 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/itoa) |
| cargo:js-sys | 0.3.108 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen/) |
| cargo:libc | 0.2.192 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/libc) |
| cargo:libloading | 0.9.1 | ISC | [link](https://github.com/nagisa/rust_libloading/) |
| cargo:linux-raw-sys | 0.12.1 | Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT | [link](https://github.com/sunfishcode/linux-raw-sys) |
| cargo:litemap | 0.8.3 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:log | 0.4.35 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/log) |
| cargo:matrixmultiply | 0.3.11 | MIT OR Apache-2.0 | [link](https://github.com/bluss/matrixmultiply/) |
| cargo:mem_dbg | 0.4.4 | Apache-2.0 OR MIT | [link](https://github.com/zommiommy/mem_dbg-rs) |
| cargo:mem_dbg-derive | 0.3.4 | Apache-2.0 OR MIT | [link](https://github.com/zommiommy/mem_dbg-rs) |
| cargo:memchr | 2.8.4 | Unlicense OR MIT | [link](https://github.com/BurntSushi/memchr) |
| cargo:minimal-lexical | 0.2.1 | MIT OR Apache-2.0 | [link](https://github.com/Alexhuszagh/minimal-lexical) |
| cargo:nanorand | 0.6.1 | Zlib | [link](https://github.com/Absolucy/nanorand-rs) |
| cargo:ndarray | 0.17.2 | MIT OR Apache-2.0 | [link](https://github.com/rust-ndarray/ndarray) |
| cargo:nom | 7.1.3 | MIT | [link](https://github.com/Geal/nom) |
| cargo:num-complex | 0.4.6 | MIT OR Apache-2.0 | [link](https://github.com/rust-num/num-complex) |
| cargo:num-integer | 0.1.47 | MIT OR Apache-2.0 | [link](https://github.com/rust-num/num-integer) |
| cargo:num-traits | 0.2.19 | MIT OR Apache-2.0 | [link](https://github.com/rust-num/num-traits) |
| cargo:once_cell | 1.21.4 | MIT OR Apache-2.0 | [link](https://github.com/matklad/once_cell) |
| cargo:oorandom | 11.1.5 | MIT | [link](https://hg.sr.ht/~icefox/oorandom) |
| cargo:ort | 2.0.0-rc.12 | MIT OR Apache-2.0 | [link](https://ort.pyke.io/) |
| cargo:ort-sys | 2.0.0-rc.12 | MIT OR Apache-2.0 | [link](https://ort.pyke.io/) |
| cargo:partition | 0.1.2 | MIT OR Apache-2.0 | [link](https://github.com/llogiq/partition) |
| cargo:pin-project-lite | 0.2.19 | Apache-2.0 OR MIT | [link](https://github.com/taiki-e/pin-project-lite) |
| cargo:plotters | 0.3.7 | MIT | [link](https://plotters-rs.github.io/) |
| cargo:plotters-backend | 0.3.7 | MIT | [link](https://plotters-rs.github.io) |
| cargo:plotters-svg | 0.3.7 | MIT | [link](https://plotters-rs.github.io) |
| cargo:portable-atomic | 1.15.0 | Apache-2.0 OR MIT | [link](https://github.com/taiki-e/portable-atomic) |
| cargo:portable-atomic-util | 0.2.8 | Apache-2.0 OR MIT | [link](https://github.com/taiki-e/portable-atomic-util) |
| cargo:potential_utf | 0.1.6 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:ppv-lite86 | 0.2.21 | MIT OR Apache-2.0 | [link](https://github.com/cryptocorrosion/cryptocorrosion) |
| cargo:prefetch-index | 0.2.1 | MIT | [link](https://github.com/RagnarGrootKoerkamp/prefetch-index) |
| cargo:proc-macro2 | 1.0.113 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/proc-macro2) |
| cargo:ptr_hash | 2.1.5 | MIT | [link](https://curiouscoding.nl/posts/ptrhash) |
| cargo:quote | 1.0.47 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/quote) |
| cargo:r-efi | 7.2.0 | MIT OR Apache-2.0 OR LGPL-2.1-or-later | [link](https://github.com/r-efi/r-efi/wiki) |
| cargo:radium | 0.7.0 | MIT | [link](https://github.com/bitvecto-rs/radium) |
| cargo:rand | 0.10.5 | MIT OR Apache-2.0 | [link](https://rust-random.github.io/book) |
| cargo:rand_chacha | 0.10.1 | MIT OR Apache-2.0 | [link](https://rust-random.github.io/book) |
| cargo:rand_core | 0.10.1 | MIT OR Apache-2.0 | [link](https://rust-random.github.io/book) |
| cargo:rawpointer | 0.2.1 | MIT OR Apache-2.0 | [link](https://github.com/bluss/rawpointer/) |
| cargo:rayon | 1.12.0 | MIT OR Apache-2.0 | [link](https://github.com/rayon-rs/rayon) |
| cargo:rayon-core | 1.13.0 | MIT OR Apache-2.0 | [link](https://github.com/rayon-rs/rayon) |
| cargo:rdst | 0.20.14 | Apache-2.0 OR MIT | [link](https://github.com/Nessex/rdst) |
| cargo:regex | 1.13.2 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/regex) |
| cargo:regex-automata | 0.4.19 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/regex/tree/master/regex-automata) |
| cargo:regex-syntax | 0.8.12 | MIT OR Apache-2.0 | [link](https://github.com/rust-lang/regex/tree/master/regex-syntax) |
| cargo:rustix | 1.1.7 | Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT | [link](https://github.com/bytecodealliance/rustix) |
| cargo:rustversion | 1.0.23 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/rustversion) |
| cargo:same-file | 1.0.6 | Unlicense OR MIT | [link](https://github.com/BurntSushi/same-file) |
| cargo:serde | 1.0.230 | MIT OR Apache-2.0 | [link](https://serde.rs) |
| cargo:serde_core | 1.0.230 | MIT OR Apache-2.0 | [link](https://serde.rs) |
| cargo:serde_derive | 1.0.230 | MIT OR Apache-2.0 | [link](https://serde.rs) |
| cargo:serde_json | 1.0.157 | MIT OR Apache-2.0 | [link](https://github.com/serde-rs/json) |
| cargo:shlex | 2.0.1 | MIT OR Apache-2.0 | [link](https://github.com/comex/rust-shlex) |
| cargo:slab | 0.4.12 | MIT | [link](https://github.com/tokio-rs/slab) |
| cargo:smallvec | 1.16.7 | MIT OR Apache-2.0 | [link](https://smallvec.rs) |
| cargo:spm_precompiled | 0.1.4 | Apache-2.0 | [link](https://github.com/huggingface/spm_precompiled) |
| cargo:stable_deref_trait | 1.2.1 | MIT OR Apache-2.0 | [link](https://github.com/storyyeller/stable_deref_trait) |
| cargo:syn | 2.0.119, 3.0.12 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/syn) |
| cargo:synstructure | 0.14.0 | MIT | [link](https://github.com/mystor/synstructure) |
| cargo:tap | 1.0.1 | MIT | [link](https://github.com/myrrlyn/tap) |
| cargo:tempfile | 3.27.0 | MIT OR Apache-2.0 | [link](https://stebalien.com/projects/tempfile-rs/) |
| cargo:thiserror | 2.0.27 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/thiserror) |
| cargo:thiserror-impl | 2.0.27 | MIT OR Apache-2.0 | [link](https://github.com/dtolnay/thiserror) |
| cargo:tikv-jemalloc-sys | 0.5.4+5.3.0-patched | MIT OR Apache-2.0 | [link](https://github.com/tikv/jemallocator) |
| cargo:tikv-jemallocator | 0.5.4 | MIT OR Apache-2.0 | [link](https://github.com/tikv/jemallocator) |
| cargo:tinystr | 0.8.5 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:tinytemplate | 1.2.1 | Apache-2.0 OR MIT | [link](https://github.com/bheisler/TinyTemplate) |
| cargo:tk-convert | 0.1.1 | Apache-2.0 | [link](https://github.com/huggingface/tokenizers) |
| cargo:tk-encode | 0.1.1 | Apache-2.0 | [link](https://github.com/huggingface/tokenizers) |
| cargo:tk-serialize | 0.1.1 | Apache-2.0 | [link](https://github.com/huggingface/tokenizers) |
| cargo:tokenizers | 1.0.1 | Apache-2.0 | [link](https://github.com/huggingface/tokenizers) |
| cargo:tokio | 1.55.1 | MIT | [link](https://tokio.rs) |
| cargo:tracing | 0.1.45 | MIT | [link](https://tokio.rs) |
| cargo:tracing-core | 0.1.37 | MIT | [link](https://tokio.rs) |
| cargo:unicode_categories | 0.1.1 | MIT OR Apache-2.0 | [link](https://github.com/swgillespie/unicode-categories) |
| cargo:unicode-ident | 1.0.27 | (MIT OR Apache-2.0) AND Unicode-3.0 | [link](https://github.com/dtolnay/unicode-ident) |
| cargo:unicode-segmentation | 1.14.0 | MIT OR Apache-2.0 | [link](https://github.com/unicode-rs/unicode-segmentation) |
| cargo:utf_types | 1.0.0 | Apache-2.0 OR MIT | [link](https://docs.rs/utf_types/) |
| cargo:utf8_iter | 1.1.0 | Apache-2.0 OR MIT | [link](https://docs.rs/utf8_iter/) |
| cargo:version_check | 0.9.5 | MIT OR Apache-2.0 | [link](https://github.com/SergioBenitez/version_check) |
| cargo:voracious_radix_sort | 1.2.2 | MIT | [link](https://github.com/lakwet/voracious_sort) |
| cargo:walkdir | 2.5.1 | Unlicense OR MIT | [link](https://github.com/BurntSushi/walkdir) |
| cargo:wasm-bindgen | 0.2.131 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen) |
| cargo:wasm-bindgen-macro | 0.2.131 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen/) |
| cargo:wasm-bindgen-macro-support | 0.2.131 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen/) |
| cargo:wasm-bindgen-shared | 0.2.131 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen/) |
| cargo:web-sys | 0.3.108 | MIT OR Apache-2.0 | [link](https://wasm-bindgen.github.io/wasm-bindgen/web-sys/index.html) |
| cargo:wide | 1.8.0 | Zlib OR Apache-2.0 OR MIT | [link](https://github.com/Lokathor/wide) |
| cargo:winapi-util | 0.1.11 | Unlicense OR MIT | [link](https://github.com/BurntSushi/winapi-util) |
| cargo:windows-link | 0.101.0, 0.2.1 | MIT OR Apache-2.0 | [link](https://github.com/microsoft/windows-rs) |
| cargo:windows-sys | 0.101.0, 0.61.2 | MIT OR Apache-2.0 | [link](https://github.com/microsoft/windows-rs) |
| cargo:writeable | 0.6.4 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:wyz | 0.5.1 | MIT | [link](https://myrrlyn.net/crates/wyz) |
| cargo:xxhash-rust | 0.8.21 | BSL-1.0 | [link](https://github.com/DoumanAsh/xxhash-rust) |
| cargo:yada | 0.7.0 | MIT OR Apache-2.0 | [link](https://github.com/takuyaa/yada) |
| cargo:yoke | 0.8.4 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:yoke-derive | 0.8.4 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:zerocopy | 0.8.66 | BSD-2-Clause OR Apache-2.0 OR MIT | [link](https://github.com/google/zerocopy) |
| cargo:zerocopy-derive | 0.8.66 | BSD-2-Clause OR Apache-2.0 OR MIT | [link](https://github.com/google/zerocopy) |
| cargo:zerofrom | 0.1.8 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:zerofrom-derive | 0.1.8 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:zerotrie | 0.2.5 | Unicode-3.0 | [link](https://icu4x.unicode.org) |
| cargo:zerovec | 0.11.9 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:zerovec-derive | 0.11.7 | Unicode-3.0 | [link](https://github.com/unicode-org/icu4x) |
| cargo:zmij | 1.0.23 | MIT | [link](https://github.com/dtolnay/zmij) |
| class-variance-authority | 0.7.1 | Apache-2.0 | [link](https://github.com/joe-bell/cva#readme) |
| clsx | 2.1.1 | MIT | [link](https://github.com/lukeed/clsx#readme) |
| commander | 12.1.0 | MIT | [link](https://github.com/tj/commander.js#readme) |
| css-select | 7.0.0 | BSD-2-Clause | [link](https://github.com/fb55/css-select#readme) |
| css-what | 8.1.0 | BSD-2-Clause | [link](https://github.com/fb55/css-what#readme) |
| cssomnom | 0.1.13 | Apache-2.0 | [link](https://github.com/GoogleChromeLabs/cssomnom#readme) |
| csstype | 3.2.4 | MIT | [link](https://github.com/frenic/csstype#readme) |
| d3-array | 3.2.5 | ISC | [link](https://d3js.org/d3-array/) |
| d3-color | 3.1.1 | ISC | [link](https://d3js.org/d3-color/) |
| d3-ease | 3.0.2 | BSD-3-Clause | [link](https://d3js.org/d3-ease/) |
| d3-format | 3.1.3 | ISC | [link](https://d3js.org/d3-format/) |
| d3-interpolate | 3.0.2 | ISC | [link](https://d3js.org/d3-interpolate/) |
| d3-path | 3.1.1 | ISC | [link](https://d3js.org/d3-path/) |
| d3-scale | 4.0.3 | ISC | [link](https://d3js.org/d3-scale/) |
| d3-shape | 3.2.1 | ISC | [link](https://d3js.org/d3-shape/) |
| d3-time | 3.1.1 | ISC | [link](https://d3js.org/d3-time/) |
| d3-time-format | 4.1.1 | ISC | [link](https://d3js.org/d3-time-format/) |
| d3-timer | 3.0.2 | ISC | [link](https://d3js.org/d3-timer/) |
| date-fns | 4.4.0 | MIT | [link](https://github.com/date-fns/date-fns#readme) |
| decimal.js-light | 2.5.1 | MIT | [link](https://github.com/MikeMcl/decimal.js-light#readme) |
| define-data-property | 1.1.4 | MIT | [link](https://github.com/ljharb/define-data-property#readme) |
| define-properties | 1.2.1 | MIT | [link](https://github.com/ljharb/define-properties#readme) |
| defuddle | 0.19.13 | MIT | [link](https://github.com/kepano/defuddle) |
| detect-node | 2.1.0 | MIT | [link](https://github.com/iliakan/detect-node) |
| devalue | 6.0.4 | MIT | [link](https://github.com/sveltejs/devalue#readme) |
| dom-serializer | 2.0.0, 3.2.0 | MIT | [link](https://github.com/cheeriojs/dom-serializer#readme) |
| domelementtype | 2.3.0, 3.0.0 | BSD-2-Clause | [link](https://github.com/fb55/domelementtype#readme) |
| domhandler | 5.0.3, 6.0.1 | BSD-2-Clause | [link](https://github.com/fb55/domhandler#readme) |
| dompurify | 3.5.2 | (MPL-2.0 OR Apache-2.0) | [link](https://github.com/cure53/DOMPurify) |
| domutils | 3.2.2, 4.1.2 | BSD-2-Clause | [link](https://github.com/fb55/domutils#readme) |
| effect | 4.2.2 | MIT | [link](https://effect.website) |
| entities | 4.5.0, 7.0.1, 9.0.0 | BSD-2-Clause | [link](https://github.com/fb55/entities#readme) |
| es-define-property | 1.0.1 | MIT | [link](https://github.com/ljharb/es-define-property#readme) |
| es-errors | 1.3.0 | MIT | [link](https://github.com/ljharb/es-errors#readme) |
| es-toolkit | 1.54.0 | MIT | [link](https://es-toolkit.dev) |
| es6-error | 4.1.1 | MIT | [link](https://github.com/bjyoungblood/es6-error) |
| escape-string-regexp | 4.0.0 | MIT | [link](https://github.com/sindresorhus/escape-string-regexp#readme) |
| esm-env | 1.2.2 | MIT | [link](https://github.com/benmccann/esm-env) |
| esrap | 2.4.2 | MIT | [link](https://github.com/sveltejs/esrap#readme) |
| estree-walker | 2.0.2 | MIT | [link](https://github.com/Rich-Harris/estree-walker#readme) |
| eventemitter3 | 5.0.4 | MIT | [link](https://github.com/primus/eventemitter3#readme) |
| foliate-js | vendored 78914ae | MIT | [link](https://github.com/johnfactotum/foliate-js) |
| fourier-transform | 1.1.2 | MIT | [link](https://github.com/scijs/fourier-transform#readme) |
| framer-motion | 15.0.3 | MIT |  |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | [link](https://github.com/ebitengine/purego) |
| github.com/egoist/mygo | v1.0.0-beta.17 | MIT | [link](https://github.com/egoist/mygo) |
| github.com/go-text/typesetting | v0.3.5 | Unlicense OR BSD-3-Clause | [link](https://github.com/go-text/typesetting) |
| github.com/golang/snappy | v0.0.0-20180518054509-2e65f85255db | BSD-3-Clause | [link](https://github.com/golang/snappy) |
| github.com/syndtr/goleveldb | v1.0.0 | BSD-2-Clause | [link](https://github.com/syndtr/goleveldb) |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | [link](https://github.com/tetratelabs/wazero) |
| github.com/tphakala/go-mp3 | v0.4.0 | MIT | [link](https://github.com/tphakala/go-mp3) |
| github.com/tphakala/simd | v1.16.0 | MIT | [link](https://github.com/tphakala/simd) |
| global-agent | 3.0.0 | BSD-3-Clause | [link](https://github.com/gajus/global-agent#readme) |
| globalthis | 1.0.4 | MIT | [link](https://github.com/ljharb/System.global#readme) |
| golang.org/x/crypto | v0.62.0 | BSD-3-Clause | [link](https://pkg.go.dev/golang.org/x/crypto) |
| golang.org/x/image | v0.49.0 | BSD-3-Clause | [link](https://pkg.go.dev/golang.org/x/image) |
| golang.org/x/net | v0.65.0 | BSD-3-Clause | [link](https://pkg.go.dev/golang.org/x/net) |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | [link](https://pkg.go.dev/golang.org/x/sys) |
| golang.org/x/text | v0.45.0 | BSD-3-Clause | [link](https://pkg.go.dev/golang.org/x/text) |
| gopd | 1.2.0 | MIT | [link](https://github.com/ljharb/gopd#readme) |
| has-property-descriptors | 1.0.2 | MIT | [link](https://github.com/inspect-js/has-property-descriptors#readme) |
| html-escaper | 3.0.3 | MIT | [link](https://github.com/WebReflection/html-escaper) |
| html-parse-stringify | 4.0.1 | MIT | [link](https://github.com/i18next/html-parse-stringify) |
| htmlparser2 | 10.1.0 | MIT | [link](https://github.com/fb55/htmlparser2#readme) |
| i18next | 27.2.17 | MIT | [link](https://www.i18next.com) |
| immer | 11.2.26 | MIT | [link](https://github.com/immerjs/immer#readme) |
| input-otp | 1.5.0 | MIT | [link](https://input-otp.rodz.dev/) |
| internmap | 2.0.3 | ISC | [link](https://github.com/mbostock/internmap/) |
| is-flac | 1.1.3 | MIT | [link](https://github.com/hemanth/is-flac#readme) |
| is-m4a | 1.1.1 | MIT | [link](https://github.com/hemanth/is-m4a#readme) |
| is-mp3 | 1.1.4 | MIT | [link](https://github.com/hemanth/is-mp3#readme) |
| is-ogg | 1.1.3 | MIT | [link](https://github.com/hemanth/is-ogg#readme) |
| is-reference | 3.0.3 | MIT | [link](https://github.com/Rich-Harris/is-reference#readme) |
| is-wav | 1.1.3 | MIT | [link](https://github.com/hemanth/is-wav#readme) |
| JetBrains Mono | 2.304 | OFL-1.1 | [link](https://github.com/JetBrains/JetBrainsMono) |
| json-stringify-safe | 5.0.1 | ISC | [link](https://github.com/isaacs/json-stringify-safe) |
| linkedom | 0.18.15 | ISC | [link](https://github.com/WebReflection/linkedom#readme) |
| locate-character | 3.0.0 | MIT | [link](https://gitlab.com/Rich-Harris/locate-character#README) |
| magic-string | 0.30.21 | MIT | [link](https://github.com/made-in-common/magic-string#readme) |
| matcher | 3.0.0 | MIT | [link](https://github.com/sindresorhus/matcher#readme) |
| mathml-to-latex | 1.8.0 | MIT | [link](https://github.com/asnunes/mathml-to-latex#readme) |
| motion-dom | 15.0.3 | MIT | [link](https://github.com/motiondivision/motion#readme) |
| motion-utils | 15.0.0 | MIT | [link](https://github.com/motiondivision/motion#readme) |
| nanoid | 3.3.20 | MIT | [link](https://github.com/ai/nanoid#readme) |
| Noto Sans SC | bundled | OFL-1.1 | [link](https://fonts.google.com/noto/specimen/Noto+Sans+SC) |
| Noto Serif SC | bundled | OFL-1.1 | [link](https://fonts.google.com/noto/specimen/Noto+Serif+SC) |
| nth-check | 3.0.1 | BSD-2-Clause | [link](https://github.com/fb55/nth-check) |
| object-keys | 1.1.1 | MIT | [link](https://github.com/ljharb/object-keys#readme) |
| onnxruntime-common | 1.24.3 | MIT | [link](https://github.com/Microsoft/onnxruntime#readme) |
| onnxruntime-node | 1.24.3 | MIT | [link](https://github.com/Microsoft/onnxruntime#readme) |
| picocolors | 1.1.1 | ISC | [link](https://github.com/alexeyraspopov/picocolors#readme) |
| pify | 3.0.0 | MIT | [link](https://github.com/sindresorhus/pify#readme) |
| postcss | 8.5.35 | MIT | [link](https://postcss.org/) |
| preact | 10.29.8 | MIT | [link](https://preactjs.com) |
| react | 19.3.1 | MIT | [link](https://react.dev/) |
| react-day-picker | 10.0.3 | MIT | [link](https://daypicker.dev) |
| react-dom | 19.3.1 | MIT | [link](https://react.dev/) |
| react-i18next | 18.0.5 | MIT | [link](https://www.i18next.com/react) |
| react-is | 17.0.2 | MIT | [link](https://reactjs.org/) |
| react-redux | 9.3.3 | MIT | [link](https://github.com/reduxjs/react-redux) |
| read-chunk | 2.1.0 | MIT | [link](https://github.com/sindresorhus/read-chunk#readme) |
| recharts | 3.11.3 | MIT | [link](https://github.com/recharts/recharts) |
| redux | 5.0.1 | MIT | [link](http://redux.js.org) |
| redux-thunk | 3.1.0 | MIT | [link](https://github.com/reduxjs/redux-thunk) |
| reselect | 5.2.0, 5.4.0 | MIT | [link](https://github.com/reduxjs/reselect#readme) |
| roarr | 2.15.4 | BSD-3-Clause | [link](https://github.com/gajus/roarr#readme) |
| safe-buffer | 5.2.1 | MIT | [link](https://github.com/feross/safe-buffer) |
| scheduler | 0.28.0 | MIT | [link](https://react.dev/) |
| scijs-window-functions | 2.0.2 | MIT | [link](https://github.com/scijs/window-functions#readme) |
| semver | 7.8.6 | ISC | [link](https://github.com/npm/node-semver#readme) |
| semver-compare | 1.0.0 | MIT | [link](https://github.com/substack/semver-compare) |
| serialize-error | 7.0.1 | MIT | [link](https://github.com/sindresorhus/serialize-error#readme) |
| Source Serif 4 | 4.005 | OFL-1.1 | [link](https://github.com/adobe-fonts/source-serif) |
| source-map-js | 1.3.0 | BSD-3-Clause | [link](https://github.com/7rulnik/source-map-js) |
| sprintf-js | 1.1.3 | BSD-3-Clause | [link](https://github.com/alexei/sprintf.js#readme) |
| svelte | 5.63.0 | MIT | [link](https://svelte.dev) |
| tailwind-merge | 3.7.3 | MIT | [link](https://github.com/dcastil/tailwind-merge) |
| tailwindcss | 4.3.5 | MIT | [link](https://tailwindcss.com) |
| temml | 0.13.5 | MIT | [link](https://temml.org) |
| tiny-invariant | 1.3.3 | MIT | [link](https://github.com/alexreardon/tiny-invariant#readme) |
| tslib | 2.9.1 | 0BSD | [link](https://www.typescriptlang.org/) |
| turndown | 7.2.5 | MIT | [link](https://github.com/mixmark-io/turndown#readme) |
| type-fest | 0.13.1 | (MIT OR CC0-1.0) | [link](https://github.com/sindresorhus/type-fest#readme) |
| uhyphen | 0.2.0 | ISC | [link](https://github.com/WebReflection/uhyphen#readme) |
| use-sync-external-store | 1.7.0 | MIT | [link](https://github.com/react/react#readme) |
| victory-vendor | 38.2.1 | MIT AND ISC AND BSD-3-Clause | [link](https://commerce.nearform.com/open-source/victory) |
| vue | 3.5.48 | MIT | [link](https://vuejs.org/) |
| wav-decoder | 1.3.0 | MIT | [link](https://github.com/mohayonao/wav-decoder/) |
| wav-encoder | 1.3.0 | MIT | [link](https://github.com/mohayonao/wav-encoder/) |
| zimmerframe | 1.1.5 | MIT | [link](https://github.com/sveltejs/zimmerframe#readme) |
| zod | 4.6.7 | MIT | [link](https://zod.dev) |
| zustand | 5.1.1 | MIT | [link](https://github.com/pmndrs/zustand) |
