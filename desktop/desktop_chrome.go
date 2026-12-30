package main

import (
	"fmt"
	"runtime"
)

// desktopChromePreloadScript returns JavaScript injected before page load in the desktop WebView
// so Glash Console matches each OS's native window chrome & typography without modifying web/src:
//   - macOS: hiddenInset traffic lights nestled above the icon rail + SF Pro + draggable header
//   - Windows 11/10: hidden titlebar with native right-hand caption buttons cleared via --mygo-titlebar-inset-right + Segoe UI Variable Fluent styling
//   - Linux (GTK4/Adwaita): hidden titlebar dynamically clearing --mygo-titlebar-inset-left/right regardless of WM button side + Adwaita font stack
//   - All OSes: zero scrollbars, no rubber-band bounce, no accidental label text selection, suppressed browser context menu
func desktopChromePreloadScript(devtools bool) string {
	css := buildDesktopChromeCSS(runtime.GOOS)
	return fmt.Sprintf(`(function () {
  if (window.__glashDesktopChromeInstalled) return;
  window.__glashDesktopChromeInstalled = true;
  window.__GLASH_DESKTOP__ = { platform: %q, devtools: %v };

  var css = %q;
  function injectStyle() {
    if (document.getElementById('glash-desktop-chrome')) return;
    var style = document.createElement('style');
    style.id = 'glash-desktop-chrome';
    style.textContent = css;
    (document.head || document.documentElement).appendChild(style);
  }
  injectStyle();
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', injectStyle, { once: true });
  }

  // Suppress generic browser context menu outside editable fields & active selections (unless --devtools).
  if (!%v) {
    window.addEventListener('contextmenu', function (e) {
      var target = e.target;
      if (target && target.closest && target.closest('input, textarea, [contenteditable="true"], pre, code')) {
        return;
      }
      var sel = window.getSelection ? String(window.getSelection() || '') : '';
      if (sel.trim().length > 0) {
        return;
      }
      e.preventDefault();
    }, true);
  }
})();`, runtime.GOOS, devtools, css, devtools)
}

func buildDesktopChromeCSS(goos string) string {
	var platformCSS string
	switch goos {
	case "darwin":
		platformCSS = `
/* macOS: embed traffic lights gracefully into the top of the left icon rail */
@media (min-width: 1024px) {
  .icon-rail {
    padding-top: calc(var(--mygo-titlebar-controls-bottom, 34px) + 12px) !important;
  }
}

@media (max-width: 1023.98px) {
  .workspace-topbar-inner {
    padding-left: calc(var(--mygo-titlebar-inset-left, 76px) + 12px) !important;
  }
}

body {
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Helvetica Neue", sans-serif;
}
`
	case "windows":
		platformCSS = `
/* Windows 11/10 Fluent native chrome: clear top-right minimize/maximize/close caption buttons at any DPI */
.workspace-topbar {
  min-height: max(50px, var(--mygo-titlebar-height, 46px)) !important;
}

.workspace-topbar-inner {
  padding-right: calc(var(--mygo-titlebar-inset-right, 138px) + 14px) !important;
}

body {
  font-family: "Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI", system-ui, sans-serif;
}

/* Subtle Fluent hairline card definition matching Windows 11 Settings */
:root {
  --r-card: 10px;
}
`
	case "linux":
		platformCSS = `
/* Linux (GTK 4 / Adwaita): dynamically clear native headerbar buttons on whichever side the desktop places them */
.workspace-topbar {
  min-height: max(50px, var(--mygo-titlebar-height, 46px)) !important;
}

.workspace-topbar-inner {
  padding-left: max(20px, calc(var(--mygo-titlebar-inset-left, 0px) + 14px)) !important;
  padding-right: max(20px, calc(var(--mygo-titlebar-inset-right, 108px) + 14px)) !important;
}

@media (min-width: 1024px) {
  .icon-rail {
    padding-top: max(12px, calc(var(--mygo-titlebar-inset-left, 0px) * 0.55 + 12px)) !important;
  }
}

body {
  font-family: "Adwaita Sans", "Inter", "Cantarell", "Noto Sans CJK SC", "WenQuanYi Micro Hei", system-ui, sans-serif;
}
`
	}

	return platformCSS + `
/* Native draggable titlebar on topbar only (keep scrollable .icon-rail free for wheel scrolling) */
.workspace-topbar {
  --app-region: drag;
  -webkit-app-region: drag;
}

/* Keep every interactive control clickable inside draggable regions */
.workspace-topbar button,
.workspace-topbar a,
.workspace-topbar input,
.workspace-topbar select,
.workspace-topbar textarea,
.workspace-topbar [role="button"],
.workspace-topbar [role="switch"],
.workspace-topbar [role="combobox"],
.workspace-topbar [role="tab"] {
  --app-region: no-drag;
  -webkit-app-region: no-drag;
}

/* Native desktop ergonomics: no rubber-band bounce, no accidental UI label selection */
html, body {
  overscroll-behavior: none;
  -webkit-user-select: none;
  user-select: none;
}

input, textarea, pre, code, .mono, [contenteditable="true"], [data-selectable="true"] {
  -webkit-user-select: text;
  user-select: text;
}

/* Hide all scrollbars cleanly while preserving smooth trackpad/wheel scrolling */
html, body, * {
  scrollbar-width: none !important;
  -ms-overflow-style: none !important;
}
*::-webkit-scrollbar,
html::-webkit-scrollbar,
body::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
}
`
}
