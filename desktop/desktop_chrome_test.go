package main

import (
	"image/color"
	"strings"
	"testing"

	"github.com/dop251/goja"
	"github.com/egoist/mygo"
)

func TestDesktopChromeCSSContracts(t *testing.T) {
	script := desktopChromePreloadScript(false)
	if !strings.Contains(script, "__GLASH_DESKTOP__") || !strings.Contains(script, "contextmenu") {
		t.Fatalf("expected desktop chrome script to install marker and contextmenu guard")
	}

	for _, goos := range []string{"darwin", "windows", "linux"} {
		css := buildDesktopChromeCSS(goos)
		if !strings.Contains(css, "::-webkit-scrollbar") {
			t.Fatalf("expected %s CSS to configure scrollbars", goos)
		}
		if strings.Contains(css, "html, body, *") || strings.Contains(css, "*, *::before, *::after") {
			t.Fatalf("expected %s CSS not to use universal wildcard scrollbar selector", goos)
		}
		if strings.Contains(css, "!important") {
			t.Fatalf("expected %s CSS to use --desktop-* tokens cleanly without !important overrides", goos)
		}
		if strings.Contains(css, ".ui-drawer-popup > header") {
			t.Fatalf("expected %s CSS not to couple directly to internal drawer DOM structure", goos)
		}
		if strings.Contains(css, "body::after") {
			t.Fatalf("expected %s CSS not to contain dead body::after rule", goos)
		}
		if !strings.Contains(css, ".workspace-topbar {\n  --app-region: drag;") {
			t.Fatalf("expected %s CSS to configure --app-region: drag on .workspace-topbar", goos)
		}
		if strings.Contains(css, ".icon-rail,\n.workspace-topbar") || strings.Contains(css, ".workspace-topbar,\n.icon-rail") {
			t.Fatalf("expected %s CSS not to share drag rule with .icon-rail", goos)
		}
		// Inspect every CSS rule block (stripping comments) to guarantee .icon-rail never receives --app-region: drag.
		for _, block := range strings.Split(stripCSSComments(css), "}") {
			parts := strings.SplitN(block, "{", 2)
			if len(parts) != 2 {
				continue
			}
			sel, decl := parts[0], parts[1]
			if strings.Contains(sel, ".icon-rail") && strings.Contains(decl, "app-region: drag") {
				t.Fatalf("expected %s CSS not to put --app-region: drag on .icon-rail; got selector %q", goos, strings.TrimSpace(sel))
			}
		}
	}

	darwinCSS := buildDesktopChromeCSS("darwin")
	if !strings.Contains(darwinCSS, "--desktop-rail-top-inset") || !strings.Contains(darwinCSS, "scrollbar-width: none") {
		t.Fatalf("expected darwin CSS to set rail top inset token and hide macOS scrollbars")
	}

	winCSS := buildDesktopChromeCSS("windows")
	for _, want := range []string{
		"--desktop-topbar-h",
		"--desktop-topbar-pad-right",
		"--mygo-titlebar-inset-right",
		"--desktop-drawer-top-inset",
		"--mygo-titlebar-controls-bottom",
		"::-webkit-scrollbar-thumb",
	} {
		if !strings.Contains(winCSS, want) {
			t.Fatalf("expected windows CSS to contain %q", want)
		}
	}
	if strings.Contains(winCSS, "scrollbar-width: none") {
		t.Fatalf("expected windows CSS to keep thin translucent scrollbar instead of hiding it completely")
	}

	linuxCSS := buildDesktopChromeCSS("linux")
	for _, want := range []string{
		"--desktop-topbar-pad-left",
		"--desktop-topbar-pad-right",
		"--desktop-drawer-top-inset",
		"--mygo-titlebar-inset-left",
		"::-webkit-scrollbar-thumb",
	} {
		if !strings.Contains(linuxCSS, want) {
			t.Fatalf("expected linux CSS to contain %q", want)
		}
	}
}

