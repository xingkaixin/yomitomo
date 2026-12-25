export const foundationStyles = `.reader-app {
  --app-viewport-height:100vh;
  --dropdown-open-dur:340ms;
  --dropdown-opacity-dur:170ms;
  --dropdown-close-dur:140ms;
  --dropdown-close-opacity-dur:120ms;
  --dropdown-ease:cubic-bezier(.22,1,.36,1);
  --dropdown-ease-elastic:cubic-bezier(.2,1.45,.35,1);
  --dropdown-close-ease:ease-in;
  --reader-focus-ring:var(--app-reader-focus-ring);
  --focus-ring:var(--app-reader-focus-ring);
  --focus-ring-offset-bg:var(--app-reader-paper);
  --reader-code-bg:var(--app-reader-code-bg);
  --reader-code-fg:var(--app-reader-code-fg);
  --reader-search-highlight:var(--app-reader-primary-a20);
  --reader-search-highlight-active:var(--app-reader-primary-a32)}
@supports (height:100dvh) {
  .reader-app {
    --app-viewport-height:100dvh
  }
}
.reader-app {
  --clear-out-ease:cubic-bezier(.22,1,.36,1);
  --clear-in-ease:cubic-bezier(.22,1,.36,1)}
.t-clear {
  position:relative;
  overflow:hidden
}
.t-clear-mirror,.t-clear-placeholder {
  position:absolute;
  inset:0;
  display:flex;
  align-items:center;
  pointer-events:none;
  white-space:nowrap;
  overflow:hidden;
  z-index:2
}
.t-clear-mirror {
  opacity:0
}
.t-clear.has-value .t-clear-mirror,.t-clear.is-clearing .t-clear-mirror {
  opacity:1
}
.t-clear.has-value>input,.t-clear.is-clearing>input {
  -webkit-text-fill-color:transparent
}
.t-clear.has-value .t-clear-placeholder {
  opacity:0
}
.t-clear-glow {
  position:absolute;
  inset:0;
  pointer-events:none;
  opacity:0;
  z-index:3;
  mix-blend-mode:multiply
}
.reader-app.is-reader-background-dark .t-clear-glow {
  mix-blend-mode:screen
}
.reader-kbd {
  display:inline-grid;
  min-width:18px;
  height:18px;
  place-items:center;
  font-family:var(--font-mono, ui-monospace, "SF Mono", Menlo, Consolas, monospace);
  font-size:11px;
  font-weight:500;
  line-height:1.2;
  padding:0 5px
}
.reader-kbd-symbol {
  font-size:11px;
  padding:0
}
.reader-composer .floating-composer-actions button>span {
  font-size:11px;
  font-weight:500
}
.t-dropdown {
  --popup-offset-x:0px;
  --popup-offset-y:-6px;
  --popup-pre-scale-x:.96;
  --popup-pre-scale-y:.86;
  --popup-open-ease:var(--dropdown-ease-elastic,cubic-bezier(.2,1.45,.35,1));
  --popup-open-dur:var(--dropdown-open-dur,340ms);
  --popup-opacity-dur:var(--dropdown-opacity-dur,170ms);
  transform-origin:var(--transform-origin,var(--popup-transform-origin,top left));
  transform:translate3d(var(--popup-offset-x),var(--popup-offset-y),0) scale(var(--popup-pre-scale-x),var(--popup-pre-scale-y));
  opacity:0;
  pointer-events:none;
  transition:transform var(--popup-open-dur) var(--popup-open-ease),opacity var(--popup-opacity-dur) ease;
  will-change:transform,opacity
}
.t-dropdown.reader-popover-content,
.t-dropdown.reader-composer {
  --popup-pre-scale-x:.98;
  --popup-pre-scale-y:.94;
  --popup-open-ease:var(--dropdown-ease,cubic-bezier(.22,1,.36,1));
  --popup-open-dur:210ms;
  --popup-opacity-dur:120ms
}
.t-dropdown[data-side="bottom"] {
  --popup-transform-origin:top center;
  --popup-offset-x:0px;
  --popup-offset-y:-6px
}
.t-dropdown[data-side="bottom"][data-align="start"] {
  --popup-transform-origin:top left
}
.t-dropdown[data-side="bottom"][data-align="end"] {
  --popup-transform-origin:top right
}
.t-dropdown[data-side="top"] {
  --popup-transform-origin:bottom center;
  --popup-offset-x:0px;
  --popup-offset-y:6px
}
.t-dropdown[data-side="top"][data-align="start"] {
  --popup-transform-origin:bottom left
}
.t-dropdown[data-side="top"][data-align="end"] {
  --popup-transform-origin:bottom right
}
.t-dropdown[data-side="right"],.t-dropdown[data-side="inline-end"] {
  --popup-transform-origin:left center;
  --popup-offset-x:-8px;
  --popup-offset-y:0px;
  --popup-pre-scale-x:.88;
  --popup-pre-scale-y:.98
}
.t-dropdown.reader-popover-content[data-side="right"],
.t-dropdown.reader-popover-content[data-side="inline-end"] {
  --popup-pre-scale-x:.94;
  --popup-pre-scale-y:.98
}
.t-dropdown[data-side="right"][data-align="start"],.t-dropdown[data-side="inline-end"][data-align="start"] {
  --popup-transform-origin:left top
}
.t-dropdown[data-side="right"][data-align="end"],.t-dropdown[data-side="inline-end"][data-align="end"] {
  --popup-transform-origin:left bottom
}
.t-dropdown[data-side="left"],.t-dropdown[data-side="inline-start"] {
  --popup-transform-origin:right center;
  --popup-offset-x:8px;
  --popup-offset-y:0px;
  --popup-pre-scale-x:.88;
  --popup-pre-scale-y:.98
}
.t-dropdown.reader-popover-content[data-side="left"],
.t-dropdown.reader-popover-content[data-side="inline-start"] {
  --popup-pre-scale-x:.94;
  --popup-pre-scale-y:.98
}
.t-dropdown[data-side="left"][data-align="start"],.t-dropdown[data-side="inline-start"][data-align="start"] {
  --popup-transform-origin:right top
}
.t-dropdown[data-side="left"][data-align="end"],.t-dropdown[data-side="inline-start"][data-align="end"] {
  --popup-transform-origin:right bottom
}
.t-dropdown[data-side="none"] {
  --popup-transform-origin:center;
  --popup-offset-x:0px;
  --popup-offset-y:0px;
  --popup-pre-scale-x:.96;
  --popup-pre-scale-y:.96
}
.t-dropdown[data-open],.t-dropdown.is-open {
  transform:translate3d(0,0,0) scale(1,1);
  opacity:1;
  pointer-events:auto
}
.t-dropdown[data-starting-style] {
  transform:translate3d(var(--popup-offset-x),var(--popup-offset-y),0) scale(var(--popup-pre-scale-x),var(--popup-pre-scale-y));
  opacity:0
}
.t-dropdown[data-closed],.t-dropdown[data-ending-style],.t-dropdown.is-closing {
  transform:translate3d(calc(var(--popup-offset-x) * .5),calc(var(--popup-offset-y) * .5),0) scale(.98,.95);
  opacity:0;
  pointer-events:none;
  transition:transform var(--dropdown-close-dur,140ms) var(--dropdown-close-ease,ease-in),opacity var(--dropdown-close-opacity-dur,120ms) var(--dropdown-close-ease,ease-in)
}`;
