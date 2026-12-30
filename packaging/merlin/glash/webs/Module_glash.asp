<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="X-UA-Compatible" content="IE=Edge"/>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<meta HTTP-EQUIV="Pragma" CONTENT="no-cache"/>
<meta HTTP-EQUIV="Expires" CONTENT="-1"/>
<link rel="shortcut icon" href="images/favicon.png"/>
<link rel="icon" href="images/favicon.png"/>
<title>软件中心 - Glash 代理控制中心</title>
<link rel="stylesheet" type="text/css" href="index_style.css" />
<link rel="stylesheet" type="text/css" href="form_style.css" />
<link rel="stylesheet" type="text/css" href="usp_style.css" />
<link rel="stylesheet" type="text/css" href="css/element.css" />
<link rel="stylesheet" type="text/css" href="res/softcenter.css" />
<script type="text/javascript" src="/js/jquery.js"></script>
<script type="text/javascript" src="/state.js"></script>
<script type="text/javascript" src="/popup.js"></script>
<script type="text/javascript" src="/help.js"></script>
<script type="text/javascript" src="/validator.js"></script>
<script type="text/javascript" src="/general.js"></script>
<script type="text/javascript" src="/res/softcenter.js"></script>
<style type="text/css">
/* ==================== Theme Variables (Aligned with Koolcenter ASUSWRT / ROG / TUF / TS) ==================== */
#app {
	--g-radius: 8px;
	--g-radius-sm: 5px;
	--g-accent: #4cb5ff;
	--g-accent-soft: rgba(76, 181, 255, 0.16);
	--g-accent-border: rgba(76, 181, 255, 0.42);
	--g-btn-bg: #1b6f8a;
	--g-btn-border: #2992b3;
	--g-btn-hover: #2383a1;
	--g-btn-text: #ffffff;
	--g-surface: rgba(0, 0, 0, 0.22);
	--g-surface-alt: rgba(0, 0, 0, 0.30);
	--g-border: rgba(255, 255, 255, 0.14);
	--g-text: #f0f4f8;
	--g-muted: #b3c3d1;
	--g-input-bg: rgba(15, 22, 26, 0.72);
	--g-input-border: rgba(255, 255, 255, 0.20);
	--g-input-text: #f8fafc;
	--g-code-bg: #11161b;
	--g-code-text: #d6e4ee;
	--g-ok: #34d399;
	--g-warn: #fbbf24;
	--g-err: #f87171;
}
#app[skin="ROG"] {
	--g-accent: #ff4f64;
	--g-accent-soft: rgba(207, 10, 44, 0.22);
	--g-accent-border: rgba(255, 79, 100, 0.48);
	--g-btn-bg: #91071f;
	--g-btn-border: #cf0a2c;
	--g-btn-hover: #b50927;
	--g-surface: rgba(0, 0, 0, 0.36);
	--g-surface-alt: rgba(0, 0, 0, 0.48);
	--g-border: rgba(255, 79, 100, 0.26);
}
#app[skin="TUF"] {
	--g-accent: #f0b429;
	--g-accent-soft: rgba(208, 152, 44, 0.20);
	--g-accent-border: rgba(240, 180, 41, 0.45);
	--g-btn-bg: #92650f;
	--g-btn-border: #d0982c;
	--g-btn-hover: #b07a14;
	--g-surface: rgba(0, 0, 0, 0.34);
	--g-surface-alt: rgba(0, 0, 0, 0.44);
	--g-border: rgba(240, 180, 41, 0.26);
}
#app[skin="TS"] {
	--g-accent: #2ed9c3;
	--g-accent-soft: rgba(46, 217, 195, 0.18);
	--g-accent-border: rgba(46, 217, 195, 0.42);
	--g-btn-bg: #158f80;
	--g-btn-border: #2ed9c3;
	--g-btn-hover: #1ba897;
	--g-surface: rgba(0, 0, 0, 0.32);
	--g-surface-alt: rgba(0, 0, 0, 0.42);
	--g-border: rgba(46, 217, 195, 0.24);
}

.g-wrap {
	padding: 16px 18px 20px;
	color: var(--g-text);
	font-size: 13px;
	line-height: 1.5;
	box-sizing: border-box;
}
.g-wrap * { box-sizing: border-box; }
.g-hidden { display: none !important; }

/* Header */
.g-header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	padding-bottom: 14px;
	border-bottom: 1px solid var(--g-border);
	margin-bottom: 14px;
	flex-wrap: wrap;
}
.g-title-group {
	display: flex;
	align-items: center;
	gap: 10px;
	flex-wrap: wrap;
}
.g-title {
	font-size: 19px;
	font-weight: 700;
	color: var(--g-text);
	letter-spacing: 0.2px;
}
.g-badge {
	display: inline-flex;
	align-items: center;
	padding: 2px 9px;
	border-radius: 999px;
	font-size: 11px;
	font-weight: 600;
	background: var(--g-accent-soft);
	border: 1px solid var(--g-accent-border);
	color: var(--g-accent);
	text-decoration: none;
}
.g-badge-neutral {
	background: rgba(255, 255, 255, 0.08);
	border-color: var(--g-border);
	color: var(--g-muted);
}
.g-badge-ok {
	background: rgba(52, 211, 153, 0.14);
	border-color: rgba(52, 211, 153, 0.40);
	color: var(--g-ok);
}
.g-badge-warn {
	background: rgba(251, 191, 36, 0.14);
	border-color: rgba(251, 191, 36, 0.42);
	color: var(--g-warn);
}

/* Tabs */
.g-tabs {
	display: flex;
	gap: 8px;
	margin-bottom: 14px;
	border-bottom: 1px solid var(--g-border);
	padding-bottom: 10px;
	flex-wrap: wrap;
}
.g-tab {
	padding: 7px 14px;
	border-radius: var(--g-radius-sm);
	border: 1px solid var(--g-border);
	background: var(--g-surface);
	color: var(--g-muted);
	cursor: pointer;
	font-size: 13px;
	font-weight: 600;
	transition: all 0.15s ease;
}
.g-tab:hover { color: var(--g-text); border-color: var(--g-accent-border); }
.g-tab.active {
	background: var(--g-accent-soft);
	border-color: var(--g-accent-border);
	color: var(--g-accent);
}