func TestDesktopChromePreloadWebView2NullDocumentElement(t *testing.T) {
	script := desktopChromePreloadScriptForOS("windows", false)

	// 1. WebView2 AddScriptToExecuteOnDocumentCreated: document.head & document.documentElement are null,
	//    adoptedStyleSheets is supported. Script must NOT throw, must adopt CSS immediately, and register contextmenu.
	t.Run("adoptedStyleSheets at DocumentCreated with null root", func(t *testing.T) {
		vm := goja.New()
		harness := `
			var docListeners = {};
			var winListeners = {};
			function CSSStyleSheet() { this.cssText = ''; }
			CSSStyleSheet.prototype.replaceSync = function (text) { this.cssText = text; };
			var document = {
				readyState: 'loading',
				head: null,
				documentElement: null,
				adoptedStyleSheets: [],
				getElementById: function () { return null; },
				createElement: function (tag) { return { tagName: tag, id: '', textContent: '' }; },
				addEventListener: function (ev, fn) { (docListeners[ev] = docListeners[ev] || []).push(fn); }
			};
			var window = {
				addEventListener: function (ev, fn) { (winListeners[ev] = winListeners[ev] || []).push(fn); }
			};
		`
		if _, err := vm.RunString(harness + "\n" + script); err != nil {
			t.Fatalf("preload script threw with null documentElement: %v", err)
		}
		if n := vm.Get("document").ToObject(vm).Get("adoptedStyleSheets").ToObject(vm).Get("length").ToInteger(); n != 1 {
			t.Fatalf("expected 1 adoptedStyleSheet immediately at DocumentCreated, got %d", n)
		}
		cssVal, err := vm.RunString(`document.adoptedStyleSheets[0].cssText`)
		if err != nil || !strings.Contains(cssVal.String(), "--desktop-topbar-pad-right") {
			t.Fatalf("expected adopted CSS to contain Windows inset token, err=%v", err)
		}
		ctxCount, err := vm.RunString(`(winListeners.contextmenu || []).length`)
		if err != nil || ctxCount.ToInteger() != 1 {
			t.Fatalf("expected contextmenu listener to be registered even when documentElement is null, got %v err=%v", ctxCount, err)
		}
		// Firing DOMContentLoaded must keep exactly 1 sheet (idempotent).
		if _, err := vm.RunString(`document.readyState = 'interactive'; (docListeners.DOMContentLoaded || []).forEach(function (fn) { fn(); });`); err != nil {
			t.Fatalf("DOMContentLoaded handler threw: %v", err)
		}
		if n := vm.Get("document").ToObject(vm).Get("adoptedStyleSheets").ToObject(vm).Get("length").ToInteger(); n != 1 {
			t.Fatalf("expected adoptedStyleSheets length to stay 1 after DOMContentLoaded, got %d", n)
		}
	})

	// 2. Fallback engine without adoptedStyleSheets when document.head & document.documentElement are null:
	//    must NOT throw, must register MutationObserver & DOMContentLoaded, and inject <style> once documentElement arrives.
	t.Run("style tag fallback when documentElement arrives later", func(t *testing.T) {
		vm := goja.New()
		harness := `
			var docListeners = {};
			var winListeners = {};
			var observerCb = null;
			var observerDisconnected = false;
			function MutationObserver(cb) { observerCb = cb; }
			MutationObserver.prototype.observe = function () {};
			MutationObserver.prototype.disconnect = function () { observerDisconnected = true; };
			var children = [];
			var document = {
				readyState: 'loading',
				head: null,
				documentElement: null,
				getElementById: function (id) {
					for (var i = 0; i < children.length; i++) {
						if (children[i].id === id) return children[i];
					}
					return null;
				},
				createElement: function (tag) { return { tagName: tag, id: '', textContent: '' }; },
				addEventListener: function (ev, fn) { (docListeners[ev] = docListeners[ev] || []).push(fn); }
			};
			var window = {
				addEventListener: function (ev, fn) { (winListeners[ev] = winListeners[ev] || []).push(fn); }
			};
		`
		if _, err := vm.RunString(harness + "\n" + script); err != nil {
			t.Fatalf("preload fallback threw with null documentElement: %v", err)
		}
		ctxCount, err := vm.RunString(`(winListeners.contextmenu || []).length`)
		if err != nil || ctxCount.ToInteger() != 1 {
			t.Fatalf("expected contextmenu listener registered in fallback path, got %v err=%v", ctxCount, err)
		}
		// Simulate <html> being created and MutationObserver firing.
		if _, err := vm.RunString(`
			document.documentElement = { appendChild: function (el) { children.push(el); } };
			if (observerCb) observerCb();
		`); err != nil {
			t.Fatalf("MutationObserver retry threw: %v", err)
		}
		styleCount, _ := vm.RunString(`children.length`)
		styleCSS, _ := vm.RunString(`children[0] ? children[0].textContent : ''`)
		disconnected, _ := vm.RunString(`observerDisconnected`)
		if styleCount.ToInteger() != 1 || !strings.Contains(styleCSS.String(), "--desktop-topbar-pad-right") || !disconnected.ToBoolean() {
			t.Fatalf("expected <style> injected once and observer disconnected; count=%v disconnected=%v", styleCount, disconnected)
		}
	})

	// 3. Even if a pathological empty document never creates documentElement, firing load disconnects MutationObserver.
	t.Run("load always disconnects fallback MutationObserver", func(t *testing.T) {
		vm := goja.New()
		harness := `
			var docListeners = {};
			var winListeners = {};
			var observerDisconnected = false;
			function MutationObserver() {}
			MutationObserver.prototype.observe = function () {};
			MutationObserver.prototype.disconnect = function () { observerDisconnected = true; };
			var document = {
				readyState: 'loading',
				head: null,
				documentElement: null,
				getElementById: function () { return null; },
				createElement: function (tag) { return { tagName: tag, id: '', textContent: '' }; },
				addEventListener: function (ev, fn) { (docListeners[ev] = docListeners[ev] || []).push(fn); }
			};
			var window = {
				addEventListener: function (ev, fn) { (winListeners[ev] = winListeners[ev] || []).push(fn); }
			};
		`
		if _, err := vm.RunString(harness + "\n" + script); err != nil {
			t.Fatalf("preload fallback threw: %v", err)
		}
		if _, err := vm.RunString(`(winListeners.load || []).forEach(function (fn) { fn(); });`); err != nil {
			t.Fatalf("load handler threw: %v", err)
		}
		disconnected, _ := vm.RunString(`observerDisconnected`)
		if !disconnected.ToBoolean() {
			t.Fatalf("expected load handler to disconnect MutationObserver even if documentElement never appeared")
		}
	})
}

