package main

import (
	"fmt"
	"runtime"
)

// desktopChromePreloadScript returns JavaScript injected before page load in the desktop WebView
// so Glash Console adapts to each OS's native window chrome & typography via --desktop-* CSS tokens
// consumed natively by web/src/styles/shell.css and web/src/styles/overlays.css:
//   - macOS: hiddenInset traffic lights nestled above the icon rail + SF Pro + hidden scrollbars
//   - Windows 11/10: hidden titlebar clearing top-right caption buttons via --mygo-titlebar-* + Segoe UI Variable + thin Fluent scrollbars
//   - Linux (GTK4/Adwaita): hidden titlebar dynamically clearing left/right WM buttons + Adwaita font stack + thin translucent scrollbars
//   - All OSes: draggable topbar, no rubber-band bounce, no accidental label selection, suppressed browser context menu
func desktopChromePreloadScript(devtools bool) string {
	return desktopChromePreloadScriptForOS(runtime.GOOS, devtools)
}

func desktopChromePreloadScriptForOS(goos string, devtools bool) string {
	css := buildDesktopChromeCSS(goos)
	return fmt.Sprintf(`(function () {
  if (window.__glashDesktopChromeInstalled) return;
  window.__glashDesktopChromeInstalled = true;
  window.__GLASH_DESKTOP__ = { platform: %q, devtools: %v };

  var css = %q;
  var adoptedSheet = null;
  function injectStyle() {
    try {
      if (document.adoptedStyleSheets && typeof CSSStyleSheet === 'function') {
        if (!adoptedSheet) {
          adoptedSheet = new CSSStyleSheet();
          adoptedSheet.replaceSync(css);
        }
        if (Array.prototype.indexOf.call(document.adoptedStyleSheets, adoptedSheet) === -1) {
          document.adoptedStyleSheets = Array.prototype.slice.call(document.adoptedStyleSheets).concat([adoptedSheet]);
        }
        return true;
      }
    } catch (_) {
      adoptedSheet = null;
    }
    if (document.getElementById('glash-desktop-chrome')) return true;
    var target = document.head || document.documentElement;
    if (!target) return false;
    var style = document.createElement('style');
    style.id = 'glash-desktop-chrome';
    style.textContent = css;
    target.appendChild(style);
    return true;
  }

  if (!injectStyle()) {
    var obs = null;
    var stopObserving = function () {
      if (obs) {
        obs.disconnect();
        obs = null;
      }
    };
    var retry = function () {
      if (injectStyle()) stopObserving();
    };
    if (typeof MutationObserver === 'function') {
      try {
        obs = new MutationObserver(retry);
        obs.observe(document, { childList: true });
      } catch (_) {
        obs = null;
      }
    }
    document.addEventListener('DOMContentLoaded', retry, { once: true });
    window.addEventListener('load', function () {
      retry();
      stopObserving();
    }, { once: true });
  } else if (document.readyState === 'loading') {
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
})();`, goos, devtools, css, devtools)
}

func buildDesktopChromeCSS(goos string) string {
	var platformCSS string
	switch goos {
	case "darwin":
		platformCSS = `
/* macOS: embed traffic lights gracefully into the top of the left icon rail */
:root {
  --desktop-rail-top-inset: calc(var(--mygo-titlebar-controls-bottom, 34px) + 12px);
  --desktop-topbar-pad-left: calc(var(--mygo-titlebar-inset-left, 76px) + 12px);
}

body {
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Helvetica Neue", sans-serif;
}

/* macOS: keep scrollbars hidden cleanly while preserving native inertial trackpad scrolling */
html, body {
  scrollbar-width: none;
}
::-webkit-scrollbar {
  display: none;
  width: 0;
  height: 0;
}
`
	case "windows":
		platformCSS = `
/* Windows 11/10 Fluent native chrome: clear top-right minimize/maximize/close caption buttons at any DPI */
:root {
  --r-card: 10px;
  --desktop-topbar-h: max(48px, var(--mygo-titlebar-height, 48px));
  --desktop-topbar-pad-right: calc(var(--mygo-titlebar-inset-right, 138px) + 16px);
  --desktop-drawer-top-inset: calc(var(--mygo-titlebar-controls-bottom, 48px) + 8px);
}

body {
  font-family: "Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI", system-ui, sans-serif;
}

/* Fluent thin translucent scrollbars: crisp mouse ergonomics without heavy native chrome */
::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}
::-webkit-scrollbar-track,
::-webkit-scrollbar-corner {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: rgba(100, 116, 139, 0.28);
  background: color-mix(in srgb, var(--ink) 22%, transparent);
  border-radius: 999px;
}
::-webkit-scrollbar-thumb:hover {
  background: rgba(100, 116, 139, 0.46);
  background: color-mix(in srgb, var(--ink) 40%, transparent);
}
`
	case "linux":
		platformCSS = `
/* Linux (GTK 4 / Adwaita): dynamically clear native headerbar buttons on whichever side the desktop places them */
:root {
  --desktop-topbar-h: max(48px, var(--mygo-titlebar-height, 48px));
  --desktop-topbar-pad-left: calc(var(--mygo-titlebar-inset-left, 0px) + 16px);
  --desktop-topbar-pad-left-desktop: calc(var(--mygo-titlebar-inset-left, 0px) + 16px);
  --desktop-topbar-pad-right: calc(var(--mygo-titlebar-inset-right, 108px) + 16px);
  --desktop-rail-top-inset: calc(var(--mygo-titlebar-inset-left, 0px) * 0.55 + 12px);
  --desktop-drawer-top-inset: calc(var(--mygo-titlebar-controls-bottom, 0px) + 8px);
}

body {
  font-family: "Adwaita Sans", "Inter", "Cantarell", "Noto Sans CJK SC", "WenQuanYi Micro Hei", system-ui, sans-serif;
}

/* Thin translucent scrollbars matching GTK 4 / Adwaita overlay feel */
::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}
::-webkit-scrollbar-track,
::-webkit-scrollbar-corner {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: rgba(100, 116, 139, 0.28);
  background: color-mix(in srgb, var(--ink) 22%, transparent);
  border-radius: 999px;
}
::-webkit-scrollbar-thumb:hover {
  background: rgba(100, 116, 139, 0.46);
  background: color-mix(in srgb, var(--ink) 40%, transparent);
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
`
}