/* Buttons */
.g-btn {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	gap: 6px;
	padding: 7px 14px;
	border-radius: var(--g-radius-sm);
	border: 1px solid var(--g-border);
	background: var(--g-surface-alt);
	color: var(--g-text);
	font-size: 12.5px;
	font-weight: 600;
	cursor: pointer;
	text-decoration: none;
	transition: all 0.15s ease;
}
.g-btn:hover { border-color: var(--g-accent-border); background: rgba(255, 255, 255, 0.12); }
.g-btn-primary {
	background: var(--g-btn-bg);
	border-color: var(--g-btn-border);
	color: var(--g-btn-text);
}
.g-btn-primary:hover { background: var(--g-btn-hover); }
.g-btn-danger {
	background: rgba(239, 68, 68, 0.16);
	border-color: rgba(248, 113, 113, 0.45);
	color: #fecaca;
}
.g-btn-danger:hover { background: rgba(239, 68, 68, 0.28); }
.g-btn-warn {
	background: rgba(245, 158, 11, 0.16);
	border-color: rgba(251, 191, 36, 0.45);
	color: #fde68a;
}
.g-btn-warn:hover { background: rgba(245, 158, 11, 0.26); }
.g-btn:disabled { opacity: 0.55; cursor: not-allowed; }

/* Alerts */
.g-alert {
	padding: 10px 12px;
	border-radius: var(--g-radius-sm);
	border: 1px solid var(--g-accent-border);
	background: var(--g-accent-soft);
	color: var(--g-text);
	margin-bottom: 12px;
	font-size: 12.5px;
}
.g-alert-warn {
	border-color: rgba(251, 191, 36, 0.45);
	background: rgba(245, 158, 11, 0.14);
	color: #fef3c7;
}
.g-alert-ok {
	border-color: rgba(52, 211, 153, 0.42);
	background: rgba(16, 185, 129, 0.12);
}

/* Status Cards */
.g-grid {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 10px;
	margin-bottom: 14px;
}
.g-card {
	background: var(--g-surface);
	border: 1px solid var(--g-border);
	border-radius: var(--g-radius);
	padding: 12px 14px;
}
.g-card-label {
	font-size: 11.5px;
	color: var(--g-muted);
	margin-bottom: 4px;
	display: flex;
	align-items: center;
	justify-content: space-between;
}
.g-card-value {
	font-size: 15px;
	font-weight: 700;
	color: var(--g-text);
	display: flex;
	align-items: center;
	gap: 7px;
}
.g-card-sub {
	font-size: 11.5px;
	color: var(--g-muted);
	margin-top: 5px;
	word-break: break-all;
}
.g-dot {
	display: inline-block;
	width: 9px;
	height: 9px;
	border-radius: 50%;
	background: #64748b;
	flex-shrink: 0;
}
.g-dot-ok { background: var(--g-ok); box-shadow: 0 0 8px rgba(52, 211, 153, 0.6); }
.g-dot-warn { background: var(--g-warn); box-shadow: 0 0 8px rgba(251, 191, 36, 0.5); }
.g-dot-err { background: var(--g-err); }

/* Action Toolbar */
.g-actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	margin-bottom: 14px;
}

/* Embedded Console Frame */
.g-iframe-box {
	border: 1px solid var(--g-border);
	border-radius: var(--g-radius);
	overflow: hidden;
	background: #0d1117;
	margin-top: 10px;
}
.g-iframe-box iframe {
	width: 100%;
	height: 680px;
	border: 0;
	display: block;
}

/* Sections & Form */
.g-section {
	background: var(--g-surface);
	border: 1px solid var(--g-border);
	border-radius: var(--g-radius);
	padding: 14px;
	margin-bottom: 12px;
}
.g-section-title {
	font-size: 14px;
	font-weight: 700;
	color: var(--g-accent);
	margin-bottom: 10px;
	padding-bottom: 6px;
	border-bottom: 1px solid var(--g-border);
}
.g-form-row {
	display: grid;
	grid-template-columns: 195px minmax(0, 1fr);
	gap: 10px;
	align-items: start;
	padding: 7px 0;
	border-bottom: 1px dashed rgba(255, 255, 255, 0.07);
}
.g-form-row:last-child { border-bottom: 0; padding-bottom: 0; }
.g-form-label {
	font-weight: 600;
	color: var(--g-text);
	padding-top: 4px;
}
.g-form-help {
	font-size: 11.5px;
	color: var(--g-muted);
	margin-top: 4px;
}
.g-input, .g-select {
	width: 100%;
	max-width: 380px;
	padding: 6px 9px;
	border-radius: var(--g-radius-sm);
	border: 1px solid var(--g-input-border);
	background: var(--g-input-bg);
	color: var(--g-input-text);
	font-size: 12.5px;
	outline: none;
}
.g-input:focus, .g-select:focus { border-color: var(--g-accent); }
.g-inline-group {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
}
.g-check-label {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	cursor: pointer;
	padding-top: 4px;
}
.g-check-label input[type="checkbox"] {
	width: 15px;
	height: 15px;
	accent-color: var(--g-accent);
	cursor: pointer;
}
.g-usb-chips {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	margin-top: 6px;
}
.g-chip {
	padding: 3px 9px;
	border-radius: 999px;
	border: 1px solid var(--g-accent-border);
	background: var(--g-accent-soft);
	color: var(--g-accent);
	font-size: 11.5px;
	cursor: pointer;
}
.g-chip:hover { filter: brightness(1.15); }

/* Logs & Modal */
.g-log-box {
	width: 100%;
	min-height: 360px;
	max-height: 500px;
	overflow: auto;
	padding: 12px;
	border-radius: var(--g-radius-sm);
	border: 1px solid var(--g-border);
	background: var(--g-code-bg);
	color: var(--g-code-text);
	font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
	font-size: 12px;
	line-height: 1.5;
	white-space: pre-wrap;
	word-break: break-word;
}
.g-modal-mask {
	position: fixed;
	inset: 0;
	background: rgba(0, 0, 0, 0.72);
	z-index: 9999;
	display: flex;
	align-items: center;
	justify-content: center;
	padding: 18px;
}
.g-modal {
	width: 100%;
	max-width: 680px;
	background: #182026;
	border: 1px solid var(--g-accent-border);
	border-radius: var(--g-radius);
	padding: 16px;
	color: var(--g-text);
	box-shadow: 0 20px 50px rgba(0, 0, 0, 0.6);
}
.g-modal-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin-bottom: 10px;
	font-size: 15px;
	font-weight: 700;
}
.g-toast {
	position: fixed;
	bottom: 24px;
	right: 24px;
	background: #101820;
	border: 1px solid var(--g-accent-border);
	color: var(--g-text);
	padding: 10px 16px;
	border-radius: var(--g-radius);
	font-size: 13px;
	z-index: 10000;
	box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
}
</style>
<script type="text/javascript">
var db_glash = {};
var glash_status = {};
var status_timer = null;
var log_poll_timer = null;
var toast_timer = null;
var iframe_visible = false;
var last_usb_chips_html = "";
var last_modal_log_text = "";