func TestWindowButtonsThemeForColor(t *testing.T) {
	cases := []struct {
		name string
		c    color.NRGBA
		ok   bool
		want mygo.ThemeSource
	}{
		{"light shell #f1f3f6", color.NRGBA{R: 0xf1, G: 0xf3, B: 0xf6, A: 0xff}, true, mygo.ThemeLight},
		{"dark shell #080a0f", color.NRGBA{R: 0x08, G: 0x0a, B: 0x0f, A: 0xff}, true, mygo.ThemeDark},
		{"missing theme-color", color.NRGBA{}, false, mygo.ThemeSystem},
		{"transparent theme-color", color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x00}, true, mygo.ThemeSystem},
	}
	for _, tc := range cases {
		if got := windowButtonsThemeForColor(tc.c, tc.ok); got != tc.want {
			t.Fatalf("%s: windowButtonsThemeForColor(%+v, %v) = %q, want %q", tc.name, tc.c, tc.ok, got, tc.want)
		}
	}
}

func stripCSSComments(css string) string {
	var out strings.Builder
	for len(css) > 0 {
		start := strings.Index(css, "/*")
		if start < 0 {
			out.WriteString(css)
			break
		}
		out.WriteString(css[:start])
		end := strings.Index(css[start+2:], "*/")
		if end < 0 {
			break
		}
		css = css[start+2+end+2:]
	}
	return out.String()
}
