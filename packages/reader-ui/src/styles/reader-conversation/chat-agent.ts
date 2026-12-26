export const chatAgentStyles = `.reader-chat-fab {
  position:fixed;
  right:22px;
  bottom:22px;
  z-index:var(--reader-z-popover);
  --reader-chat-fab-return-dur:250ms;
  display:grid;
  width:46px;
  height:46px;
  place-items:center;
  border:1px solid var(--app-edge);
  border-radius:14px;
  background:var(--app-panel);
  box-shadow:var(--app-float-shadow);
  color:hsl(var(--foreground));
  transform-origin:center;
  transition:background .16s ease,border-color .16s ease,box-shadow .16s ease,transform .14s ease
}
.reader-chat-fab:hover {
  border-color:var(--app-interactive-hover-border);
  background:var(--app-raised);
  box-shadow:var(--app-float-shadow)
}
.reader-chat-fab:active {
  transform:scale(.96)
}
.reader-chat-fab.is-returning {
  animation:reader-chat-fab-return var(--reader-chat-fab-return-dur) cubic-bezier(.22,1,.36,1) both
}
.reader-chat-fab-shortcut {
  position:absolute;
  right:-5px;
  top:-6px;
  display:inline-flex;
  align-items:center;
  justify-content:center;
  min-width:22px;
  height:20px;
  border-radius:999px;
  background:hsl(var(--foreground));
  box-shadow:0 6px 14px var(--app-reader-ink-a20),0 0 0 2px hsl(var(--card));
  color:var(--reader-paper);
  font-family:var(--font-mono, ui-monospace, "SF Mono", Menlo, Consolas, monospace);
  font-size:11px;
  font-weight:500;
  line-height:1.2;
  padding:0 5px
}
.reader-chat-panel {
  position:fixed;
  right:22px;
  bottom:22px;
  z-index:var(--reader-z-panel);
  --reader-chat-open-dur:250ms;
  --reader-chat-close-dur:150ms;
  --reader-chat-motion-ease:cubic-bezier(.22,1,.36,1);
  --reader-chat-motion-slide:16px;
  --reader-chat-motion-scale:.98;
  display:grid;
  grid-template-rows:auto minmax(0,1fr) auto;
  width:var(--reader-chat-panel-width,min(410px,calc(100vw - 32px)));
  height:var(--reader-chat-panel-height,min(640px,calc(var(--app-viewport-height) - 112px)));
  max-width:calc(100vw - 32px);
  max-height:calc(var(--app-viewport-height) - 112px);
  overflow:hidden;
  border:1px solid var(--app-edge);
  border-radius:18px;
  background:var(--app-panel);
  box-shadow:var(--app-float-shadow);
  font-family:var(--font-ui, ui-sans-serif, system-ui, sans-serif);
  color:hsl(var(--foreground));
  opacity:1;
  transform:translateX(0) scale(var(--reader-chat-resize-scale-x,1),var(--reader-chat-resize-scale-y,1));
  transform-origin:100% 100%;
  transition:opacity var(--reader-chat-open-dur) var(--reader-chat-motion-ease),
    transform var(--reader-chat-open-dur) var(--reader-chat-motion-ease)
}
.reader-chat-panel.is-opening,.reader-chat-panel.is-closing {
  opacity:0;
  transform:translateX(var(--reader-chat-motion-slide)) scale(var(--reader-chat-motion-scale));
  pointer-events:none
}
.reader-chat-panel.is-closing {
  z-index:calc(var(--reader-z-popover) - 1);
  transition-duration:var(--reader-chat-close-dur),var(--reader-chat-close-dur)
}
.reader-chat-panel[data-activation-source="keyboard"] {
  transition:none
}
.reader-chat-panel.is-resizing {
  box-shadow:0 22px 58px var(--app-reader-ink-a16),0 8px 18px var(--app-reader-ink-a8);
  transition:box-shadow 140ms ease
}
@keyframes reader-chat-fab-return {
  0% {
    transform:scale(.92,1.08)
  }
  46% {
    transform:scale(1.08,.94)
  }
  72% {
    transform:scale(.98,1.03)
  }
  100% {
    transform:scale(1)
  }
}
@media (prefers-reduced-motion:reduce) {
  .reader-chat-fab.is-returning {
    animation:none!important;
    transform:none!important
  }
  .reader-chat-panel {
    transform:none!important;
    transition:none!important
  }
}
.reader-chat-resize-handle {
  position:absolute;
  z-index:2;
  background:transparent;
  touch-action:none
}
.reader-chat-resize-handle.is-left {
  left:0;
  top:18px;
  bottom:18px;
  width:8px;
  cursor:ew-resize
}
.reader-chat-resize-handle.is-top {
  top:0;
  left:18px;
  right:18px;
  height:8px;
  cursor:ns-resize
}
.reader-chat-resize-handle.is-top-left {
  top:0;
  left:0;
  width:24px;
  height:24px;
  cursor:nwse-resize
}
.reader-chat-header {
  display:grid;
  grid-template-columns:minmax(0,1fr) auto;
  align-items:center;
  gap:10px;
  min-height:46px;
  padding:8px 10px 8px 16px;
  border-bottom:1px solid var(--app-edge-soft)
}
.reader-chat-header-title {
  display:flex;
  align-items:center;
  min-width:0
}
.reader-chat-header strong {
  min-width:0;
  overflow:hidden;
  font-size:14px;
  font-weight:600;
  line-height:1.25;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-chat-header .reader-chat-session-trigger {
  display:inline-flex;
  width:auto;
  max-width:100%;
  height:30px;
  align-items:center;
  gap:4px;
  margin-left:-8px;
  border:0;
  border-radius:8px;
  background:transparent;
  color:hsl(var(--foreground));
  font:inherit;
  font-size:14px;
  font-weight:600;
  line-height:1.25;
  padding:0 8px;
  transition:background .14s ease,color .14s ease
}
.reader-chat-header .reader-chat-session-trigger:hover:not(:disabled) {
  background:var(--app-interactive-hover-bg)
}
.reader-chat-header .reader-chat-session-trigger:disabled {
  opacity:.4;
  cursor:not-allowed
}
.reader-chat-header .reader-chat-session-trigger span {
  min-width:0;
  overflow:hidden;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-chat-header .reader-chat-session-trigger svg {
  flex:0 0 auto;
  color:hsl(var(--muted-foreground))
}
.reader-chat-session-menu {
  display:grid;
  gap:2px;
  min-width:200px;
  max-width:280px;
  max-height:260px;
  overflow:auto;
  padding:5px
}
.reader-chat-session-option {
  display:flex;
  min-width:0;
  align-items:center;
  justify-content:space-between;
  gap:8px;
  border:0;
  border-radius:8px;
  background:transparent;
  color:hsl(var(--foreground));
  cursor:pointer;
  font:inherit;
  font-size:12px;
  font-weight:600;
  padding:7px 9px;
  text-align:left
}
.reader-chat-session-option span {
  min-width:0;
  flex:1 1 auto;
  overflow:hidden;
  white-space:nowrap;
  -webkit-mask-image:linear-gradient(to right,#000 calc(100% - 16px),transparent);
  mask-image:linear-gradient(to right,#000 calc(100% - 16px),transparent)
}
.reader-chat-session-option svg {
  flex:0 0 auto;
  color:hsl(var(--foreground))
}
.reader-chat-session-option:hover,.reader-chat-session-option[data-highlighted] {
  background:var(--app-interactive-hover-bg)
}
.reader-chat-session-option.is-active {
  color:var(--reader-green,hsl(var(--primary)))
}
.reader-chat-header-actions {
  display:inline-flex;
  align-items:center;
  gap:2px;
  flex-shrink:0
}
.reader-chat-header-separator {
  width:1px;
  height:14px;
  margin:0 4px;
  background:var(--reader-ink-subtle);
  flex-shrink:0
}
.reader-chat-header-actions button {
  display:grid;
  width:28px;
  height:28px;
  place-items:center;
  border:0;
  border-radius:7px;
  background:transparent;
  color:hsl(var(--muted-foreground));
  padding:0;
  transition:background .14s ease,color .14s ease,transform .14s ease
}
.reader-chat-header-actions button:hover:not(:disabled) {
  background:var(--app-interactive-hover-bg);
  color:hsl(var(--foreground))
}
.reader-chat-header-actions button.is-danger:hover:not(:disabled) {
  background:var(--app-reader-danger-a12);
  color:var(--reader-red)
}
.reader-chat-header-actions button:disabled {
  opacity:.4;
  cursor:not-allowed
}
.reader-chat-header-actions button:active:not(:disabled) {
  transform:scale(.96)
}
.reader-chat-context {
  display:grid;
  gap:7px;
  margin:0 0 9px;
  padding:10px;
  border-radius:12px;
  background:var(--app-brand-a8);
  box-shadow:inset 0 0 0 1px var(--app-brand-a24)
}
.reader-chat-context-jump {
  justify-self:start;
  max-width:100%;
  overflow:hidden;
  border:0;
  background:transparent;
  color:hsl(var(--muted-foreground));
  font:inherit;
  font-size:11px;
  font-weight:500;
  padding:0;
  text-align:left;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-chat-context-jump:not(:disabled) {
  cursor:pointer
}
.reader-chat-context-jump:not(:disabled):hover {
  color:hsl(var(--foreground));
  text-decoration:underline;
  text-underline-offset:2px
}
.reader-chat-context-jump:disabled {
  cursor:default
}
.reader-chat-context blockquote {
  max-height:84px;
  overflow:auto;
  overflow-wrap:anywhere;
  word-break:break-word;
  margin:0;
  color:hsl(var(--muted-foreground));
  font-family:var(--font-reader-serif, Charter, Georgia, Cambria, "Times New Roman", serif);
  font-size:13px;
  font-weight:500;
  line-height:1.48
}
.reader-chat-context button {
  justify-self:start;
  border:0;
  border-radius:999px;
  background:var(--app-interactive-hover-bg);
  color:hsl(var(--muted-foreground));
  font:inherit;
  font-size:11px;
  font-weight:500;
  padding:5px 9px;
  transition:background .14s ease,color .14s ease,transform .14s ease
}
.reader-chat-context button:hover {
  background:var(--app-interactive-hover-bg);
  color:hsl(var(--foreground))
}
.reader-chat-context button:active {
  transform:scale(.96)
}
.reader-chat-messages {
  display:grid;
  align-content:start;
  gap:11px;
  min-height:180px;
  overflow:auto;
  scrollbar-gutter:stable;
  padding:12px 14px 12px
}
.reader-chat-messages.is-empty {
  align-content:stretch;
  grid-template-rows:minmax(0,1fr)
}
.reader-chat-message {
  display:grid;
  grid-template-columns:28px minmax(0,1fr);
  gap:8px;
  max-width:94%;
  min-width:0;
  align-items:start;
  font-size:13px;
  line-height:1.55
}
.reader-chat-message>.reader-avatar-badge {
  width:28px;
  height:28px;
  box-shadow:0 2px 7px var(--app-reader-ink-a12)
}
.reader-chat-message p {
  margin:0;
  white-space:pre-wrap
}
.reader-chat-message.is-user {
  display:block;
  justify-self:end
}
.reader-chat-message.is-user .reader-chat-message-bubble {
  border:1px solid var(--app-bubble-me-edge);
  border-bottom-right-radius:6px;
  background:var(--app-bubble-me);
  box-shadow:var(--app-bubble-me-shadow);
  color:var(--app-bubble-me-fg);
  text-shadow:var(--app-bubble-me-text-shadow)
}
.reader-chat-message.is-assistant {
  justify-self:start
}
.reader-chat-message.is-assistant .reader-chat-message-bubble {
  max-width:100%;
  border:1px solid var(--app-bubble-them-edge);
  border-bottom-left-radius:6px;
  background:var(--app-bubble-them);
  box-shadow:var(--app-bubble-them-shadow);
  color:var(--app-bubble-them-fg);
  text-shadow:var(--app-bubble-them-text-shadow)
}
.reader-chat-message-bubble {
  display:grid;
  gap:6px;
  min-width:0;
  max-width:100%;
  overflow:hidden;
  overflow-wrap:anywhere;
  word-break:break-word;
  padding:9px 11px;
  border-radius:14px
}
.reader-chat-message-bubble header {
  display:flex;
  min-width:0;
  align-items:center;
  justify-content:space-between;
  gap:10px;
  color:inherit;
  font-family:var(--font-ui, ui-sans-serif, system-ui, sans-serif)
}
.reader-chat-message-bubble strong {
  min-width:0;
  overflow:hidden;
  font-size:12px;
  font-weight:500;
  line-height:1.4;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-chat-message-meta {
  display:inline-flex;
  flex:0 0 auto;
  align-items:center;
  gap:4px
}
.reader-chat-message-bubble time {
  flex:0 0 auto;
  color:inherit;
  font-size:11px;
  font-weight:400;
  font-variant-numeric:tabular-nums;
  opacity:.62
}
.reader-chat-message-copy {
  display:grid;
  width:22px;
  height:22px;
  place-items:center;
  border:0;
  border-radius:6px;
  background:transparent;
  color:inherit;
  opacity:.55;
  padding:0;
  transition:opacity .14s ease,background .14s ease
}
.reader-chat-message-copy:hover,.reader-chat-message-copy:focus-visible,.reader-chat-message-copy.is-copied {
  background:var(--app-interactive-hover-bg);
  opacity:1
}
.reader-chat-message-context {
  display:-webkit-box;
  -webkit-box-orient:vertical;
  -webkit-line-clamp:2;
  overflow:hidden;
  overflow-wrap:anywhere;
  border:0;
  border-left:3px solid currentColor;
  background:transparent;
  color:inherit;
  font:inherit;
  font-size:11px;
  font-weight:500;
  line-height:1.35;
  opacity:.62;
  padding:0 0 0 7px;
  text-align:left
}
.reader-chat-message-context:not(:disabled) {
  cursor:pointer
}
.reader-chat-message-context:not(:disabled):hover {
  opacity:.82;
  text-decoration:underline;
  text-underline-offset:2px
}
.reader-chat-message-context:disabled {
  cursor:default
}
.reader-chat-message-steps {
  display:flex;
  flex-wrap:wrap;
  gap:4px;
  margin:0;
  padding:0;
  list-style:none;
  font-family:var(--font-ui, ui-sans-serif, system-ui, sans-serif)
}
.reader-chat-message-steps li {
  display:inline-flex;
  min-width:0;
  max-width:100%;
  align-items:center;
  gap:3px;
  border:1px solid color-mix(in srgb, currentColor 14%, transparent);
  border-radius:999px;
  padding:1px 7px;
  font-size:11px;
  font-weight:500;
  line-height:1.45;
  opacity:.74
}
.reader-chat-message-steps li span {
  min-width:0;
  overflow:hidden;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-chat-message-steps svg {
  flex:0 0 auto
}
.reader-chat-markdown {
  min-width:0;
  max-width:100%;
  overflow:hidden;
  overflow-wrap:anywhere;
  word-break:break-word;
  color:inherit;
  font-size:14px;
  line-height:1.62
}
.reader-chat-markdown * {
  max-width:100%;
  overflow-wrap:anywhere;
  word-break:break-word
}
.reader-chat-markdown>:first-child {
  margin-top:0
}
.reader-chat-markdown>:last-child {
  margin-bottom:0
}
.reader-chat-markdown p {
  margin:0 0 .65em;
  white-space:normal
}
.reader-chat-markdown h1,.reader-chat-markdown h2,.reader-chat-markdown h3,.reader-chat-markdown h4 {
  margin:14px 0 4px;
  font-weight:600;
  line-height:1.35
}
.reader-chat-markdown :not(pre)>code {
  border-radius:4px;
  background:var(--app-reader-ink-a8);
  font-family:var(--font-mono, ui-monospace, "SF Mono", Menlo, Consolas, monospace);
  font-size:.86em;
  padding:1px 5px
}
.reader-chat-markdown pre {
  max-width:100%;
  overflow-x:auto;
  overflow-y:hidden;
  padding:8px 10px;
  border-radius:10px;
  background:var(--app-reader-code-bg);
  color:var(--app-reader-code-fg);
  font-family:var(--font-mono, ui-monospace, "SF Mono", Menlo, Consolas, monospace);
  font-size:12px;
  line-height:1.5;
  white-space:pre
}
.reader-chat-markdown pre code {
  white-space:pre;
  word-break:normal;
  overflow-wrap:normal
}
.reader-chat-markdown a {
  color:inherit;
  cursor:pointer;
  text-decoration:underline;
  text-decoration-color:var(--app-reader-ink-a32);
  text-decoration-thickness:1px;
  text-underline-offset:.16em
}
.reader-chat-markdown a:hover {
  color:var(--reader-red);
  text-decoration-color:currentColor
}
.reader-chat-empty {
  display:flex;
  flex-direction:column;
  align-items:center;
  justify-content:center;
  gap:10px;
  min-height:128px;
  padding:24px 20px 40px;
  color:hsl(var(--muted-foreground));
  font-size:13px;
  text-align:center
}
.reader-chat-empty p {
  margin:0;
  line-height:1.5
}
.reader-chat-empty-icon {
  display:grid;
  width:36px;
  height:36px;
  place-items:center;
  border-radius:10px;
  background:var(--reader-ink-hairline);
  color:hsl(var(--muted-foreground));
  opacity:.75
}
.reader-chat-error {
  display:flex;
  flex-wrap:wrap;
  align-items:center;
  justify-content:space-between;
  gap:8px;
  border-radius:12px;
  background:var(--app-reader-danger-a12);
  color:var(--reader-red);
  font-size:12px;
  font-weight:500;
  line-height:1.45;
  padding:9px 10px
}
.reader-chat-error>span {
  min-width:0;
  flex:1 1 160px;
  overflow-wrap:anywhere;
  word-break:break-word
}
.reader-chat-error-actions {
  display:inline-flex;
  flex:0 0 auto;
  align-items:center;
  gap:6px
}
.reader-chat-error-actions button {
  display:inline-flex;
  align-items:center;
  gap:4px;
  border:1px solid var(--app-edge);
  border-radius:999px;
  background:var(--app-raised);
  color:hsl(var(--foreground));
  font:inherit;
  font-size:11px;
  font-weight:500;
  line-height:1;
  padding:5px 9px;
  transition:background .14s ease,border-color .14s ease
}
.reader-chat-error-actions button:hover:not(:disabled) {
  border-color:var(--app-interactive-hover-border);
  background:var(--app-interactive-hover-bg)
}
.reader-chat-error-actions button:disabled {
  opacity:.5;
  cursor:not-allowed
}
.reader-chat-composer {
  position:relative;
  display:grid;
  grid-template-rows:minmax(0,auto) auto;
  gap:9px;
  min-width:0;
  overflow:visible;
  margin:0 12px 12px;
  padding:12px 14px;
  border:1px solid var(--app-edge);
  border-radius:13px;
  background:var(--app-field);
  box-shadow:var(--app-field-shadow)
}
.reader-chat-composer textarea {
  display:block;
  width:100%;
  min-height:54px;
  max-height:calc(1.55em * 8 + 18px);
  margin:0;
  border:0;
  border-radius:0;
  background:transparent;
  color:hsl(var(--foreground));
  font:inherit;
  font-size:14px;
  line-height:1.6;
  outline:0;
  padding:0;
  resize:none
}
.reader-chat-composer textarea:focus,.reader-chat-composer textarea:focus-visible {
  outline:0;
  box-shadow:none
}
.reader-chat-composer .floating-composer-bar {
  display:flex;
  min-width:0;
  align-items:flex-end;
  justify-content:space-between;
  gap:10px
}
.reader-chat-composer .floating-composer-actions {
  display:inline-flex;
  flex:0 0 auto;
  align-items:center;
  justify-content:flex-end;
  gap:8px;
  margin-left:auto
}
.reader-chat-composer .floating-composer-submit {
  position:relative;
  display:inline-flex;
  height:32px;
  align-items:center;
  justify-content:center;
  gap:5px;
  overflow:hidden;
  border:1px solid var(--app-ink-edge);
  border-radius:999px;
  background:var(--app-ink);
  box-shadow:var(--app-ink-shadow);
  color:var(--app-ink-fg);
  font:inherit;
  font-size:13px;
  font-weight:500;
  padding:0 14px;
  white-space:nowrap;
  transition:opacity .14s ease,transform .14s ease
}
.reader-chat-composer .floating-composer-submit[data-smooth-width-ready="true"] {
  transition:width 240ms cubic-bezier(.22,1,.36,1),opacity .14s ease,transform .14s ease
}
.reader-chat-composer .floating-composer-submit:active:not(:disabled) {
  transform:scale(.96)
}
.reader-chat-composer .floating-composer-submit:disabled {
  border-color:transparent;
  background:var(--app-action-primary-disabled-bg);
  box-shadow:none;
  color:var(--app-action-primary-disabled-fg);
  cursor:not-allowed;
  opacity:1
}
.reader-chat-agent-tray {
  display:flex;
  min-width:0;
  align-items:center;
  gap:8px;
  margin-right:auto;
  overflow:visible;
  color:hsl(var(--muted-foreground));
  font-size:11px;
  font-weight:500
}
.reader-chat-agent-tray .reader-agent-avatar-stack,.reader-chat-agent-tray .reader-agent-avatar-stack-item {
  overflow:visible
}
.reader-chat-agent-tray .reader-agent-avatar-stack-item {
  width:30px;
  height:30px;
  border-color:hsl(var(--card));
  background:hsl(var(--card))
}
.reader-chat-agent-tray .reader-agent-avatar-stack-item.is-active {
  z-index:2;
  box-shadow:0 8px 18px var(--app-reader-ink-a16);
  transform:translateY(-6px) scale(1.12)
}
.reader-chat-agent-tray .reader-avatar-badge {
  width:24px;
  height:24px
}
.reader-highlight-choice-menu {
  position:absolute;
  z-index:var(--reader-z-popover);
  width:240px;
  display:grid;
  gap:6px;
  padding:10px;
  border:1px solid var(--app-reader-composer-border);
  border-radius:16px;
  background:var(--reader-paper);
  box-shadow:var(--reader-elevated-shadow);
  font-family:var(--font-ui, ui-sans-serif, system-ui, sans-serif)
}
.reader-highlight-choice-menu header {
  display:flex;
  align-items:center;
  justify-content:space-between;
  gap:8px;
  padding:0 2px 4px
}
.reader-highlight-choice-menu header strong {
  font-size:13px;
  font-weight:600
}
.reader-highlight-choice-menu header button {
  display:grid;
  width:26px;
  height:26px;
  place-items:center;
  border:0;
  border-radius:999px;
  background:transparent;
  color:var(--reader-muted);
  padding:0
}
.reader-highlight-choice-menu header button:hover {
  background:var(--app-reader-agent-panel-hover-bg);
  color:var(--reader-ink)
}
.reader-highlight-choice-menu>button {
  display:grid;
  grid-template-columns:28px minmax(0,1fr) auto;
  align-items:center;
  gap:7px;
  border:0;
  border-radius:10px;
  background:transparent;
  color:var(--reader-ink);
  padding:7px;
  text-align:left
}
.reader-highlight-choice-menu>button:hover {
  background:var(--app-reader-agent-panel-hover-bg)
}
.reader-highlight-choice-menu .reader-avatar-badge {
  display:grid;
  width:28px;
  height:28px;
  place-items:center;
  overflow:hidden;
  border-radius:999px;
  background:var(--reader-green);
  color:white;
  font-size:11px;
  font-weight:600
}
.reader-highlight-choice-menu span {
  display:grid;
  gap:2px;
  min-width:0
}
.reader-highlight-choice-menu span strong {
  overflow:hidden;
  font-size:12px;
  font-weight:500;
  text-overflow:ellipsis;
  white-space:nowrap
}
.reader-highlight-choice-menu span em {
  overflow:hidden;
  color:var(--reader-muted);
  font-size:11px;
  font-style:normal;
  font-weight:400;
  text-overflow:ellipsis;
  white-space:nowrap
}`;