var FIELD_TEXT = [
	"glash_listen_port",
	"glash_data_dir",
	"glash_core_storage",
	"glash_core_variant",
	"glash_github_mirror",
	"glash_start_timeout",
	"glash_mem_limit",
	"glash_mihomo_mem_limit",
	"glash_mihomo_gogc",
	"glash_proxy_mode",
	"glash_tun_device",
	"glash_redir_port",
	"glash_tproxy_port",
	"glash_routing_mark",
	"glash_fw_mark",
	"glash_route_table",
	"glash_bypass_lan_ips",
	"glash_bypass_dst_ips",
	"glash_dns_mode",
	"glash_dns_port"
];
var FIELD_CHECK = [
	"glash_enable",
	"glash_auto_download_core",
	"glash_geodata_lite",
	"glash_allow_iframe",
	"glash_watchdog_cron",
	"glash_low_memory",
	"glash_ipv6_proxy",
	"glash_proxy_router",
	"glash_bypass_quic",
	"glash_dns_hijack"
];

function menu_hook(title, tab) {
	tabtitle[tabtitle.length - 1] = new Array("", "Glash 代理控制中心");
	tablink[tablink.length - 1] = new Array("", "Module_glash.asp");
}

function set_skin() {
	var app = document.getElementById("app");
	if (!app) return;
	var skin = (app.getAttribute("skin") || "").toUpperCase();
	if (skin === "TX") skin = "TS";
	if (skin !== "ROG" && skin !== "TS" && skin !== "TUF" && skin !== "ASUSWRT") {
		try {
			if (typeof rog_support !== "undefined" && rog_support) skin = "ROG";
			else if (typeof isSupport === "function" && isSupport("TUF_UI")) skin = "TUF";
			else if (typeof isSupport === "function" && isSupport("TS_UI")) skin = "TS";
			else skin = "ASUSWRT";
		} catch (e) {
			skin = "ASUSWRT";
		}
	}
	app.setAttribute("skin", skin);
}

function showToast(msg) {
	var el = E("g_toast");
	if (!el) return;
	el.textContent = msg;
	el.classList.remove("g-hidden");
	if (toast_timer) clearTimeout(toast_timer);
	toast_timer = setTimeout(function() {
		el.classList.add("g-hidden");
	}, 2800);
}

function switchTab(name) {
	var tabs = ["overview", "settings", "logs"];
	for (var i = 0; i < tabs.length; i++) {
		var t = tabs[i];
		var btn = E("tab_btn_" + t);
		var pane = E("tab_pane_" + t);
		if (btn) btn.classList.toggle("active", t === name);
		if (pane) pane.classList.toggle("g-hidden", t !== name);
	}
	if (name === "logs") {
		refreshRunLogs();
	}
}

function consoleUrl() {
	var host = window.location.hostname || glash_status.lan_ip || "192.168.50.1";
	var port = (E("glash_listen_port") && E("glash_listen_port").value) || glash_status.listen_port || db_glash.glash_listen_port || "9090";
	return "http://" + host + ":" + port + "/";
}

function openConsoleNewTab() {
	window.open(consoleUrl(), "_blank", "noopener");
}

function toggleConsoleIframe() {
	iframe_visible = !iframe_visible;
	var box = E("g_iframe_box");
	var frame = E("g_console_iframe");
	var btn = E("g_iframe_toggle_btn");
	if (iframe_visible) {
		box.classList.remove("g-hidden");
		frame.src = consoleUrl();
		btn.textContent = "收起内嵌控制台";
	} else {
		box.classList.add("g-hidden");
		frame.src = "about:blank";
		btn.textContent = "内嵌打开控制台";
	}
}

function updateProxyVisibility() {
	var mode = E("glash_proxy_mode") ? E("glash_proxy_mode").value : "off";
	var dnsMode = E("glash_dns_mode") ? E("glash_dns_mode").value : "none";
	E("row_tun_device").classList.toggle("g-hidden", mode !== "tun");
	E("row_redir_port").classList.toggle("g-hidden", mode !== "redir-tproxy" && mode !== "redir");
	E("row_tproxy_port").classList.toggle("g-hidden", mode !== "redir-tproxy" && mode !== "tproxy");
	E("row_proxy_router").classList.toggle("g-hidden", mode === "off" || mode === "tun");
	E("row_bypass_quic").classList.toggle("g-hidden", mode === "off" || mode === "redir");
	E("row_ipv6_proxy").classList.toggle("g-hidden", mode === "off" || mode === "redir" || mode === "redir-tproxy");
	E("row_dns_port").classList.toggle("g-hidden", dnsMode === "none");
	E("row_dns_hijack").classList.toggle("g-hidden", dnsMode === "none");
	if (E("g_warn_dns_no_proxy")) {
		E("g_warn_dns_no_proxy").classList.toggle("g-hidden", !(mode === "off" && dnsMode === "dnsmasq"));
	}
}

function initial() {
	set_skin();
	show_menu(menu_hook);
	get_dbus_data(function() {
		updateProxyVisibility();
		pollStatus();
	});
}

function get_dbus_data(onDone) {
	$.ajax({
		type: "GET",
		url: "/_api/glash",
		dataType: "json",
		cache: false,
		async: true,
		success: function(data) {
			db_glash = (data && data.result && data.result[0]) ? data.result[0] : {};
			conf2obj();
			if (typeof onDone === "function") onDone();
		},
		error: function() {
			if (typeof onDone === "function") onDone();
		}
	});
}

function conf2obj() {
	var defaults = {
		glash_enable: "1",
		glash_listen_port: "9090",
		glash_data_dir: "/koolshare/glash",
		glash_core_storage: "tmp",
		glash_core_variant: "official",
		glash_auto_download_core: "1",
		glash_geodata_lite: "1",
		glash_github_mirror: "",
		glash_start_timeout: "30s",
		glash_allow_iframe: "1",
		glash_watchdog_cron: "1",
		glash_low_memory: "0",
		glash_mem_limit: "32MiB",
		glash_mihomo_mem_limit: "256MiB",
		glash_mihomo_gogc: "60",
		glash_proxy_mode: "off",
		glash_tun_device: "glash0",
		glash_redir_port: "7893",
		glash_tproxy_port: "7894",
		glash_routing_mark: "255",
		glash_fw_mark: "256",
		glash_route_table: "100",
		glash_ipv6_proxy: "0",
		glash_proxy_router: "1",
		glash_bypass_quic: "0",
		glash_bypass_lan_ips: "",
		glash_bypass_dst_ips: "",
		glash_dns_mode: "none",
		glash_dns_port: "1053",
		glash_dns_hijack: "1"
	};

	for (var i = 0; i < FIELD_TEXT.length; i++) {
		var k = FIELD_TEXT[i];
		var el = E(k);
		if (!el) continue;
		var v = (typeof db_glash[k] !== "undefined" && db_glash[k] !== "") ? db_glash[k] : defaults[k];
		el.value = v;
	}
	for (var j = 0; j < FIELD_CHECK.length; j++) {
		var ck = FIELD_CHECK[j];
		var cel = E(ck);
		if (!cel) continue;
		var cv = (typeof db_glash[ck] !== "undefined" && db_glash[ck] !== "") ? db_glash[ck] : defaults[ck];
		cel.checked = (cv === "1" || cv === "true");
	}
	if (db_glash["glash_version"]) {
		E("g_plugin_ver_badge").textContent = "插件 v" + db_glash["glash_version"];
	}
}

function collectFields() {
	var fields = {};
	for (var i = 0; i < FIELD_TEXT.length; i++) {
		var k = FIELD_TEXT[i];
		if (E(k)) fields[k] = E(k).value.trim();
	}
	for (var j = 0; j < FIELD_CHECK.length; j++) {
		var ck = FIELD_CHECK[j];
		if (E(ck)) fields[ck] = E(ck).checked ? "1" : "0";
	}
	return fields;
}

function formatMemKB(kb) {
	kb = parseInt(kb || 0, 10);
	if (!kb || kb <= 0) return "-";
	if (kb >= 1024) return (kb / 1024).toFixed(1) + " MB";
	return kb + " KB";
}

function pollStatus() {
	if (status_timer) {
		clearTimeout(status_timer);
		status_timer = null;
	}
	var postData = {
		id: parseInt(Math.random() * 100000000, 10),
		method: "glash_status.sh",
		params: [],
		fields: ""
	};
	$.ajax({
		type: "POST",
		cache: false,
		url: "/_api/",
		data: JSON.stringify(postData),
		dataType: "json",
		success: function() {
			fetchStatusJson();
			status_timer = setTimeout(pollStatus, 8000);
		},
		error: function() {
			status_timer = setTimeout(pollStatus, 8000);
		}
	});
}

function fetchStatusJson() {
	$.ajax({
		type: "GET",
		url: "/_temp/glash_status.json",
		cache: false,
		dataType: "json",
		success: function(st) {
			glash_status = st || {};
			renderStatus(glash_status);
		}
	});
}

function renderStatus(st) {
	if (st.plugin_version) {
		E("g_plugin_ver_badge").textContent = "插件 v" + st.plugin_version;
	}
	if (st.router_model) {
		E("g_model_badge").textContent = st.router_model + " · " + (st.arch || "");
		E("g_model_badge").classList.remove("g-hidden");
	}

	// Card 1: glashd
	var gDot = E("g_dot_glashd");
	gDot.className = "g-dot " + (st.glashd_running ? "g-dot-ok" : "g-dot-err");
	E("g_val_glashd").textContent = st.glashd_running ? ("运行中 (PID " + st.glashd_pid + ")") : "未运行";
	E("g_sub_glashd").textContent = "内存 " + formatMemKB(st.glashd_mem_kb) + " · 直连地址 http://" + (st.lan_ip || "192.168.50.1") + ":" + (st.listen_port || 9090) + (st.glashd_version ? (" · " + st.glashd_version) : "");

	// Card 2: Mihomo
	var mDot = E("g_dot_mihomo");
	if (st.core_downloading) {
		mDot.className = "g-dot g-dot-warn";
		E("g_val_mihomo").textContent = "正在下载内核...";
	} else if (st.mihomo_running) {
		mDot.className = "g-dot g-dot-ok";
		E("g_val_mihomo").textContent = "运行中 (PID " + st.mihomo_pid + ")";
	} else if (st.mihomo_installed) {
		mDot.className = "g-dot g-dot-warn";
		E("g_val_mihomo").textContent = "已安装（待配置订阅/启动）";
	} else {
		mDot.className = "g-dot g-dot-err";
		E("g_val_mihomo").textContent = "尚未下载 Mihomo 内核";
	}
	E("g_sub_mihomo").textContent = st.mihomo_installed
		? ("内存 " + formatMemKB(st.mihomo_mem_kb) + " · " + (st.mihomo_version || st.mihomo_bin))
		: ("目标路径：" + (st.mihomo_bin || "-"));

	// Card 3: Transparent Proxy & DNS
	var fDot = E("g_dot_fw");
	fDot.className = "g-dot " + (st.fw_active ? "g-dot-ok" : "g-dot-warn");
	var modeMap = {
		"off": "仅代理端口（未接管防火墙）",
		"tun": "TUN 虚拟网卡透明代理",
		"redir-tproxy": "TCP REDIRECT + UDP TProxy",
		"tproxy": "全 TProxy (TCP+UDP)",
		"redir": "纯 TCP REDIRECT"
	};
	var activeModeLabel = st.fw_active ? ("已激活：" + (modeMap[st.fw_mode] || st.fw_mode)) : ("未激活（配置：" + (modeMap[st.proxy_mode] || st.proxy_mode || "off") + "）");
	E("g_val_fw").textContent = activeModeLabel;
	var dnsDesc = st.dns_active ? ("DNS 已接管 (" + (st.dns_backend || "dnsmasq") + ")") : ("DNS 未接管 (配置：" + (st.dns_mode || "none") + ")");
	var capDesc = "TUN " + (st.tun_supported ? "✓" : "✗") + " · TProxy " + (st.tproxy_supported ? "✓" : "?");
	E("g_sub_fw").textContent = dnsDesc + " · 内核能力：" + capDesc;

	// Card 4: Router Hardware & Storage
	var storageTag = (st.core_storage === "tmp")
		? ("无 U 盘内存盘模式 · /tmp 剩 " + (st.tmp_avail_mb || "?") + " MB")
		: ("数据目录剩 " + (st.data_avail_mb || "?") + " MB");
	E("g_val_sys").textContent = (st.router_model || "ASUS") + " (" + (st.mem_total_mb || "?") + " MB RAM)";
	E("g_sub_sys").textContent = "JFFS 剩余 " + (st.jffs_avail_mb || "?") + " MB · " + storageTag + " · Kernel " + (st.kernel || "?");

	// Contextual Alerts
	E("g_alert_no_core").classList.toggle("g-hidden", !!st.mihomo_installed || !!st.core_downloading);
	E("g_alert_jffs_scripts").classList.toggle("g-hidden", st.jffs_scripts_enabled === "1" || st.dns_mode !== "dnsmasq");
	E("g_alert_low_space").classList.toggle("g-hidden", st.core_storage === "tmp" || !(typeof st.data_avail_mb === "number" && st.data_avail_mb < 40));

	// Render USB mount quick-select chips in Settings (only mutate DOM when content changes)
	var chipsBox = E("g_usb_chips");
	if (chipsBox) {
		var html = '<span class="g-chip" onclick="pickDataDir(\'/koolshare/glash\')">JFFS 默认 (/koolshare/glash · 剩 ' + (st.jffs_avail_mb || "?") + 'MB)</span>';
		if (st.usb_mounts && st.usb_mounts.length > 0) {
			for (var i = 0; i < st.usb_mounts.length; i++) {
				var u = st.usb_mounts[i];
				html += '<span class="g-chip" onclick="pickDataDir(\'' + u.path.replace(/'/g, "\\'") + '\')">USB: ' + u.path + ' (剩 ' + u.avail_mb + 'MB)</span>';
			}
		}
		if (html !== last_usb_chips_html) {
			last_usb_chips_html = html;
			chipsBox.innerHTML = html;
		}
	}
}

function pickDataDir(path) {
	if (E("glash_data_dir")) {
		E("glash_data_dir").value = path;
		showToast("已选择数据目录：" + path + "（点击「保存并应用」生效）");
	}
}

function runAction(actionCode, title, sendFields) {
	var fields = sendFields ? collectFields() : "";
	var postData = {
		id: parseInt(Math.random() * 100000000, 10),
		method: "glash_config.sh",
		params: [actionCode],
		fields: fields
	};

	E("g_modal_title").textContent = title;
	last_modal_log_text = "";
	E("g_modal_log").textContent = "正在下发指令，请稍候...\n";
	E("g_modal_close_btn").disabled = true;
	E("g_modal_mask").classList.remove("g-hidden");

	$.ajax({
		type: "POST",
		cache: false,
		url: "/_api/",
		data: JSON.stringify(postData),
		dataType: "json",
		success: function() {
			startLogPoll();
		},
		error: function() {
			E("g_modal_log").textContent += "\n请求 /_api/ 失败，请确认软件中心 httpdb 正常运行！";
			E("g_modal_close_btn").disabled = false;
		}
	});
}

function startLogPoll() {
	if (log_poll_timer) clearTimeout(log_poll_timer);
	$.ajax({
		type: "GET",
		url: "/_temp/glash_submit_log.txt",
		cache: false,
		dataType: "text",
		success: function(text) {
			var finished = text.indexOf("XU6J03M16") !== -1;
			var clean = text.replace(/XU6J03M16/g, "").replace(/GLASH_RESULT=(OK|FAIL)/g, "").trim();
			var display = clean || "正在执行...";
			var box = E("g_modal_log");
			if (display !== last_modal_log_text) {
				var nearBottom = (box.scrollHeight - box.scrollTop - box.clientHeight) <= 32;
				last_modal_log_text = display;
				box.textContent = display;
				if (nearBottom) {
					box.scrollTop = box.scrollHeight;
				}
			}
			if (finished) {
				E("g_modal_close_btn").disabled = false;
				get_dbus_data(function() {
					updateProxyVisibility();
					pollStatus();
				});
				if (text.indexOf("GLASH_RESULT=FAIL") !== -1) {
					showToast("执行完成（存在错误，请查看日志）");
				} else {
					showToast("操作已成功完成");
				}
			} else {
				log_poll_timer = setTimeout(startLogPoll, 650);
			}
		},
		error: function() {
			log_poll_timer = setTimeout(startLogPoll, 800);
		}
	});
}

function closeLogModal() {
	if (log_poll_timer) {
		clearTimeout(log_poll_timer);
		log_poll_timer = null;
	}
	E("g_modal_mask").classList.add("g-hidden");
}

function saveAndApply() {
	runAction(1, "保存并应用 Glash 配置", true);
}

function downloadCore() {
	// Save mirror/variant/data_dir first together with download action.
	runAction(2, "下载 / 更新 Mihomo 内核与 GeoData", true);
}

function upgradePlugin() {
	// Save mirror setting first together with plugin self-update action.
	runAction(8, "在线检查并更新 Glash 梅林插件", true);
}

function refreshRunLogs() {
	var postData = {
		id: parseInt(Math.random() * 100000000, 10),
		method: "glash_config.sh",
		params: [5],
		fields: ""
	};
	$.ajax({
		type: "POST",
		cache: false,
		url: "/_api/",
		data: JSON.stringify(postData),
		dataType: "json",
		success: function() {
			$.ajax({
				type: "GET",
				url: "/_temp/glash_run_log.txt",
				cache: false,
				dataType: "text",
				success: function(txt) {
					var el = E("g_run_log_view");
					el.textContent = txt || "暂无日志";
					el.scrollTop = el.scrollHeight;
				}
			});
		}
	});
}

function clearRunLogs() {
	var postData = {
		id: parseInt(Math.random() * 100000000, 10),
		method: "glash_config.sh",
		params: [6],
		fields: ""
	};
	$.ajax({
		type: "POST",
		cache: false,
		url: "/_api/",
		data: JSON.stringify(postData),
		dataType: "json",
		success: function() {
			E("g_run_log_view").textContent = "日志已清空。";
			showToast("运行日志已清空");
		}
	});
}
</script>
</head>
<body id="app" skin='<% nvram_get("sc_skin"); %>' onload="initial();">
<div id="TopBanner"></div>
<div id="Loading" class="popup_bg"></div>
<iframe name="hidden_frame" id="hidden_frame" src="" width="0" height="0" frameborder="0"></iframe>
<form method="POST" name="form" action="/applydb.cgi?p=glash" target="hidden_frame">
<input type="hidden" name="current_page" value="Module_glash.asp"/>
<input type="hidden" name="next_page" value="Module_glash.asp"/>
<input type="hidden" name="group_id" value=""/>
<input type="hidden" name="modified" value="0"/>
<input type="hidden" name="action_mode" value=""/>
<input type="hidden" name="action_script" value=""/>
<input type="hidden" name="action_wait" value="5"/>
<input type="hidden" name="first_time" value=""/>
<input type="hidden" name="preferred_lang" id="preferred_lang" value='<% nvram_get("preferred_lang"); %>'/>
<input type="hidden" name="firmver" value='<% nvram_get("firmver"); %>'/>
<table class="content" align="center" cellpadding="0" cellspacing="0">
	<tr>
		<td width="17">&nbsp;</td>
		<td valign="top" width="202">
			<div id="mainMenu"></div>
			<div id="subMenu"></div>
		</td>
		<td valign="top">
			<div id="tabMenu" class="submenuBlock"></div>
			<table width="98%" border="0" align="left" cellpadding="0" cellspacing="0">
				<tr>
					<td align="left" valign="top">
						<table width="760px" border="0" cellpadding="0" cellspacing="0" bordercolor="#6b8fa3" class="FormTitle" id="FormTitle">
							<tr>
								<td bgcolor="#4D595D" colspan="3" valign="top">
									<div class="g-wrap">
										<!-- Header -->
										<div class="g-header">
											<div class="g-title-group">
												<span class="g-title">Glash · Mihomo 代理控制中心</span>
												<span id="g_plugin_ver_badge" class="g-badge">插件 v3.8.0</span>
												<span id="g_model_badge" class="g-badge g-badge-neutral g-hidden"></span>
												<a class="g-badge" href="https://github.com/gangz1o/clash4docker" target="_blank" rel="noopener noreferrer">GitHub ↗</a>
											</div>
											<div>
												<button type="button" class="g-btn" onclick="reload_Soft_Center();">返回软件中心</button>
											</div>
										</div>

										<!-- Tabs -->
										<div class="g-tabs">
											<button type="button" id="tab_btn_overview" class="g-tab active" onclick="switchTab('overview');">概览与控制台</button>
											<button type="button" id="tab_btn_settings" class="g-tab" onclick="switchTab('settings');">透明代理与存储设置</button>
											<button type="button" id="tab_btn_logs" class="g-tab" onclick="switchTab('logs');">运行日志</button>
										</div>

										<!-- Tab 1: Overview & Console -->
										<div id="tab_pane_overview">
											<div id="g_alert_no_core" class="g-alert g-alert-warn g-hidden">
												<b>提示：</b>尚未检测到 Mihomo 内核。请先在下方点击 <b>「下载 / 更新 Mihomo 内核」</b>（国内建议先在「透明代理与存储设置」中填入 GitHub 加速镜像，如 <code>https://ghfast.top</code>，或将数据目录指向 USB U 盘）。
											</div>
											<div id="g_alert_jffs_scripts" class="g-alert g-alert-warn g-hidden">
												<b>提示：</b>已开启 <code>dnsmasq</code> 上游转发，但检测到路由器尚未开启 <b>Enable JFFS custom scripts and configs</b>（系统管理 → 系统设置）。请开启并应用，以便 <code>dnsmasq.postconf</code> 实现断电自动恢复。
											</div>
											<div id="g_alert_low_space" class="g-alert g-alert-warn g-hidden">
												<b>存储空间提醒：</b>当前数据目录剩余空间不足 40 MB。若不插 U 盘，请切到「透明代理与存储设置」将 <b>内核存放位置</b> 选为 <b>无 U 盘内存盘模式（/tmp）</b>；或点选 USB 目录存放。
											</div>

											<div class="g-grid">
												<div class="g-card">
													<div class="g-card-label"><span>Glash 控制面 (glashd)</span></div>
													<div class="g-card-value"><span id="g_dot_glashd" class="g-dot"></span><span id="g_val_glashd">检测中...</span></div>
													<div id="g_sub_glashd" class="g-card-sub">正在读取状态...</div>
												</div>
												<div class="g-card">
													<div class="g-card-label"><span>Mihomo 代理内核</span></div>
													<div class="g-card-value"><span id="g_dot_mihomo" class="g-dot"></span><span id="g_val_mihomo">检测中...</span></div>
													<div id="g_sub_mihomo" class="g-card-sub">正在读取状态...</div>
												</div>
												<div class="g-card">
													<div class="g-card-label"><span>梅林透明代理 &amp; DNS 联动</span></div>
													<div class="g-card-value"><span id="g_dot_fw" class="g-dot"></span><span id="g_val_fw">检测中...</span></div>
													<div id="g_sub_fw" class="g-card-sub">仅在 Mihomo 实际就绪时自动接管，停服/崩溃自动撤回</div>
												</div>
												<div class="g-card">
													<div class="g-card-label"><span>路由器硬件与存储</span></div>
													<div class="g-card-value"><span id="g_val_sys">检测中...</span></div>
													<div id="g_sub_sys" class="g-card-sub">正在读取存储空间...</div>
												</div>
											</div>

											<div class="g-actions">
												<button type="button" class="g-btn g-btn-primary" onclick="openConsoleNewTab();">打开 Glash 完整控制台 ↗</button>
												<button type="button" id="g_iframe_toggle_btn" class="g-btn" onclick="toggleConsoleIframe();">内嵌打开控制台</button>
												<button type="button" class="g-btn" onclick="downloadCore();">下载 / 更新 Mihomo 内核</button>
												<button type="button" class="g-btn" onclick="upgradePlugin();">检查 / 更新插件</button>
												<button type="button" class="g-btn" onclick="runAction(3, '启动 / 重启 Glash 服务', false);">启动 / 重启服务</button>
												<button type="button" class="g-btn g-btn-danger" onclick="runAction(4, '停止并停用 Glash 服务', false);">停止并停用（卸载前点此）</button>
												<button type="button" class="g-btn g-btn-warn" onclick="runAction(7, '紧急恢复网络（重置为直连并保留控制台）', false);">紧急恢复网络</button>
											</div>

											<div class="g-alert">
												<b>零断网使用流程：</b>① 下载 Mihomo 内核 → ② 点击上方 <b>打开 Glash 完整控制台</b> 导入机场订阅或分享链接，确认节点正常启动 → ③ 切到 <b>透明代理与存储设置</b> 开启 <b>TUN（BE88U 推荐）</b> 或 <b>TCP REDIRECT + UDP TProxy</b> 及 <b>dnsmasq 转发</b>，保存生效！
											</div>

											<div id="g_iframe_box" class="g-iframe-box g-hidden">
												<iframe id="g_console_iframe" src="about:blank"></iframe>
											</div>
										</div>

										<!-- Tab 2: Settings -->
										<div id="tab_pane_settings" class="g-hidden">
											<div class="g-section">
												<div class="g-section-title">基础服务与存储目录</div>

												<div class="g-form-row">
													<div class="g-form-label">启用 Glash 服务</div>
													<div>
														<label class="g-check-label">
															<input type="checkbox" id="glash_enable" />
															<span>开机自启并保持 glashd 控制面运行（卸载插件前需取消勾选或点击首页「停止并停用」）</span>
														</label>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">Web 控制台监听端口</div>
													<div>
														<input type="text" id="glash_listen_port" class="g-input" style="max-width:140px;" placeholder="9090" />
														<div class="g-form-help">默认 <code>9090</code>，浏览器访问 <code>http://路由器IP:端口</code>。</div>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">内核与 GeoData 存放位置</div>
													<div>
														<select id="glash_core_storage" class="g-select">
															<option value="tmp">无 U 盘内存盘模式（/tmp/glash-runtime，不占 JFFS，开机自动拉取 · RT-BE88U 推荐）</option>
															<option value="data">持久化到数据目录（适合插 U 盘或大 JFFS 机型）</option>
														</select>
														<div class="g-form-help">无 U 盘模式：订阅/规则/设置永久保存在 JFFS（仅占 ~1MB），Mihomo 内核、GeoData 与规则集缓存在 RAM 内存盘中，绝不撑爆 44MB JFFS；路由器重启后自动后台恢复。</div>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">配置数据目录</div>
													<div>
														<input type="text" id="glash_data_dir" class="g-input" placeholder="/koolshare/glash" />
														<div id="g_usb_chips" class="g-usb-chips"></div>
														<div class="g-form-help">默认 <code>/koolshare/glash</code> 持久化保存订阅与规则；若已插 U 盘且希望内核也永久保存，可点选上方 USB 芯片并将存放位置改为「持久化到数据目录」。</div>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">Mihomo 内核变体</div>
													<div>
														<select id="glash_core_variant" class="g-select" style="max-width:260px;">
															<option value="official">Official 官方 Mihomo（推荐）</option>
															<option value="smart">Smart Mihomo（LightGBM 智能选路）</option>
														</select>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">GitHub 加速镜像前缀</div>
													<div>
														<input type="text" id="glash_github_mirror" class="g-input" placeholder="留空直连，国内可填 https://ghfast.top" />
														<div class="g-form-help">用于冷启动下载 Mihomo 内核与 GeoData。</div>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">精简 GeoData 与辅助选项</div>
													<div style="display:flex;flex-direction:column;gap:4px;">
														<label class="g-check-label">
															<input type="checkbox" id="glash_geodata_lite" />
															<span>精简 GeoData 模式（仅下载 <code>geoip.metadb</code>，节省约 25MB JFFS 空间；USB 目录可关闭）</span>
														</label>
														<label class="g-check-label">
															<input type="checkbox" id="glash_auto_download_core" />
															<span>启动时若缺失 Mihomo 内核则在后台自动下载</span>
														</label>
														<label class="g-check-label">
															<input type="checkbox" id="glash_watchdog_cron" />
															<span>启用每分钟看门狗保活（<code>cru</code> 定时检查，防止异常退出）</span>
														</label>
														<label class="g-check-label">
															<input type="checkbox" id="glash_allow_iframe" />
															<span>允许在软件中心页面内嵌显示 Glash 控制台</span>
														</label>
													</div>
												</div>
											</div>

											<div class="g-section">
												<div class="g-section-title">梅林透明代理与 DNS 联动</div>

												<div class="g-form-row">
													<div class="g-form-label">透明代理模式</div>
													<div>
														<select id="glash_proxy_mode" class="g-select" onchange="updateProxyVisibility();">
															<option value="off">仅代理端口（关闭透明代理，零网络改动）</option>
															<option value="tun">TUN 虚拟网卡模式（RT-BE88U / 3006 推荐，全协议接管）</option>
															<option value="redir-tproxy">iptables TCP REDIRECT + UDP TProxy（经典高兼容）</option>
															<option value="tproxy">全 TProxy 模式（TCP + UDP 统一 mangle 接管）</option>
															<option value="redir">纯 TCP REDIRECT 模式（零内核模块依赖兜底）</option>
														</select>
														<div class="g-form-help">已自动为梅林禁用 <code>tun.auto-redirect</code>（规避无 nftables 报错），并在 <code>nat-start</code> 时自动重挂规则。</div>
													</div>
												</div>

												<div id="row_tun_device" class="g-form-row">
													<div class="g-form-label">TUN 网卡名称</div>
													<div>
														<input type="text" id="glash_tun_device" class="g-input" style="max-width:180px;" placeholder="glash0" />
													</div>
												</div>

												<div id="row_redir_port" class="g-form-row">
													<div class="g-form-label">TCP REDIRECT 端口</div>
													<div>
														<input type="text" id="glash_redir_port" class="g-input" style="max-width:140px;" placeholder="7893" />
													</div>
												</div>

												<div id="row_tproxy_port" class="g-form-row">
													<div class="g-form-label">TProxy 监听端口</div>
													<div>
														<input type="text" id="glash_tproxy_port" class="g-input" style="max-width:140px;" placeholder="7894" />
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">DNS 接管方式</div>
													<div>
														<select id="glash_dns_mode" class="g-select" style="max-width:300px;" onchange="updateProxyVisibility();">
															<option value="none">不接管（保持路由器原生 DNS）</option>
															<option value="dnsmasq">dnsmasq 上游转发至 Mihomo（推荐 · 断电自动恢复）</option>
														</select>
														<div class="g-form-help">优先通过 <code>dnsmasq.postconf</code> + 内存标记接管，自动剥离冲突 DNSSEC 并保护 <code>router.asus.com</code> / <code>www.asusrouter.com</code> 本地解析；断电重启或停服瞬间恢复原状。</div>
														<div id="g_warn_dns_no_proxy" class="g-alert g-alert-warn g-hidden" style="margin-top:8px;margin-bottom:0;">
															<b>防断网提醒：</b>当前透明代理处于「关闭」状态，Glash 会自动将 Mihomo DNS 强制切为 <code>redir-host</code> 真实 IP 模式以防止 Fake-IP 断网；若需全屋透明代理，请同时在上方选择 TUN 或 REDIRECT+TProxy。
														</div>
													</div>
												</div>

												<div id="row_dns_port" class="g-form-row">
													<div class="g-form-label">Mihomo DNS 监听端口</div>
													<div>
														<input type="text" id="glash_dns_port" class="g-input" style="max-width:140px;" placeholder="1053" />
													</div>
												</div>

												<div id="row_dns_hijack" class="g-form-row">
													<div class="g-form-label">劫持局域网 53 端口</div>
													<div>
														<label class="g-check-label">
															<input type="checkbox" id="glash_dns_hijack" />
															<span>拦截局域网设备硬编码的外部 53 端口 DNS 请求（如 Apple TV / IoT 的 8.8.8.8）</span>
														</label>
													</div>
												</div>

												<div id="row_proxy_router" class="g-form-row">
													<div class="g-form-label">代理路由器本机流量</div>
													<div>
														<label class="g-check-label">
															<input type="checkbox" id="glash_proxy_router" />
															<span>在 REDIRECT / TProxy 模式下同步代理路由器本机出站流量（已自动绕过 routing-mark）</span>
														</label>
													</div>
												</div>

												<div id="row_ipv6_proxy" class="g-form-row">
													<div class="g-form-label">IPv6 透明代理</div>
													<div>
														<label class="g-check-label">
															<input type="checkbox" id="glash_ipv6_proxy" />
															<span>启用 IPv6 放行 / TProxy 规则（请确保 Mihomo 订阅与节点支持 IPv6）</span>
														</label>
													</div>
												</div>

												<div id="row_bypass_quic" class="g-form-row">
													<div class="g-form-label">绕过 QUIC (UDP 80/443)</div>
													<div>
														<label class="g-check-label">
															<input type="checkbox" id="glash_bypass_quic" />
															<span>在 TProxy 模式下绕过 UDP 80/443 流量以降低高并发浏览器负载</span>
														</label>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">绕过代理的局域网设备</div>
													<div>
														<input type="text" id="glash_bypass_lan_ips" class="g-input" placeholder="例如：192.168.50.10 192.168.50.20/32（空格或逗号分隔）" />
														<div class="g-form-help">填写后这些源 IP（如 PT 机 / 监控 / 游戏机）将完全直连，不经过透明代理与 DNS 劫持。</div>
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">额外绕过的目标网段</div>
													<div>
														<input type="text" id="glash_bypass_dst_ips" class="g-input" placeholder="留空已默认绕过全部局域网/保留段与 WAN IP" />
													</div>
												</div>
											</div>

											<div class="g-section">
												<div class="g-section-title">高级路由标记与内存预算</div>

												<div class="g-form-row">
													<div class="g-form-label">防回环与策略路由</div>
													<div class="g-inline-group">
														<span>Routing Mark:</span>
														<input type="text" id="glash_routing_mark" class="g-input" style="width:78px;" />
														<span>FW Mark:</span>
														<input type="text" id="glash_fw_mark" class="g-input" style="width:78px;" />
														<span>路由表:</span>
														<input type="text" id="glash_route_table" class="g-input" style="width:78px;" />
													</div>
												</div>

												<div class="g-form-row">
													<div class="g-form-label">内存限制与 GC 调优</div>
													<div>
														<div class="g-inline-group" style="margin-bottom:6px;">
															<label class="g-check-label" style="padding-top:0;">
																<input type="checkbox" id="glash_low_memory" />
																<span>低内存模式（512MB 机型推荐开启；BE88U 2GB 可关闭）</span>
															</label>
														</div>
														<div class="g-inline-group">
															<span>glashd 上限:</span>
															<input type="text" id="glash_mem_limit" class="g-input" style="width:90px;" />
															<span>Mihomo 上限:</span>
															<input type="text" id="glash_mihomo_mem_limit" class="g-input" style="width:95px;" />
															<span>GOGC:</span>
															<input type="text" id="glash_mihomo_gogc" class="g-input" style="width:65px;" />
															<span>启动超时:</span>
															<input type="text" id="glash_start_timeout" class="g-input" style="width:70px;" />
														</div>
													</div>
												</div>
											</div>

											<div class="g-actions">
												<button type="button" class="g-btn g-btn-primary" onclick="saveAndApply();">保存并应用设置</button>
												<button type="button" class="g-btn" onclick="downloadCore();">保存并下载 / 更新内核</button>
											</div>
										</div>

										<!-- Tab 3: Logs -->
										<div id="tab_pane_logs" class="g-hidden">
											<div class="g-actions">
												<button type="button" class="g-btn g-btn-primary" onclick="refreshRunLogs();">刷新日志</button>
												<button type="button" class="g-btn g-btn-danger" onclick="clearRunLogs();">清空日志</button>
											</div>
											<div id="g_run_log_view" class="g-log-box">点击「刷新日志」加载最新运行日志...</div>
										</div>
									</div>
								</td>
							</tr>
						</table>
					</td>
				</tr>
			</table>
		</td>
	</tr>
</table>
</form>

<!-- Execution Log Modal -->
<div id="g_modal_mask" class="g-modal-mask g-hidden">
	<div class="g-modal">
		<div class="g-modal-head">
			<span id="g_modal_title">执行日志</span>
			<button type="button" id="g_modal_close_btn" class="g-btn" onclick="closeLogModal();">关闭</button>
		</div>
		<div id="g_modal_log" class="g-log-box" style="min-height:240px;max-height:400px;"></div>
	</div>
</div>

<div id="g_toast" class="g-toast g-hidden"></div>
<div id="footer"></div>
</body>
</html>
