/* PeraPera web UI: account management, QR login, reading challenges, logs, and push settings.
   No framework; native fetch; icons use SVG path data from lucide.js. */

const ICONS = {
  "search": "<path d=\"m21 21-4.34-4.34\" /> <circle cx=\"11\" cy=\"11\" r=\"8\" />",
  "gift": "<rect x=\"3\" y=\"8\" width=\"18\" height=\"4\" rx=\"1\" /><path d=\"M12 8v13\" /><path d=\"M19 12v7a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-7\" /><path d=\"M7.5 8a2.5 2.5 0 0 1 0-5A4.8 8 0 0 1 12 8a4.8 8 0 0 1 4.5-5 2.5 2.5 0 0 1 0 5\" />",
  "chevron-down": "<path d=\"m6 9 6 6 6-6\" />",
  "refresh-cw": "<path d=\"M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8\" /> <path d=\"M21 3v5h-5\" /> <path d=\"M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16\" /> <path d=\"M8 16H3v5\" />",
  "book-open": "<path d=\"M12 5v16\" /> <path d=\"M20.001 19A2 2 0 0022 17V5a2 2 0 00-1.999-2L16 3.002A5 5 0 0012 5a5 5 0 00-4-2H4a2 2 0 00-2 2v12a2 2 0 001.999 2H8a5 5 0 014 2 5 5 0 014-2z\" />",
  "circle-check": "<circle cx=\"12\" cy=\"12\" r=\"10\" /> <path d=\"m16 9-5.5 5.5L8 12\" />",
  "settings-2": "<path d=\"M14 17H5\" /> <path d=\"M19 7h-9\" /> <circle cx=\"17\" cy=\"17\" r=\"3\" /> <circle cx=\"7\" cy=\"7\" r=\"3\" />",
  "save": "<path d=\"M15.2 3a2 2 0 0 1 1.4.6l3.8 3.8a2 2 0 0 1 .6 1.4V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z\" /> <path d=\"M17 21v-7a1 1 0 0 0-1-1H8a1 1 0 0 0-1 1v7\" /> <path d=\"M7 3v4a1 1 0 0 0 1 1h7\" />",
  "square": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" />",
  "play": "<path d=\"M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z\" />",
  "trash": "<path d=\"M10 11v6\" /> <path d=\"M14 11v6\" /> <path d=\"M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6\" /> <path d=\"M3 6h18\" /> <path d=\"M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2\" />",
  "sun": "<circle cx=\"12\" cy=\"12\" r=\"4\" /> <path d=\"M12 2v2\" /> <path d=\"M12 20v2\" /> <path d=\"m4.93 4.93 1.41 1.41\" /> <path d=\"m17.66 17.66 1.41 1.41\" /> <path d=\"M2 12h2\" /> <path d=\"M20 12h2\" /> <path d=\"m6.34 17.66-1.41 1.41\" /> <path d=\"m19.07 4.93-1.41 1.41\" />",
  "scroll-text": "<path d=\"M15 12h-5\" /> <path d=\"M15 8h-5\" /> <path d=\"M19 17V5a2 2 0 0 0-2-2H4\" /> <path d=\"M8 21h12a2 2 0 0 0 2-2v-1a1 1 0 0 0-1-1H11a1 1 0 0 0-1 1v1a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v2a1 1 0 0 0 1 1h3\" />",
  "user": '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2" /><circle cx="12" cy="7" r="4" />',
  "users-round": "<path d=\"M18 21a8 8 0 0 0-16 0\" /> <circle cx=\"10\" cy=\"8\" r=\"5\" /> <path d=\"M22 20c0-3.37-2-6.5-4-8a5 5 0 0 0-.45-8.3\" />",
  "moon": "<path d=\"M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401\" />",
  "menu": "<path d=\"M4 6h16\" /> <path d=\"M4 12h16\" /> <path d=\"M4 18h16\" />",
  "alert": "<path d=\"m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 20h16a2 2 0 0 0 1.73-2\" /> <path d=\"M12 9v4\" /> <path d=\"M12 17h.01\" />",
  "info": "<circle cx=\"12\" cy=\"12\" r=\"10\" /> <path d=\"M12 16v-4\" /> <path d=\"M12 8h.01\" />",
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => document.querySelectorAll(sel);

async function checkAppVersion() {
  const el = $("#app-version");
  const pop = $("#version-popover");
  const status = $("#version-status");
  if (!el || !pop) return;

  if (!el.dataset.bound) {
    el.dataset.bound = "1";
    el.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      const open = pop.classList.toggle("hidden") === false;
      el.setAttribute("aria-expanded", String(open));
    });
    document.addEventListener("click", (e) => {
      if (!el.contains(e.target) && !pop.contains(e.target)) {
        pop.classList.add("hidden");
        el.setAttribute("aria-expanded", "false");
      }
    });
  }

  const render = (v) => {
    // Version comes from the Go server's /api/version response; the frontend keeps no copy.
    const current = `v${v.current_version || "未知"}`;
    el.textContent = current;
    el.title = v.has_update ? "发现新版本，点击查看" : "查看版本信息";
    el.classList.toggle("has-update", !!v.has_update);
    status?.classList.toggle("hidden", !v.has_update);
    if (status) status.textContent = v.has_update ? "有更新" : "";

    if (v.has_update) {
      const latest = escapeHtml(v.latest_version || "新版本");
      pop.innerHTML = `<strong>发现新版本 ${latest}</strong><p>当前版本 ${escapeHtml(current)}。建议更新以获得最新功能和修复。</p>${v.html_url ? `<a href="${escapeHtml(v.html_url)}" target="_blank" rel="noreferrer">查看发布说明 <span aria-hidden="true">→</span></a>` : ""}`;
    } else if (v.check_failed) {
      pop.innerHTML = `<strong>暂时无法检查更新</strong><p>网络不可用或更新服务暂时没有响应。</p><button type="button" class="version-retry" id="version-retry">重新检查</button>`;
      pop.querySelector("#version-retry")?.addEventListener("click", () => checkAppVersion());
    } else {
      pop.innerHTML = `<strong>已是最新版本</strong><p>当前版本 ${escapeHtml(current)}，暂时不需要更新。</p>`;
    }
  };

  try {
    const v = await fetch("/api/version").then((r) => r.json());
    render(v);
  } catch (_) {
    render({ current_version: el.textContent.replace(/^v/, ""), check_failed: true });
  }
}
setTimeout(checkAppVersion, 300);

/* ---------- Shared helpers ---------- */

function iconSvg(name) {
  const paths = ICONS[name];
  if (!paths) return "";
  return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${paths}</svg>`;
}

function renderIcons(root = document) {
  root.querySelectorAll("[data-icon]").forEach((el) => {
    el.innerHTML = iconSvg(el.dataset.icon);
  });
}

async function api(path, opts = {}) {
  const resp = await fetch(path, { headers: { "content-type": "application/json" }, ...opts });
  const data = await resp.json().catch(() => ({}));
  if (resp.status === 401) { window.location.assign("/login"); throw new Error("登录已过期，请重新登录"); }
  if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
  return data;
}

function fmtTime(unix) {
  if (!unix) return "—";
  return new Date(unix * 1000).toLocaleString("zh-CN", { hour12: false });
}
function fmtDay(unix) {
  if (!unix) return "—";
  return new Date(unix * 1000).toLocaleDateString("zh-CN");
}
function fmtRemain(seconds) {
  if (!seconds || seconds <= 0) return "—";
  const days = Math.floor(seconds / 86400);
  return days >= 1 ? `约 ${days} 天` : "不足 1 天";
}
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

// Disable the button and show a loading state during async work so repeated clicks cannot submit again.
function setBusy(btn, busy) {
  if (!btn) return;
  btn.disabled = busy;
  btn.classList.toggle("loading", busy);
}

// Loading skeleton: screen readers still hear "loading", and the layout does not jump while waiting.
function skeletonHTML(lines = 3) {
  const rows = Array.from({ length: lines }, () => '<div class="skeleton-line" aria-hidden="true"></div>').join("");
  return `<div class="skeleton-lines"><span class="sr-only" role="status">正在加载…</span>${rows}</div>`;
}

// Card-shaped skeleton: height closely matches the real card.
function skeletonCardsHTML(count, height, cover = false) {
  const cards = Array.from({ length: count }, () => `<div class="skeleton-card" style="height:${height}px" aria-hidden="true"></div>`).join("");
  return `<div class="skeleton-cards${cover ? " covers" : ""}"><span class="sr-only" role="status">正在加载…</span>${cards}</div>`;
}

// Custom confirm dialog replaces native confirm to match the UI style.
function confirmAction({ title = "确认操作", message = "", confirmText = "确定", danger = true } = {}) {
  return new Promise((resolve) => {
    const dlg = $("#confirm-dialog");
    $("#confirm-title").textContent = title;
    $("#confirm-message").textContent = message;
    const ok = $("#confirm-ok");
    const cancel = $("#confirm-cancel");
    ok.textContent = confirmText;
    ok.className = danger ? "btn danger" : "btn primary";
    const finish = (result) => {
      ok.removeEventListener("click", onOk);
      cancel.removeEventListener("click", onCancel);
      dlg.removeEventListener("cancel", onEsc);
      if (dlg.open) dlg.close();
      resolve(result);
    };
    const onOk = () => finish(true);
    const onCancel = () => finish(false);
    const onEsc = (e) => { e.preventDefault(); finish(false); };
    ok.addEventListener("click", onOk);
    cancel.addEventListener("click", onCancel);
    dlg.addEventListener("cancel", onEsc);
    dlg.showModal();
  });
}

/* ---------- Page data cache ---------- */

// Switching pages refetches data. On a slow mobile network the page goes blank
// first and then fills in, which flickers; a brief network hiccup can also
// replace loaded content with an error. Cache the last data per page: reuse it
// while fresh without a request; otherwise refresh in the background and leave
// the DOM alone if the response is unchanged.
const freshData = new Map();

function isFresh(key, ttl) {
  const at = freshData.get(key);
  return at !== undefined && Date.now() - at < ttl;
}
function markFresh(key) {
  freshData.set(key, Date.now());
}
function dropFresh(key) {
  freshData.delete(key);
}

// Dropdown options: rebuild only when the content changes. The custom dropdown syncs its label via MutationObserver;
// a rebuild flashes the label and drops focus from any inline input.
function syncOptions(sel, options, value) {
  const sig = options.map((o) => `${o.value}\t${o.text}`).join("\n");
  if (sel.dataset.sig === sig) {
    if (sel.value !== value) {
      sel.value = value;
      sel.ddSync?.(); // Options unchanged but selection changed, so the button label must follow
    }
    return;
  }
  sel.dataset.sig = sig;
  sel.textContent = "";
  for (const o of options) {
    const opt = document.createElement("option");
    opt.value = o.value;
    opt.textContent = o.text;
    sel.append(opt);
  }
  sel.value = value;
  sel.ddSync?.();
}

/* ---------- Current account ---------- */

// Most recently selected account. The reading and challenge pages follow it instead of resetting to the first account;
// it is stored in localStorage so a page reload remembers the last choice.
const PICKED_KEY = "perapera-account";
let pickedAlias = null;
try {
  pickedAlias = localStorage.getItem(PICKED_KEY) || null;
} catch (_) {
  pickedAlias = null;
}

function setPickedAlias(vid) {
  pickedAlias = vid || null;
  try {
    if (pickedAlias) localStorage.setItem(PICKED_KEY, pickedAlias);
    else localStorage.removeItem(PICKED_KEY);
  } catch (_) {
    // Storage may fail in private mode; in-page syncing still works.
  }
}

// Pick the account when a page opens: prefer the remembered one; if it is gone from the list,
// keep the page's current account; otherwise use the first in the list.
function resolvePicked(accounts, current) {
  const list = accounts || [];
  if (!list.length) return current || null;
  let vid = null;
  if (pickedAlias && list.some((a) => a.vid === pickedAlias)) vid = pickedAlias;
  else if (current && list.some((a) => a.vid === current)) vid = current;
  else vid = list[0].vid;
  setPickedAlias(vid);
  return vid;
}

/* ---------- View switching ---------- */

let currentView = "accounts";
// Each page remembers its own scroll position. A shared scrollY makes switching from a long page to a short one jump to the top.
const viewScroll = {};

const VIEW_NAMES = ["accounts", "reading", "challenge", "logs", "settings"];

function setView(view) {
  // Pages stay in the document and are only hidden. Replaying the cross-fade makes already-painted content flash.
  if (currentView === view) return;
  const previous = currentView;
  currentView = view;
  viewScroll[previous] = window.scrollY;
  // Hash and view stay in sync: reload and back/forward keep the current page, and deep links like #challenge open directly.
  if (location.hash !== "#" + view) location.hash = view;
  for (const name of VIEW_NAMES) {
    $("#view-" + name).classList.toggle("hidden", view !== name);
  }
  $$(".nav-item").forEach((el) => {
    const active = el.dataset.view === view;
    el.classList.toggle("active", active);
    if (active) el.setAttribute("aria-current", "page");
    else el.removeAttribute("aria-current");
  });
  window.scrollTo(0, viewScroll[view] || 0);
}

/* ---------- Mobile nav button ---------- */

const sidebar = $(".sidebar");
function closeMobileNav() {
  sidebar.classList.remove("nav-open");
  $("#nav-toggle").setAttribute("aria-expanded", "false");
}
$("#nav-toggle").addEventListener("click", () => {
  const open = sidebar.classList.toggle("nav-open");
  $("#nav-toggle").setAttribute("aria-expanded", String(open));
});

/* ---------- Custom dropdown ---------- */

// Custom popover replaces native select: the original stays hidden but keeps its value and dispatches change;
// when options are rebuilt externally, the popover and label refresh automatically.
function enhanceSelect(sel) {
  if (sel.dataset.dd) return;
  sel.dataset.dd = "1";
  sel.setAttribute("aria-hidden", "true");
  sel.tabIndex = -1;
  const dd = document.createElement("div");
  dd.className = "dd";
  sel.before(dd);
  dd.append(sel);
  const toggle = document.createElement("button");
  toggle.type = "button";
  toggle.className = "dd-toggle";
  toggle.setAttribute("aria-haspopup", "listbox");
  toggle.setAttribute("aria-expanded", "false");
  toggle.setAttribute("aria-controls", `${sel.id}-menu`);
  toggle.innerHTML = '<span class="dd-label"></span><span class="nav-icon" data-icon="chevron-down"></span>';
  const menu = document.createElement("div");
  menu.className = "dd-menu";
  menu.id = `${sel.id}-menu`;
  menu.setAttribute("role", "listbox");
  dd.append(toggle, menu);
  renderIcons(toggle);

  const currentLabel = () => sel.options[sel.selectedIndex]?.textContent ?? "";
  function sync() {
    toggle.querySelector(".dd-label").textContent = currentLabel();
    [...menu.children].forEach((item, i) => {
      const active = !!sel.options[i]?.selected;
      item.classList.toggle("active", active);
      item.setAttribute("aria-selected", String(active));
    });
  }
  function renderMenu() {
    menu.textContent = "";
    for (const opt of sel.options) {
      const item = document.createElement("button");
      item.type = "button";
      item.className = "dd-item";
      item.setAttribute("role", "option");
      item.id = `${sel.id}-option-${opt.value || opt.index}`;
      item.tabIndex = -1;
      item.textContent = opt.textContent;
      item.addEventListener("click", () => {
        sel.value = opt.value;
        sync();
        close();
        toggle.focus();
        sel.dispatchEvent(new Event("change"));
      });
      item.addEventListener("keydown", (e) => {
        const items = [...menu.children];
        const index = items.indexOf(item);
        if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          items[(index + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length]?.focus();
        } else if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          item.click();
        } else if (e.key === "Escape") {
          e.preventDefault();
          close();
          toggle.focus();
        }
      });
      menu.append(item);
    }
    sync();
  }
  function open() {
    renderMenu();
    dd.classList.add("open");
    toggle.setAttribute("aria-expanded", "true");
    menu.querySelector(".active")?.scrollIntoView({ block: "nearest" });
    menu.querySelector(".active")?.focus();
  }
  function close() {
    dd.classList.remove("open");
    toggle.setAttribute("aria-expanded", "false");
  }
  toggle.addEventListener("click", () => (dd.classList.contains("open") ? close() : open()));
  toggle.addEventListener("keydown", (e) => {
    if (["Enter", " ", "ArrowDown"].includes(e.key)) { e.preventDefault(); open(); }
  });
  // Dispatch change after setting sel.value programmatically to sync the button label.
  sel.addEventListener("change", sync);
  // When only value changes without a change event (e.g. moving on after switching accounts), still refresh the label.
  sel.ddSync = sync;
  document.addEventListener("click", (e) => {
    if (!dd.contains(e.target)) close();
  });
  document.addEventListener("keydown", (e) => {
    // Take over Esc only while the popover is open; otherwise global Esc handling (e.g. closing a dialog) would steal focus.
    if (e.key === "Escape" && dd.classList.contains("open")) { close(); toggle.focus(); }
  });
  new MutationObserver(() => {
    sync();
    if (dd.classList.contains("open")) renderMenu();
  }).observe(sel, { childList: true });
  renderMenu();
}

const runatSel = $("#challenge-runat-input");
for (let h = 0; h < 24; h++) {
  for (const m of [0, 30]) {
    const opt = document.createElement("option");
    opt.value = opt.textContent = `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
    runatSel.append(opt);
  }
}
runatSel.value = "03:00";
document.querySelectorAll("select.select").forEach(enhanceSelect);

function routeView(view) {
  setView(view);
  if (view === "accounts") loadAccounts();
  if (view === "reading") openReading();
  if (view === "challenge") openChallenge();
  if (view === "logs") openLogs();
  if (view === "settings") loadPushChannels();
}

$$(".nav-item").forEach((el) => {
  el.addEventListener("click", (e) => {
    e.preventDefault();
    closeMobileNav();
    routeView(el.dataset.view);
  });
});

// Browser back/forward and manual hash edits use the same router; a hashchange caused by setView
// is a no-op because the view already matches, so it does not reload.
window.addEventListener("hashchange", () => {
  const view = location.hash.slice(1);
  if (VIEW_NAMES.includes(view) && view !== currentView) routeView(view);
});

/* ---------- Theme switching ---------- */

$("#theme-toggle").addEventListener("click", () => {
  const dark = document.documentElement.dataset.theme === "dark";
  const next = dark ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("perapera-theme", next);
  syncThemeUI();
});

function syncThemeUI() {
  const dark = document.documentElement.dataset.theme === "dark";
  $("#theme-label").textContent = dark ? "浅色" : "深色";
  $("#theme-toggle [data-icon]").dataset.icon = dark ? "sun" : "moon";
  renderIcons($("#theme-toggle"));
  // The mobile address bar follows the app theme. A manually chosen theme may differ from the system, so both meta tags get the current background color.
  const color = dark ? "#121212" : "#f4f3ee";
  document.querySelectorAll('meta[name="theme-color"]').forEach((m) => (m.content = color));
}
syncThemeUI();

/* ---------- Toast ---------- */

let toastTimer = null;
function toast(msg, type = "info") {
  const el = $("#toast");
  el.textContent = "";
  const icon = document.createElement("span");
  icon.className = "nav-icon";
  icon.dataset.icon = type === "error" ? "alert" : type === "ok" ? "circle-check" : "info";
  const text = document.createElement("span");
  text.textContent = msg;
  el.append(icon, text);
  renderIcons(el);
  el.classList.remove("hidden", "ok", "error");
  el.classList.add(type);
  // Popover is promoted to the top layer so errors stay visible above native dialogs.
  try { el.showPopover(); } catch {}
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.classList.add("hidden");
    try { el.hidePopover(); } catch {}
  }, type === "error" ? 4200 : 3200);
}

/* ---------- Account list ---------- */

let allAccounts = [];
let listRequest = 0;
// Last rendered account list. Do not tear down and redraw when unchanged, or avatars and inputs flash.
let accountsSig = "";

async function loadAccounts(force = false) {
  // Skip the request if data was just fetched; the account list rarely changes between pages.
  if (!force && isFresh("accounts", 15000)) {
    renderAccounts();
    return;
  }
  const request = ++listRequest;
  try {
    allAccounts = await api("/api/accounts");
    if (request !== listRequest) return;
    markFresh("accounts");
    renderAccounts();
  } catch (err) {
    if (request !== listRequest) return;
    // Do not clear existing content: a brief mobile network hiccup should not replace a loaded list with an error.
    if (allAccounts.length) {
      toast(`账号列表刷新失败：${err.message}`, "error");
      return;
    }
    allAccounts = [];
    $("#account-list").textContent = "";
    $("#account-count").textContent = "0";
    $("#empty").classList.remove("hidden");
    $("#empty-title").textContent = `无法加载账号：${err.message}`;
    $("#empty-desc").textContent = "切换页面后自动重试";
  }
}

function displayName(a) {
  return a.remark || a.name || a.vid;
}

function renderAccounts() {
  const query = $("#account-search").value.trim().toLocaleLowerCase();
  const accounts = allAccounts.filter((a) =>
    `${a.remark || ""} ${a.name || ""} ${a.vid}`.toLocaleLowerCase().includes(query)
  );
  $("#account-count").textContent = accounts.length;
  $("#account-count-label").textContent = query ? "搜索结果" : "全部账号";
  $("#empty").classList.toggle("hidden", accounts.length > 0);
  if (!accounts.length && query) {
    $("#empty-title").textContent = `没有找到「${query}」`;
    $("#empty-desc").textContent = "换个关键词试试";
  } else {
    $("#empty-title").textContent = "从连接第一个账号开始";
    $("#empty-desc").textContent = "扫码即可把阅读账号添加到这里。";
  }

  const sig = query + "\n" + accounts.map((a) =>
    [a.vid, a.remark || "", a.name || "", a.avatar || "", a.has_access_token ? 1 : 0, a.rotated_at || "",
      a.vid === pickedAlias ? 1 : 0].join("\t")
  ).join("\n");
  if (sig === accountsSig) return;
  accountsSig = sig;
  reconcileAccountRows(accounts);
}

// An account row changes with only these fields. The remark is edited inline and patched in place instead of being part of the signature;
// otherwise saving it would redraw the row and blur the input.
function accountRowSig(a) {
  return [a.vid, a.name || "", a.avatar || "", a.has_access_token ? 1 : 0, a.rotated_at || "",
    a.vid === pickedAlias ? 1 : 0].join("\t");
}

// Reuse existing rows and patch only differences. Rebuilding the list re-decodes avatars and flashes,
// and during search it would flash on every keystroke, especially on mobile.
function reconcileAccountRows(accounts) {
  const list = $("#account-list");
  const rows = new Map();
  for (const row of list.children) rows.set(row.dataset.vid, row);
  const wanted = new Set(accounts.map((a) => a.vid));
  // Hide rows that do not match the search instead of deleting them: the node keeps its decoded avatar,
  // so clearing the search needs no reload and the list does not flash.
  for (const [vid, row] of rows) row.hidden = !wanted.has(vid);
  let cursor = visibleRow(list, null);
  for (const a of accounts) {
    let row = rows.get(a.vid);
    const rowSig = accountRowSig(a);
    if (!row) {
      row = buildAccountRow(a);
    } else if (row.dataset.sig !== rowSig) {
      const old = row;
      const fresh = buildAccountRow(a);
      old.replaceWith(fresh);
      row = fresh;
      // The replacement row occupies the cursor's position, so move the cursor to the new row;
      // otherwise it still points at the removed old row and insertBefore throws "not a child".
      if (cursor === old) cursor = fresh;
    } else {
      // The remark may have changed elsewhere, so sync the input; do not interrupt active typing.
      const input = row.querySelector(".account-name");
      const want = a.remark || a.name || a.vid;
      if (input && document.activeElement !== input && input.value !== want) input.value = want;
    }
    rows.set(a.vid, row);
    // Leave rows already in place untouched; detaching and reattaching them would blur the input.
    if (row === cursor) {
      cursor = visibleRow(list, row);
    } else if (cursor === null) {
      if (row !== list.lastElementChild) list.append(row);
    } else if (row.nextElementSibling !== cursor) {
      list.insertBefore(row, cursor);
    }
  }
}

function visibleRow(list, after) {
  let node = after ? after.nextElementSibling : list.firstElementChild;
  while (node && node.hidden) node = node.nextElementSibling;
  return node;
}

function buildAccountRow(a) {
  const row = document.createElement("div");
  row.className = "account-row";
  row.dataset.vid = a.vid;
  row.dataset.sig = accountRowSig(a);

  const avatar = document.createElement("div");
  avatar.className = "avatar";
  if (a.avatar) {
    const img = document.createElement("img");
    img.src = a.avatar;
    img.alt = "";
    img.loading = "lazy";
    avatar.append(img);
  } else {
    avatar.textContent = Array.from(displayName(a))[0] || "读";
  }

  const info = document.createElement("div");
  info.className = "account-info";
  const name = document.createElement("input");
  name.className = "account-name";
  name.value = a.remark || a.name || a.vid;
  name.placeholder = "点击设置备注";
  name.setAttribute("aria-label", `账号 ${displayName(a)} 的备注`);
  name.maxLength = 100;
  name.title = "点击修改备注";
  name.addEventListener("keydown", (e) => {
    if (e.key === "Enter") name.blur();
    if (e.key === "Escape") {
      name.value = a.remark || a.name || a.vid;
      name.blur();
    }
  });
  name.addEventListener("change", async () => {
    try {
      await api(`/api/accounts/${encodeURIComponent(a.vid)}/remark`, {
        method: "PUT",
        body: JSON.stringify({ remark: name.value.trim() }),
      });
      a.remark = name.value.trim();
      toast("备注已保存", "ok");
    } catch (err) {
      name.value = displayName(a);
      toast(`保存失败：${err.message}`, "error");
    }
  });
  const sub = document.createElement("div");
  sub.className = "account-sub";
  sub.textContent = `ID ${a.vid}`;
  info.append(name, sub);
  row.append(avatar, info);

  const cred = document.createElement("div");
  cred.className = "account-meta";
  const badge = document.createElement("span");
  badge.className = "badge " + (a.has_access_token ? "ok" : "missing");
  badge.textContent = a.has_access_token ? "凭据有效" : "待刷新";
  badge.title = "表示本地是否保存凭据，不代表实时登录状态";
  const rotated = document.createElement("span");
  rotated.className = "account-time";
  rotated.textContent = fmtTime(a.rotated_at);
  cred.append(badge, rotated);
  // Current account: the reading and challenge pages follow it, so it is clear which account they will use.
  if (a.vid === pickedAlias) {
    const cur = document.createElement("span");
    cur.className = "badge current";
    cur.textContent = "当前账号";
    cur.title = "「我的阅读」与「阅读挑战」默认跟着这个账号";
    cred.append(cur);
  }

  const ops = document.createElement("div");
  ops.className = "ops";
  const detailBtn = button("详情", "btn", () => {
    // Open whichever account was clicked and switch other pages to it too.
    setPickedAlias(a.vid);
    renderAccounts();
    showDetails(a);
  });
  detailBtn.setAttribute("aria-label", `查看账号 ${displayName(a)} 详情`);
  const refreshBtn = button("刷新", "btn", async () => {
    setBusy(refreshBtn, true);
    try {
      await api(`/api/accounts/${encodeURIComponent(a.vid)}/refresh`, { method: "POST" });
      toast(`已刷新 ${displayName(a)}`, "ok");
      await loadAccounts(true);
    } catch (err) {
      toast(`刷新失败：${err.message}`, "error");
      setBusy(refreshBtn, false);
    }
  });
  refreshBtn.setAttribute("aria-label", `刷新账号 ${displayName(a)}`);
  const delBtn = button("删除", "btn danger", async () => {
    const okDelete = await confirmAction({
      title: "删除账号",
      message: `确定删除账号「${displayName(a)}」？仅删除本地凭据，不影响上游账号。`,
      confirmText: "删除",
    });
    if (!okDelete) return;
    try {
      await api(`/api/accounts/${encodeURIComponent(a.vid)}`, { method: "DELETE" });
      toast("已删除", "ok");
      // If the deleted account is the current one, clear the remembered selection too.
      if (pickedAlias === a.vid) setPickedAlias(null);
      await loadAccounts(true);
    } catch (err) {
      toast(`删除失败：${err.message}`, "error");
    }
  });
  delBtn.setAttribute("aria-label", `删除账号 ${displayName(a)}`);
  ops.append(detailBtn, refreshBtn, delBtn);

  row.append(cred, ops);
  // Info fills the remaining width and actions sit on the right
  info.style.flex = "1";
  return row;
}

function button(text, cls, onClick) {
  const b = document.createElement("button");
  b.textContent = text;
  b.className = cls;
  b.addEventListener("click", onClick);
  return b;
}

$("#account-search").addEventListener("input", renderAccounts);

/* ---------- QR login ---------- */

let loginId = null;
let loginPollTimer = null;
let loginGeneration = 0;
let loginCloseTimer = null;

function stopLoginPolling() {
  if (loginPollTimer) {
    clearInterval(loginPollTimer);
    loginPollTimer = null;
  }
}

// When closing the dialog or replacing the QR code, tell the backend to end the old session so it does not keep polling the upstream service for 5 minutes.
function cancelLoginSession() {
  if (!loginId) return;
  fetch(`/api/login/${encodeURIComponent(loginId)}`, { method: "DELETE" }).catch(() => {});
  loginId = null;
}

const loginStatusText = {
  pending: "",
  scanned: "已扫码，请在手机上确认",
  success: "登录成功！",
  expired: "二维码已过期，请重新生成",
  declined: "授权被拒绝",
  canceled: "登录已取消",
  error: "登录失败",
};

function setLoginStatus(status, errMsg) {
  const el = $("#login-status");
  // Check with in: some statuses map to an empty label, and a truthiness fallback would leak the status code into the UI.
  const label = status in loginStatusText ? loginStatusText[status] : status;
  // Show the error detail only once when it duplicates the status label.
  const duplicated = !errMsg || errMsg === label || label.includes(errMsg) || errMsg.includes(label);
  el.textContent = duplicated ? label : `${label}:${errMsg}`;
  el.className = "status" + (status === "success" ? " ok" : ["expired", "declined", "error", "canceled"].includes(status) ? " err" : "");
}

function resetLoginUI() {
  stopLoginPolling();
  cancelLoginSession();
  $("#qr-area").classList.add("hidden");
  $("#login-status").textContent = "";
  $("#login-status").className = "status";
  $("#login-start").disabled = false;
}

function setStartBtnText(text) {
  $("#login-start-text").textContent = text;
}

async function startLogin() {
  const generation = ++loginGeneration;
  stopLoginPolling();
  cancelLoginSession();
  $("#login-start").disabled = true;
  setStartBtnText("正在生成二维码…");
  try {
    const data = await api("/api/login", { method: "POST", body: "{}" });
    if (generation !== loginGeneration) return;
    loginId = data.id;
    $("#qr-area").classList.remove("hidden");
    $("#qr-img").src = `${data.qr_url}?t=${Date.now()}`;
    $("#login-start").disabled = false;
    setStartBtnText("刷新二维码");
    setLoginStatus("pending");
    loginPollTimer = setInterval(() => pollLogin(generation), 1500);
  } catch (err) {
    if (generation !== loginGeneration) return;
    toast(`发起登录失败：${err.message}`, "error");
    $("#login-start").disabled = false;
    setStartBtnText("重新生成二维码");
  }
}

async function pollLogin(generation) {
  if (!loginId) return;
  let data;
  try {
    data = await api(`/api/login/${loginId}`);
  } catch {
    return; // Ignore a single polling failure; the next round retries
  }
  if (generation !== loginGeneration) return;
  setLoginStatus(data.status, data.error);

  if (data.status === "success") {
    stopLoginPolling();
    loginId = null;
    toast(`账号「${data.account.vid}」登录成功`, "ok");
    // Only delay closing the dialog; the dialog's close event refreshes the list, avoiding two simultaneous requests.
    loginCloseTimer = setTimeout(() => $("#login-dialog").close(), 900);
  } else if (["expired", "declined", "canceled", "error"].includes(data.status)) {
    stopLoginPolling();
    $("#login-start").classList.remove("hidden");
    $("#login-start").disabled = false;
    setStartBtnText("重新生成二维码");
  }
}

function openLogin() {
  // If the delayed close from a previous successful login is still pending, it must not close the newly opened dialog.
  if (loginCloseTimer) {
    clearTimeout(loginCloseTimer);
    loginCloseTimer = null;
  }
  resetLoginUI();
  $("#login-dialog").showModal();
  startLogin();
}

$("#add-btn").addEventListener("click", openLogin);
$("#login-start").addEventListener("click", startLogin);
$("#login-close").addEventListener("click", () => $("#login-dialog").close());
$("#login-dialog").addEventListener("close", () => {
  resetLoginUI();
  // After a QR login, the list must be refetched.
  loadAccounts(true);
});

/* ---------- Account details ---------- */

let detailAccount = null;
let detailRequest = 0;

async function showDetails(account, force = false) {
  if (!account) return;
  const generation = ++detailRequest;
  detailAccount = account;
  $("#detail-title").textContent = displayName(account);
  $("#detail-content").innerHTML = force
    ? '<p class="empty">正在更新…</p>'
    : skeletonHTML(4);
  if (!$("#detail-dialog").open) $("#detail-dialog").showModal();
  setBusy($("#detail-reload"), true);
  try {
    const data = await api(`/api/accounts/${encodeURIComponent(account.vid)}/details`, {
      method: force ? "POST" : "GET",
    });
    if (generation !== detailRequest) return;
    renderDetails(data);
  } catch (err) {
    if (generation !== detailRequest) return;
    $("#detail-content").innerHTML = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
  } finally {
    if (generation === detailRequest) setBusy($("#detail-reload"), false);
  }
}

const detailSectionNames = { shelf: "书架", user: "用户信息", card: "会员卡", session: "网页会话", profile: "资料缓存" };

function renderDetails(d) {
  const root = $("#detail-content");
  root.textContent = "";

  const failed = Object.entries(d.errors || {});
  if (failed.length) {
    const warn = document.createElement("p");
    warn.className = "detail-warn";
    warn.textContent = `部分数据未能获取（${failed.map(([k]) => detailSectionNames[k] || k).join("、")})，可点击「刷新数据」重试。`;
    root.append(warn);
  }

  const user = nested(d.user, "user");
  if (user) root.append(detailSection("用户信息", userCard(user)));
  if (d.card) root.append(detailSection("会员卡", memberCardBlock(d.card)));

  const books = Array.isArray(d.books) ? d.books : [];
  root.append(detailSection(`书架（${books.length} 本）`, shelfGrid(books)));
}

function detailSection(title, el) {
  const sec = document.createElement("section");
  sec.className = "detail-section";
  const h = document.createElement("h3");
  h.textContent = title;
  sec.append(h, el);
  return sec;
}

// Some upstream API responses nest the object under a subfield, others flatten it; handle both here.
function nested(obj, ...keys) {
  if (!obj || typeof obj !== "object") return null;
  for (const k of keys) {
    if (obj[k] && typeof obj[k] === "object" && !Array.isArray(obj[k])) return obj[k];
  }
  return obj;
}

function kvListEl(entries) {
  const wrap = document.createElement("div");
  wrap.className = "kv-list";
  for (const [k, v, cls] of entries) {
    const row = document.createElement("div");
    row.className = "kv-row";
    const key = document.createElement("span");
    key.className = "kv-key";
    key.textContent = k;
    const val = document.createElement("span");
    val.className = "kv-val" + (cls ? " " + cls : "");
    val.textContent = v;
    row.append(key, val);
    wrap.append(row);
  }
  return wrap;
}

function userCard(u) {
  const wrap = document.createElement("div");
  wrap.className = "user-head";
  if (u.avatar) {
    const img = document.createElement("img");
    img.className = "user-avatar";
    img.src = u.avatar;
    img.alt = "头像";
    wrap.append(img);
  }
  const info = document.createElement("div");
  const name = document.createElement("div");
  name.className = "user-name";
  name.textContent = (u.name || u.nickname || "用户").trim();
  const vid = document.createElement("div");
  vid.className = "user-vid";
  vid.textContent = `用户 ID:${u.userVid || u.vid || "—"}`;
  info.append(name, vid);
  wrap.append(info);
  return wrap;
}

// Show only the four meaningful member-card fields and omit the rest of the API fields.
function memberCardBlock(c) {
  return kvListEl([
    ["起始日期", fmtDay(c.startTime)],
    ["到期时间", fmtDay(c.expiredTime)],
    ["当前状态", c.expired ? "已过期" : "有效中", c.expired ? "off" : "on"],
    ["剩余时长", c.expired ? "—" : fmtRemain(c.remainTime)],
  ]);
}

function shelfGrid(books) {
  const wrap = document.createElement("div");
  wrap.className = "shelf-grid";
  if (!books.length) {
    wrap.innerHTML = '<p class="empty">书架暂无书籍</p>';
    return wrap;
  }
  for (const b of books) {
    const item = document.createElement("div");
    item.className = "shelf-item";
    if (b.cover) {
      const img = document.createElement("img");
      img.loading = "lazy";
      img.src = b.cover;
      img.alt = "";
      item.append(img);
    }
    const title = document.createElement("div");
    title.className = "shelf-title";
    title.textContent = b.title || b.bookId;
    title.title = b.title || b.bookId || "";
    const author = document.createElement("div");
    author.className = "shelf-author";
    author.textContent = b.author || "";
    item.append(title, author);
    wrap.append(item);
  }
  return wrap;
}

$("#detail-close").addEventListener("click", () => $("#detail-dialog").close());
$("#detail-reload").addEventListener("click", () => showDetails(detailAccount, true));

/* ---------- Reading challenge ---------- */

let challengeAlias = null;
// Account whose shelf is already rendered: keep it when returning to the same account and show the skeleton only after switching accounts, avoiding flicker.
let challengeRenderedFor = null;
// Account whose official challenge panel is already rendered; same semantics as above.
let officialRenderedFor = null;
let officialSig = "";
let challengeBooks = [];
const challengePicked = new Set();
let challengeSavedBooks = [];
let challengeRunning = false;
let challengeRunTimer = null;

async function openChallenge() {
  setView("challenge");
  const accounts = allAccounts.length ? allAccounts : await api("/api/accounts").catch(() => []);
  const sel = $("#challenge-account");
  if (!accounts.length) {
    $("#challenge-panel").classList.add("hidden");
    $("#official-challenge-wrap").hidden = true;
    $("#challenge-empty").classList.remove("hidden");
    challengeAlias = null;
    challengeRenderedFor = null;
    officialRenderedFor = null;
    // After all accounts are deleted the banner still shows the previous account's switch state, so hide it too.
    $("#challenge-banner").classList.add("hidden");
    return;
  }
  $("#challenge-panel").classList.remove("hidden");
  $("#challenge-empty").classList.add("hidden");
  $("#challenge-banner").classList.remove("hidden");
  // Follow the remembered account: returning to this page keeps the last selection instead of resetting to the first in the list.
  challengeAlias = resolvePicked(accounts, challengeAlias);
  // Keep rings already drawn for the same account. Hiding them while waiting for the API would make the cached panel blink out and back.
  if (officialRenderedFor !== challengeAlias) $("#official-challenge-wrap").hidden = true;
  // Do not rebuild the dropdown when the account is unchanged; rebuilding the custom dropdown flashes its label.
  syncOptions(sel, accounts.map((a) => ({ value: a.vid, text: displayName(a) })), challengeAlias);
  await loadChallenge();
}

async function loadChallenge() {
  if (!challengeAlias) return;
  const vid = challengeAlias;
  const firstLoad = challengeRenderedFor !== vid;
  if (firstLoad) {
    challengeBooksSig = "";
    $("#challenge-books").innerHTML = skeletonCardsHTML(18, 190, true);
    // Disable the config area during first load and after a failure: the form still holds the previous account's values,
    // and allowing save would write A's config into B.
    setChallengePanelEnabled(false);
  } else if (isFresh(challengeCacheKey(vid), 30000)) {
    // Data is still fresh, so no redraw. Returning to the page keeps it as-is without flicker.
    // The official panel has its own cache, so let it decide whether to fetch.
    loadOfficialChallenge();
    return;
  }
  try {
    // GET details uses the local cache and returns the shelf and reading config together.
    const d = await api(`/api/accounts/${encodeURIComponent(vid)}/details`);
    if (vid !== challengeAlias) return; // Account changed while waiting; discard the stale response
    challengeRenderedFor = vid;
    renderChallenge(d);
    markFresh(challengeCacheKey(vid));
  } catch (err) {
    if (vid !== challengeAlias) return; // A late error must not overwrite the current account
    if (challengeRenderedFor !== vid) {
      $("#challenge-books").innerHTML = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
    } else {
      toast(`书架刷新失败：${err.message}`, "error");
    }
  }
  loadOfficialChallenge();
}

// Challenge freshness is per account, so switching accounts forces a refetch.
function challengeCacheKey(vid) {
  return `challenge:${vid}`;
}

// Disable the whole challenge config area during first load and after failure; restore it after a successful render.
function setChallengePanelEnabled(enabled) {
  for (const id of ["challenge-enabled", "challenge-runat-input", "challenge-minutes-input", "challenge-skip-if-read", "challenge-save", "challenge-run"]) {
    const el = $("#" + id);
    if (el) el.disabled = !enabled;
  }
}

/* ---------- Official challenge progress ---------- */

async function loadOfficialChallenge() {
  const vid = challengeAlias;
  if (!vid) return;
  const wrap = $("#official-challenge-wrap");
  // Keep the rendered panel when returning to the same account; replace it in place when data arrives.
  if (officialRenderedFor !== vid) {
    officialSig = "";
    wrap.hidden = true;
    wrap.textContent = "";
  } else if (isFresh(officialCacheKey(vid), 30000)) {
    // Just fetched, so leave the panel as-is.
    return;
  }
  try {
    // Fetch progress and history in parallel; a history failure does not block the main panel (caught and set to null).
    const [d, h] = await Promise.all([
      api(`/api/accounts/${encodeURIComponent(vid)}/challenge`),
      api(`/api/accounts/${encodeURIComponent(vid)}/challenge/history`).catch(() => null),
    ]);
    if (vid !== challengeAlias) return; // Account changed while waiting; discard the stale response
    officialRenderedFor = vid;
    renderOfficialChallenge(((d.challenge || {}).challengeList || []), !!d.auto_join, h);
    markFresh(officialCacheKey(vid));
  } catch (err) {
    // The panel is supplementary; keep it hidden if the first load fails and leave details to the console.
    console.warn("官方挑战进度加载失败:", err.message);
  }
}

function officialCacheKey(vid) {
  return `official:${vid}`;
}

// Auto-join next challenge: the switch only persists; the scheduler performs it; roll back the checkbox on failure.
function wireAutoJoinSwitch() {
  const el = $("#challenge-auto-join");
  if (!el) return;
  el.addEventListener("change", async () => {
    const enabled = el.checked;
    try {
      await api(`/api/accounts/${encodeURIComponent(challengeAlias)}/challenge/auto-join`, {
        method: "POST",
        body: JSON.stringify({ enabled }),
      });
      toast(enabled ? "已开启：挑战结束后自动参与下一期" : "已关闭自动参与", "ok");
    } catch (err) {
      el.checked = !enabled;
      toast(`保存失败：${err.message}`, "error");
    }
  });
}

// Enrollment is handled by the auto-join-next scheduler; the frontend no longer offers manual enrollment.

function renderOfficialChallenge(challengeList, autoJoin = false, historyData) {
  const wrap = $("#official-challenge-wrap");
  // Show only valid challenges: real entries have both id and status; the rest are enrollment placeholders from the upstream API.
  const active = challengeList.filter((c) => c.id && c.status);
  if (!active.length) {
    officialSig = "";
    wrap.hidden = true;
    return;
  }
  // History shows only the latest entry by default; collapse the rest so a long list does not blow up the panel.
  const pastRows = (historyData && historyData.history && historyData.history.challenges) || [];
  const ordered = [...active].sort((a, b) => ((b.challenge || {}).challengeDay || 0) - ((a.challenge || {}).challengeDay || 0));
  // The signature covers only fields actually rendered. currentTime, remainTimes, and todayJoinCount change every second;
  // including them would tear down and redraw the whole panel on every return, flashing the rings and medals.
  const officialKey = JSON.stringify([
    ordered.map((c) => [
      c.id || "", c.status || 0, c.readDays || 0, (c.readDateList || []).length, c.readTime || 0,
      c.remainDays ?? 0, c.startTime || 0, c.endTime || 0, c.challenge || {},
      c.baseMedalPicUrl || "", c.challengingCnt || 0, c.succCnt || 0,
    ]),
    autoJoin,
    pastRows.map((h) => [h.startTime || 0, h.endTime || 0, h.challengeDay || 0, h.status || 0]),
  ]);
  // Do not tear down and redraw the panel when the same progress is shown again; the rings and medals would flash.
  if (officialKey === officialSig && wrap.childElementCount && !wrap.hidden) return;
  officialSig = officialKey;
  const pastRowHtml = (h) => `<p>${fmtDay(h.startTime)} — ${fmtDay(h.endTime)} · ${escapeHtml(h.challengeDay)} 天 · <b class="${h.status === 2 ? "ok" : "dim"}">${h.status === 2 ? "挑战成功" : "未完成"}</b></p>`;
  const historyRow = pastRows.length
    ? `<div class="challenge-history"><span>挑战记录</span><div>
          <div class="challenge-history-latest">${pastRowHtml(pastRows[0])}${
            pastRows.length > 1
              ? `<button type="button" class="challenge-history-toggle" aria-expanded="false">展开全部 ${pastRows.length} 条</button>`
              : ""
          }</div>
          ${pastRows.length > 1 ? `<div class="challenge-history-more" hidden>${pastRows.slice(1).map(pastRowHtml).join("")}</div>` : ""}
        </div></div>`
    : "";
  const wireHistoryToggle = () => {
    const toggle = wrap.querySelector(".challenge-history-toggle");
    if (!toggle) return;
    toggle.addEventListener("click", () => {
      const more = wrap.querySelector(".challenge-history-more");
      const open = more.hasAttribute("hidden");
      if (open) more.removeAttribute("hidden");
      else more.setAttribute("hidden", "");
      toggle.setAttribute("aria-expanded", String(open));
      toggle.textContent = open ? "收起" : `展开全部 ${pastRows.length} 条`;
    });
  };
  // Render the account-level auto-join switch once, at the end of the last panel.
  const autoRow = `
      <label class="challenge-auto-row">
        <span class="switch"><input type="checkbox" id="challenge-auto-join"${autoJoin ? " checked" : ""}><i></i></span>
        <span>挑战结束后自动参与下一期（免费 21 天挑战，勋章与奖励由官方自动发放）</span>
      </label>`;
  const statusText = (c) => (c.status === 1 ? "进行中" : c.status === 2 ? "已完成" : "已结束");

  // History and the auto-join switch belong to the 21-day challenge; when it is absent, attach them to the first section.
  const sharedIndex = Math.max(0, ordered.findIndex((c) => c.id === "ChallengeLongTermFree"));
  const badge = ordered.some((c) => c.status === 1) ? "进行中" : statusText(ordered[0]);

  wrap.textContent = "";
  // Merge all official challenges into one panel, separated by dividers.
  const panel = document.createElement("div");
  panel.className = "panel official-challenge-panel";
  const R = 52;
  const circ = (2 * Math.PI * R).toFixed(1);
  const ring = (pct, value, unit, label, target) => `
    <div class="challenge-metric">
      <div class="challenge-ring" role="img" aria-label="${escapeHtml(label + " " + value + " " + unit + "，目标 " + target + " " + unit + "，完成 " + Math.round(pct) + "%")}">
        <svg viewBox="0 0 120 120" aria-hidden="true">
          <circle class="ring-track" cx="60" cy="60" r="${R}"></circle>
          <circle class="ring-fill" cx="60" cy="60" r="${R}" stroke-dasharray="${circ}"
            stroke-dashoffset="${(circ * (1 - pct / 100)).toFixed(1)}"${pct <= 0 ? ' style="opacity:0"' : ''}></circle>
        </svg>
        <div class="ring-center"><b>${escapeHtml(value)}<small>${unit}</small></b><span>${Math.round(pct)}% 已完成</span></div>
      </div>
      <div class="challenge-metric-label">${label}<span>目标 ${escapeHtml(target)} ${unit}</span></div>
    </div>`;
  const sectionHtml = (c, shared) => {
    const ch = c.challenge || {};
    const signedDays = c.readDays || (c.readDateList || []).length;
    const dayPct = Math.min(100, (signedDays / (ch.targetDay || 1)) * 100);
    const timePct = Math.min(100, ((c.readTime || 0) / (ch.targetTime || 1)) * 100);
    const now = c.currentTime || Math.floor(Date.now() / 1000);
    // Prefer the server's remainDays; fall back to estimating from endTime.
    const remainDays = c.remainDays ?? (c.endTime ? Math.max(0, Math.ceil((c.endTime - now) / 86400)) : 0);
    return `
    <div class="challenge-section">
      <div class="challenge-section-grid">
        <div class="challenge-rings">
          ${ring(dayPct, signedDays, "天", "累计打卡", ch.targetDay)}
          ${ring(timePct, ((c.readTime || 0) / 3600).toFixed(1), "小时", "阅读时长", (ch.targetTime || 0) / 3600)}
        </div>
        <div class="challenge-info">
          <div class="challenge-period">
            <span>挑战周期</span>
            <div><b>${escapeHtml(ch.challengeDay)} 天<span class="challenge-remaining">剩余 ${escapeHtml(remainDays)} 天</span></b>
              <p>${fmtDay(c.startTime)} — ${fmtDay(c.endTime)}</p></div>
          </div>
          <div><span>达标条件</span><b>累计阅读 ${escapeHtml(fmtDuration(ch.targetTime))} · 打卡 ${escapeHtml(ch.targetDay)} 天</b></div>
          ${c.baseMedalPicUrl ? `
          <div><span>挑战勋章</span><b class="challenge-medal"><img src="${escapeHtml(c.baseMedalPicUrl)}" alt="挑战勋章" loading="lazy"><small>${c.status === 2 ? "已获得" : "完成挑战自动发放"}</small></b></div>` : ""}
          <div><span>报名费用</span><b>${ch.price ? `¥${(ch.price / 100).toFixed(0)}<small>报名即得体验卡 ${escapeHtml(ch.initRewardCard)} 天</small>` : "免费"}</b></div>
          ${(ch.reachRewardCard || ch.reachRewardCoin) ? `<div><span>达标奖励</span><b>体验卡 ${escapeHtml(ch.reachRewardCard || 0)} 天 或 书币 ${escapeHtml(ch.reachRewardCoin || 0)} 个</b></div>` : ""}
          <div><span>全站数据</span><b>${escapeHtml(c.challengingCnt ?? 0)} 人参赛 · ${escapeHtml(c.succCnt ?? 0)} 人成功</b></div>
        </div>
      </div>${shared}
    </div>`;
  };
  panel.innerHTML = `
    <div class="panel-bar">
      <span class="panel-title">官方挑战赛进度</span>
      <span class="award-badge">${badge}</span>
    </div>
    <div class="official-challenge-body">
      ${ordered.map((c, index) => sectionHtml(c, index === sharedIndex ? `${historyRow}${autoRow}` : "")).join("")}
    </div>`;
  wrap.append(panel);
  wrap.hidden = false;
  wireHistoryToggle();
  wireAutoJoinSwitch();
}

let challengeBooksSig = "";

function renderChallenge(d) {
  challengeBooks = Array.isArray(d.books) ? d.books : [];
  const cfg = d.reading || {};
  const savedIds = Array.isArray(cfg.book_ids) ? cfg.book_ids : [];

  $("#challenge-state").textContent = cfg.enabled ? "已开启" : "未开启";
  $("#challenge-banner").classList.toggle("on", !!cfg.enabled);
  $("#challenge-banner").classList.toggle("off", !cfg.enabled);
  $("#challenge-runat").textContent = cfg.run_at || "—";
  $("#challenge-minutes").textContent = `${cfg.minutes || 30} 分钟`;
  $("#challenge-enabled").checked = !!cfg.enabled;
  const runatValue = cfg.run_at || "03:00";
  const runatInput = $("#challenge-runat-input");
  if (![...runatInput.options].some((o) => o.value === runatValue)) {
    // A saved time outside the 30-minute slots gets an extra option so it does not display as empty
    const opt = document.createElement("option");
    opt.value = opt.textContent = runatValue;
    runatInput.append(opt);
  }
  if (runatInput.value !== runatValue) {
    runatInput.value = runatValue;
    // Dispatch change so the custom dropdown syncs its button label
    runatInput.dispatchEvent(new Event("change"));
  }
  $("#challenge-minutes-input").value = cfg.minutes || 30;
  // "Skip if read today" switch: checked by default when the server has no stored value.
  $("#challenge-skip-if-read").checked = cfg.skip_if_read !== false;
  // running is server process state, not part of the reading config; an active session (including one started by the scheduler) starts being tracked as soon as the page opens.
  updateChallengeButtons(!!d.running);
  if (d.running) startChallengePolling(challengeAlias);
  else stopChallengePolling();
  $("#challenge-laststatus").textContent = cfg.last_status
    ? `上次执行（${cfg.last_run_date || "—"}):${cfg.last_status}`
    : "尚未执行过";
  setChallengePanelEnabled(true);

  const grid = $("#challenge-books");
  const bookSig = [
    savedIds.join(","),
    challengeBooks.map((b) => [b.bookId, b.cover || "", b.title || "", b.author || b.authorName || ""].join("\t")).join("\n"),
  ].join("\n");
  // Do not tear down and redraw when the shelf is unchanged, so covers do not flash; leave unsaved selections in place.
  if (bookSig === challengeBooksSig && grid.childElementCount && !grid.querySelector(".skeleton-cards")) return;
  challengeBooksSig = bookSig;
  challengePicked.clear();
  challengeSavedBooks = savedIds;
  for (const id of savedIds) challengePicked.add(id);
  grid.textContent = "";
  if (!challengeBooks.length) {
    // An empty cached shelf is not blocking: session start and the daily scheduler fetch the shelf and pick randomly in real time.
    grid.innerHTML = '<p class="empty">书架缓存为空，可在详情页刷新数据；不影响「从书架随机阅读」。</p>';
    return;
  }
  for (const b of challengeBooks) {
    const card = document.createElement("div");
    card.className = "book-card" + (challengePicked.has(b.bookId) ? " selected" : "");
    card.title = b.title || b.bookId || "";
    if (b.cover) {
      const img = document.createElement("img");
      img.loading = "lazy";
      img.src = b.cover;
      img.alt = "";
      card.append(img);
    } else {
      const ph = document.createElement("div");
      ph.className = "book-card-placeholder";
      ph.textContent = "▤";
      card.append(ph);
    }
    const meta = document.createElement("div");
    meta.className = "book-meta";
    const bookTitle = b.title || "未命名书籍";
    const bookAuthor = b.author || b.authorName || "未知作者";
    meta.innerHTML = `<div class="book-title" title="${escapeHtml(bookTitle)}">${escapeHtml(bookTitle)}</div><div class="book-author">${escapeHtml(bookAuthor)}</div>`;
    card.append(meta);
    const check = document.createElement("span");
    check.className = "check";
    check.textContent = "✓";
    card.append(check);
    card.addEventListener("click", () => {
      if (challengePicked.has(b.bookId)) {
        challengePicked.delete(b.bookId);
        card.classList.remove("selected");
      } else {
        challengePicked.add(b.bookId);
        card.classList.add("selected");
      }
    });
    grid.append(card);
  }
}

// "Run now" and "Stop reading" are the same button: label, icon, and color follow session state.
// Do not redraw when state is unchanged; replacing innerHTML regenerates the icon and flashes.
let challengeBtnRunning = null;
function updateChallengeButtons(running) {
  running = !!running;
  challengeRunning = running;
  if (challengeBtnRunning === running) return;
  challengeBtnRunning = running;
  const btn = $("#challenge-run");
  btn.classList.toggle("danger", running);
  btn.innerHTML = running
    ? `<span class="nav-icon">${iconSvg("square")}</span>停止阅读`
    : `<span class="nav-icon">${iconSvg("play")}</span>立即执行`;
}

$("#challenge-account").addEventListener("change", (e) => {
  challengeAlias = e.target.value;
  setPickedAlias(challengeAlias);
  renderAccounts();
  stopChallengePolling();
  loadChallenge();
});

$("#challenge-save").addEventListener("click", async () => {
  if (!challengeAlias) return;
  const btn = $("#challenge-save");
  setBusy(btn, true);
  try {
    await api(`/api/accounts/${encodeURIComponent(challengeAlias)}/reading`, {
      method: "POST",
      body: JSON.stringify({
        enabled: $("#challenge-enabled").checked,
        book_ids: Array.from(challengePicked),
        minutes: Number($("#challenge-minutes-input").value) || 30,
        run_at: $("#challenge-runat-input").value || "03:00",
        skip_if_read: $("#challenge-skip-if-read").checked,
      }),
    });
    $("#challenge-state").textContent = $("#challenge-enabled").checked ? "已开启" : "未开启";
    challengeSavedBooks = Array.from(challengePicked);
    $("#challenge-banner").classList.toggle("on", $("#challenge-enabled").checked);
    $("#challenge-banner").classList.toggle("off", !$("#challenge-enabled").checked);
    $("#challenge-runat").textContent = $("#challenge-runat-input").value || "03:00";
    $("#challenge-minutes").textContent = `${$("#challenge-minutes-input").value || 30} 分钟`;
    toast($("#challenge-enabled").checked
      ? ($("#challenge-skip-if-read").checked ? "已保存，到点检查当日阅读，未读时自动补读" : "已保存，到点自动参与阅读挑战")
      : "配置已保存（未开启）", "ok");
  } catch (err) {
    toast(`保存失败：${err.message}`, "error");
  }
  setBusy(btn, false);
});

async function runChallengeNow() {
  if (!challengeAlias) return;
  // Allow running without a selected shelf; the server fetches the shelf and picks one at random.
  const btn = $("#challenge-run");
  setBusy(btn, true);
  try {
    const data = await api(`/api/accounts/${encodeURIComponent(challengeAlias)}/reading/run`, { method: "POST" });
    toast(data.resumed ? "继续上次未完成的阅读" : "阅读会话已启动，每 30 秒记 0.5 分钟", "ok");
  } catch (err) {
    toast(`启动失败：${err.message}`, "error");
    setBusy(btn, false);
    return;
  }
  setBusy(btn, false);
  updateChallengeButtons(true);
  startChallengePolling(challengeAlias);
}

function stopChallengePolling() {
  if (challengeRunTimer) {
    clearInterval(challengeRunTimer);
    challengeRunTimer = null;
  }
}

// Polling is bound to the account that started it and stops on account change or page exit, so state does not leak to another account.
// Sessions last up to 8 hours, so there is no poll limit; skip requests while the page is hidden.
function startChallengePolling(vid) {
  stopChallengePolling();
  challengeRunTimer = setInterval(async () => {
    if (vid !== challengeAlias || currentView !== "challenge") {
      stopChallengePolling();
      return;
    }
    if (document.hidden) return;
    try {
      const cfg = await api(`/api/accounts/${encodeURIComponent(vid)}/reading`);
      if (vid !== challengeAlias) return;
      updateChallengeButtons(!!cfg.running);
      $("#challenge-laststatus").textContent = cfg.last_status || (cfg.running ? "阅读中…" : "已结束");
      if (!cfg.running) stopChallengePolling();
    } catch { /* Ignore a single polling failure */ }
  }, 5000);
}

async function stopChallenge() {
  if (!challengeAlias) return;
  const okStop = await confirmAction({
    title: "停止阅读",
    message: "确定停止本次阅读会话？已上报的时长会保留，当日不再重跑。",
    confirmText: "停止",
  });
  if (!okStop) return;
  try {
    await api(`/api/accounts/${encodeURIComponent(challengeAlias)}/reading/stop`, { method: "POST" });
    $("#challenge-laststatus").textContent = "正在停止…";
  } catch (err) {
    toast(`停止失败：${err.message}`, "error");
  }
}

$("#challenge-run").addEventListener("click", () => (challengeRunning ? stopChallenge() : runChallengeNow()));
$("#challenge-goto-accounts").addEventListener("click", () => {
  setView("accounts");
  loadAccounts(true);
});

/* ---------- My Reading (weekly rewards) ---------- */

let readingAlias = null;
let readingData = null;
let readingCard = null;
let readingPrefs = {};
let weeklyRequest = 0;
// Account whose weekly data is already rendered; same semantics as challengeRenderedFor.
let weeklyRenderedFor = null;
let weeklySig = "";

async function openReading() {
  setView("reading");
  const accounts = allAccounts.length ? allAccounts : await api("/api/accounts").catch(() => []);
  const sel = $("#reading-account");
  if (!accounts.length) {
    $("#reading-empty").classList.remove("hidden");
    $$("#view-reading .panel, #reading-stats").forEach((el) => el.classList.add("hidden"));
    readingAlias = null;
    weeklyRenderedFor = null;
    return;
  }
  $("#reading-empty").classList.add("hidden");
  $$("#view-reading .panel, #reading-stats").forEach((el) => el.classList.remove("hidden"));
  // Follow the remembered account: returning to this page keeps the last selection instead of resetting to the first in the list.
  readingAlias = resolvePicked(accounts, readingAlias);
  // Do not rebuild the dropdown when the account is unchanged; rebuilding the custom dropdown flashes its label.
  syncOptions(sel, accounts.map((a) => ({ value: a.vid, text: displayName(a) })), readingAlias);
  await loadWeekly();
}

function resetWeeklyUI() {
  // Clear dynamic areas before loading so the previous account's data does not linger.
  readingData = null;
  readingCard = null;
  readingPrefs = {};
  for (const id of ["reading-stat-time", "reading-stat-week-detail", "reading-stat-days",
    "reading-stat-month", "reading-stat-month-detail", "reading-stat-card", "reading-stat-card-sub",
    "reading-stat-coin", "reading-stat-coin-sub"]) {
    $("#" + id).textContent = "—";
  }
  delete $("#reading-stat-week-detail").dataset.days;
  $("#reading-time-progress-label").textContent = "";
  $("#reading-day-progress-label").textContent = "";
  $("#reading-rules").textContent = "";
  // The switch is account-level state; a failed load must not leave the previous account's checkmark.
  const actAuto = $("#act-auto-claim");
  if (actAuto) actAuto.checked = false;
}

async function loadWeekly() {
  if (!readingAlias) return;
  const request = ++weeklyRequest;
  const vid = readingAlias;
  const firstLoad = weeklyRenderedFor !== vid;
  if (firstLoad) {
    weeklySig = "";
    resetWeeklyUI();
    $("#reading-time-awards").innerHTML = skeletonCardsHTML(5, 148);
    $("#reading-day-awards").innerHTML = skeletonCardsHTML(3, 148);
  } else if (isFresh(weeklyCacheKey(vid), 30000)) {
    // Data is still fresh, so no redraw. Returning to the page keeps it as-is without flicker.
    return;
  }
  loadBalance(vid, request, firstLoad);
  try {
    const d = await api(`/api/accounts/${encodeURIComponent(vid)}/weekly`);
    if (request !== weeklyRequest) return;
    readingData = d.weekly || {};
    readingCard = d.card || null;
    readingPrefs = d.prefs || {};
    const actAuto = $("#act-auto-claim");
    if (actAuto) actAuto.checked = !!d.act_auto;
    weeklyRenderedFor = vid;
    renderWeekly();
    markFresh(weeklyCacheKey(vid));
  } catch (err) {
    if (request !== weeklyRequest) return;
    if (firstLoad) {
      weeklySig = "";
      const msg = `加载失败：${escapeHtml(err.message)}`;
      $("#reading-time-awards").innerHTML = `<p class="empty">${msg}</p>`;
      $("#reading-day-awards").innerHTML = `<p class="empty">${msg}</p>`;
    } else {
      // Do not replace existing content with an error: a brief mobile network hiccup should not wipe out a loaded panel.
      toast(`刷新失败：${err.message}`, "error");
    }
  }
}

// Weekly freshness is per account, so switching accounts forces a refetch.
function weeklyCacheKey(vid) {
  return `weekly:${vid}`;
}

// The coin balance is fetched separately so failure does not block the reward panel; vid and request are captured at call time
// to keep stale responses from landing after an account switch; a failed silent refresh keeps the old value.
async function loadBalance(vid, request, firstLoad) {
  try {
    const b = await api(`/api/accounts/${encodeURIComponent(vid)}/balance`);
    if (request !== weeklyRequest) return;
    $("#reading-stat-coin").textContent = `${b.balance ?? 0} 个`;
    $("#reading-stat-coin-sub").textContent = `含赠币 ${b.gift_balance ?? 0} 个`;
  } catch (err) {
    if (request !== weeklyRequest || !firstLoad) return;
    $("#reading-stat-coin").textContent = "—";
    $("#reading-stat-coin-sub").textContent = "加载失败";
  }
}

function fmtDuration(sec) {
  sec = Math.max(0, Math.floor(sec || 0));
  if (sec === 0) return "0 分钟";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (h > 0) return m > 0 ? `${h} 小时 ${m} 分钟` : `${h} 小时`;
  return m > 0 ? `${m} 分钟` : `${sec} 秒`;
}

// "Read 30 minutes", "read 1 hour", "read 2 days" -> seconds/days for the progress bar.
function parseLevelGoal(desc) {
  const sec = desc && desc.match(/读 (\d+) 分钟/);
  if (sec) return { seconds: Number(sec[1]) * 60 };
  const hour = desc && desc.match(/读 (\d+) 小时/);
  if (hour) return { seconds: Number(hour[1]) * 3600 };
  const day = desc && desc.match(/读 (\d+) 天/);
  if (day) return { days: Number(day[1]) };
  return {};
}

// Reward description: prefer joining awardChoices (all called trial cards); without details, use the server text
// and replace "unlimited card" with "trial card".
function choicesDesc(a) {
  const choices = a.awardChoices || [];
  if (choices.length) {
    return "可得 " + choices
      .map((c) => (c.choiceType === 1 ? `体验卡 ${c.awardNum} 天` : `书币 ${c.awardNum} 个`))
      .join(" 或 ");
  }
  return String(a.awardChoicesDesc || "").replaceAll("无限卡", "体验卡");
}

function weeklyCard(a, weekly, prefs) {
  const goal = parseLevelGoal(a.awardLevelDesc);
  const claimed = a.awardStatus === 2;
  const claimable = a.awardStatus === 1;
  const locked = a.awardStatus === 0;
  const prefChoice = Number(prefs[a.awardLevelId]) || 0;

  const card = document.createElement("div");
  card.className = "reward-card";

  const top = document.createElement("div");
  top.className = "reward-top";
  top.innerHTML = `<span class="reward-title">${escapeHtml(a.awardLevelDesc || "阅读奖励")}</span>`;
  const badge = document.createElement("span");
  badge.className = "award-badge";
  badge.textContent = a.awardStatusDesc || (claimed ? "已领取" : claimable ? "可领取" : "未达成");
  top.append(badge);
  card.append(top);

  const desc = document.createElement("div");
  desc.className = "reward-desc";
  desc.textContent = choicesDesc(a);
  card.append(desc);

  // Progress bar: time rewards use this week's seconds, day rewards use this week's days, capped at 100%.
  if (goal.seconds || goal.days) {
    const done = goal.seconds ? weekly.readingTime : weekly.readingDay;
    const need = goal.seconds || goal.days;
    const pct = Math.min(100, Math.round((done / need) * 100));
    let label = goal.seconds
      ? `${Math.floor(done / 60)} / ${need / 60} 分钟`
      : `${done} / ${need} 天`;
    if (goal.seconds && need >= 3600) {
      label = `${Math.round((done / 3600) * 10) / 10} / ${need / 3600} 小时`;
    }
    const row = document.createElement("div");
    row.className = "reward-progress-row";
    row.innerHTML = `<div class="reward-progress"><i style="transform:scaleX(${(pct / 100).toFixed(4)})"></i></div>`;
    const tag = document.createElement("span");
    tag.className = "reward-progress-label";
    tag.textContent = label;
    row.append(tag);
    card.append(row);
  }

  // Two buttons, coins/trial card; clicking saves the weekly auto-claim preference (written to the database).
  // The selected option is marked with an outline color.
  const actions = document.createElement("div");
  actions.className = "reward-actions";
  for (const c of a.awardChoices || []) {
    const isCard = c.choiceType === 1;
    const name = isCard ? "体验卡" : "书币";
    const val = `${c.awardNum}${isCard ? " 天" : " 个"}`;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "reward-btn";
    btn.title = `设为每周自动领取：${name} ${val}`;
    if (claimable) {
      btn.classList.add("claimable");
      btn.textContent = `${name} ${val}`;
    } else {
      // The outline reflects the saved preference, not whether this week was claimed; changing it moves to the new option to auto-claim it from next week.
      const selected = prefChoice === c.choiceType;
      const claimedThisWeek = claimed && a.awardChooseType === c.choiceType;
      btn.classList.add(selected ? "selected" : "plain");
      if (claimedThisWeek) {
        btn.classList.add("claimed");
        btn.textContent = `✓ ${name} ${val}`;
      } else {
        btn.textContent = `${name} ${val}`;
      }
    }
    btn.addEventListener("click", () => saveRewardChoice(a, c, btn));
    actions.append(btn);
  }
  card.append(actions);
  return card;
}

// Render this week's daily reading seconds as a mini bar chart; bars are focusable and show the exact duration on hover or keyboard focus.
// readDays has seven entries, Monday to Sunday.
function renderWeekBars(root, readDays) {
  const labels = ["一", "二", "三", "四", "五", "六", "日"];
  const days = readDays.slice(-labels.length);
  // Returning to the reading page refetches data. Do not tear down and redraw when the days are unchanged, or the bars flash.
  const signature = days.join(",");
  if (root.dataset.days === signature) return;
  root.dataset.days = signature;
  const offset = labels.length - days.length;
  root.textContent = "";
  if (!days.length || days.every((s) => !s)) {
    root.textContent = "本周还没有阅读记录";
    return;
  }
  const max = Math.max(...days, 1);
  // The index maps to a weekday only with a full week; today's weekday is 0=Monday.
  const today = days.length === labels.length ? (new Date().getDay() + 6) % 7 : -1;
  const bars = document.createElement("div");
  bars.className = "week-bars";
  bars.setAttribute("role", "list");
  bars.setAttribute("aria-label", "本周每日阅读时长");
  root.append(bars);
  days.forEach((sec, i) => {
    const label = labels[offset + i];
    const value = sec > 0 ? fmtDuration(sec) : "没有阅读";
    const col = document.createElement("span");
    col.className = "week-bar";
    if (i === today) col.classList.add("today");
    col.setAttribute("role", "listitem");
    col.setAttribute("tabindex", "0");
    col.setAttribute("aria-label", `周${label}:${value}`);
    col.dataset.tip = `周${label} · ${value}`;
    const name = document.createElement("b");
    name.textContent = label;
    col.append(name);
    // Days without reading keep an empty slot; a 2px baseline bar looks like an extra line.
    if (sec > 0) {
      const bar = document.createElement("i");
      // Bar height cap matches the slot height in CSS (40px).
      bar.style.height = Math.max(4, Math.round((sec / max) * 40)) + "px";
      col.insertBefore(bar, name);
    }
    bars.append(col);
  });
}

function renderWeekly() {
  const w = readingData || {};
  const sig = JSON.stringify({
    readingTime: w.readingTime,
    readingDay: w.readingDay,
    week: (w.weekReadDaysDetail || {}).readDays,
    month: w.monthReadDaysDetail,
    card: readingCard,
    ic: w.infiniteCard,
    prefs: readingPrefs,
    timeAwards: w.readtimeAwards,
    dayAwards: w.readdayAwards,
    rules: w.rewardRules,
  });
  // When returning to the same weekly data, do not tear down and redraw reward cards or bars.
  if (sig === weeklySig) return;
  weeklySig = sig;
  $("#reading-stat-time").textContent = fmtDuration(w.readingTime);
  renderWeekBars($("#reading-stat-week-detail"), (w.weekReadDaysDetail || {}).readDays || []);
  $("#reading-stat-days").textContent = `${w.readingDay ?? 0} 天`;
  $("#reading-stat-month").textContent = fmtDuration((w.monthReadDaysDetail || {}).readTimes);
  const monthDays = ((w.monthReadDaysDetail || {}).readDays || []).filter((s) => s > 0).length;
  $("#reading-stat-month-detail").textContent = `本月有 ${monthDays} 天读过`;
  // Unlimited-card remaining days come from the cached member card in details; weekly's infiniteCard does not reflect the real balance and is only a fallback.
  const mc = readingCard || {};
  const ic = w.infiniteCard || {};
  if (mc.has) {
    $("#reading-stat-card").textContent = `${mc.days} 天`;
    $("#reading-stat-card-sub").textContent = `${fmtDay(mc.expired_at)} 到期`;
  } else if (ic.day > 0) {
    $("#reading-stat-card").textContent = `${ic.day} 天`;
    $("#reading-stat-card-sub").textContent = ic.paying ? "付费会员" : ic.cardType === "novice" ? "新手卡" : "免费体验";
  } else {
    $("#reading-stat-card").textContent = "无";
    $("#reading-stat-card-sub").textContent = "还没有可用的体验卡";
  }

  const byGoal = (a, b) => {
    const ga = parseLevelGoal(a.awardLevelDesc) || {};
    const gb = parseLevelGoal(b.awardLevelDesc) || {};
    return (ga.seconds || (ga.days || 0) * 86400) - (gb.seconds || (gb.days || 0) * 86400);
  };
  const timeGrid = $("#reading-time-awards");
  timeGrid.textContent = "";
  for (const a of [...(w.readtimeAwards || [])].sort(byGoal)) timeGrid.append(weeklyCard(a, w, readingPrefs));
  $("#reading-time-progress-label").innerHTML = `本周已读 <b>${escapeHtml(fmtDuration(w.readingTime))}</b>`;

  const dayGrid = $("#reading-day-awards");
  dayGrid.textContent = "";
  for (const a of [...(w.readdayAwards || [])].sort(byGoal)) dayGrid.append(weeklyCard(a, w, readingPrefs));
  $("#reading-day-progress-label").innerHTML = `本周已读 <b>${escapeHtml(w.readingDay ?? 0)} 天</b>`;

  const rules = $("#reading-rules");
  rules.textContent = "";
  for (const rule of w.rewardRules || []) {
    const li = document.createElement("li");
    li.textContent = rule;
    rules.append(li);
  }
}

/* ---------- Reward choice (save weekly preference; scheduler auto-claims) ---------- */

function choiceLabel(choiceType, num) {
  return choiceType === 1 ? `体验卡 ${num} 天` : `书币 ${num} 个`;
}

async function saveRewardChoice(a, c, btn) {
  setBusy(btn, true);
  try {
    const p = await api(`/api/accounts/${encodeURIComponent(readingAlias)}/weekly/pref`, {
      method: "POST",
      body: JSON.stringify({ award_level_id: a.awardLevelId, choice_type: c.choiceType }),
    });
    readingPrefs = p.prefs || {};
    toast(`设置已保存：将自动领取${choiceLabel(c.choiceType, c.awardNum)}`, "ok");
    renderWeekly();
  } catch (err) {
    toast(`设置保存失败：${err.message}`, "error");
    setBusy(btn, false);
  }
}

// Trial-card auto-claim activity: roll back the checkbox on save failure; send no pointless request without an account.
$("#act-auto-claim").addEventListener("change", async (e) => {
  const enabled = e.target.checked;
  if (!readingAlias) {
    e.target.checked = !enabled;
    return;
  }
  try {
    await api(`/api/accounts/${encodeURIComponent(readingAlias)}/act/auto-claim`, {
      method: "POST",
      body: JSON.stringify({ enabled }),
    });
    toast(enabled ? "已开启：自动领取体验卡活动" : "已关闭自动领取", "ok");
  } catch (err) {
    e.target.checked = !enabled;
    toast(`保存失败：${err.message}`, "error");
  }
});

$("#reading-account").addEventListener("change", (e) => {
  readingAlias = e.target.value;
  setPickedAlias(readingAlias);
  renderAccounts();
  loadWeekly();
});
$("#reading-goto-accounts").addEventListener("click", () => {
  setView("accounts");
  loadAccounts(true);
});

/* ---------- Logs ---------- */

let logsTimer = null;
let logsRenderedKey = "";

async function openLogs() {
  setView("logs");
  const sel = $("#log-alias");
  const current = sel.value;
  const accounts = allAccounts.length ? allAccounts : await api("/api/accounts").catch(() => []);
  // Do not rebuild the dropdown when the account is unchanged; rebuilding the custom dropdown flashes its label.
  syncOptions(sel, [{ value: "", text: "全部账号" }]
    .concat(accounts.map((a) => ({ value: a.vid, text: displayName(a) }))), current);
  await loadLogs();
  if (!logsTimer) logsTimer = setInterval(() => { if (currentView === "logs" && !document.hidden) loadLogs(true, true); }, 10000);
}

async function loadLogs(silent = false, force = false) {
  const params = new URLSearchParams({ limit: "200" });
  if ($("#log-alias").value) params.set("vid", $("#log-alias").value);
  if ($("#log-level").value) params.set("level", $("#log-level").value);
  const cacheKey = `logs:${params}`;
  // Skip the request if data was just fetched; the page already auto-refreshes every 10 seconds.
  if (!force && isFresh(cacheKey, 10000)) return;
  try {
    const logs = await api(`/api/logs?${params}`);
    markFresh(cacheKey);
    $("#logs-updated").textContent = `更新于 ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}`;
    // On auto-refresh, rebuild the 200 DOM rows only when content changes, and do not interrupt the user's scroll position.
    const key = `${params}|${logs.length}|${logs[0]?.id ?? ""}`;
    // Returning to the page also avoids a rebuild when content is unchanged. silent only suppresses scroll reset during auto-refresh; neither path tears down the DOM here.
    if (key === logsRenderedKey && $("#logs-rows").childElementCount) return;
    logsRenderedKey = key;
    $("#logs-rows").textContent = "";
    if (!logs.length) {
      $("#logs-rows").innerHTML = '<p class="empty">暂无日志</p>';
    } else {
      const rows = document.createDocumentFragment();
      for (const e of logs) {
        const row = document.createElement("div");
        row.className = `log-row log-${e.level}`;
        const time = document.createElement("span");
        time.className = "log-time";
        time.dataset.label = "时间";
        time.textContent = fmtTime(e.ts);
        const level = document.createElement("span");
        level.className = "log-level";
        level.dataset.label = "级别";
        level.textContent = e.level;
        const source = document.createElement("span");
        source.className = "log-source";
        source.dataset.label = "来源";
        source.textContent = e.source || "-";
        const account = document.createElement("span");
        account.className = "log-alias";
        account.dataset.label = "账号";
        account.textContent = e.name || e.vid || "-";
        account.title = e.vid;
        const msg = document.createElement("span");
        msg.className = "log-msg";
        msg.dataset.label = "内容";
        msg.textContent = e.message;
        msg.title = e.message;
        row.append(time, level, source, account, msg);
        rows.append(row);
      }
      $("#logs-rows").append(rows);
      if (!silent) $("#logs-list").scrollTop = 0;
    }
  } catch (err) {
    if (!silent) toast(`加载日志失败：${err.message}`, "error");
  }
}

$("#log-alias").addEventListener("change", () => loadLogs());
$("#log-level").addEventListener("change", () => loadLogs());
$("#logs-clear").addEventListener("click", async () => {
  const okClear = await confirmAction({
    title: "清空日志",
    message: "确定清空全部日志？清空后无法恢复。",
    confirmText: "清空",
  });
  if (!okClear) return;
  try {
    await api("/api/logs", { method: "DELETE" });
    toast("日志已清空", "ok");
    loadLogs(false, true);
  } catch (err) {
    toast(`清空失败：${err.message}`, "error");
  }
});

/* ---------- Push settings ---------- */

const pushTypes = {
  bark: {
    label: "Bark", desc: "iOS 通知，免费、可自建服务端",
    fields: [["device_key", "Device Key", true], ["server", "服务端地址", false, "https://api.day.app"]],
  },
  telegram: {
    label: "Telegram", desc: "无条数限制，网络需可访问 Telegram",
    fields: [["bot_token", "Bot Token", true], ["chat_id", "Chat ID", true]],
  },
  serverchan: {
    label: "Server酱", desc: "消息直接送达，免费版每天限 5 条",
    fields: [["send_key", "SendKey", true]],
  },
  pushplus: {
    label: "pushplus", desc: "推送服务，需先订阅",
    fields: [["token", "Token", true]],
  },
};

let pushSig = "";

async function loadPushChannels() {
  // Skip the request if data was just fetched; push config rarely changes between pages.
  if (isFresh("push", 60000)) return;
  let channels;
  try {
    channels = await api("/api/settings/push");
  } catch (err) {
    // Do not replace existing cards with an error: a brief mobile network hiccup should not wipe out a filled-in form.
    if ($("#push-list").querySelector(".push-card")) {
      toast(`推送配置刷新失败：${err.message}`, "error");
      return;
    }
    pushSig = "";
    $("#push-list").innerHTML = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
    return;
  }
  markFresh("push");
  const byType = {};
  for (const c of channels) byType[c.type] = c;

  let enabledCount = 0;
  for (const type of Object.keys(pushTypes)) if (byType[type]?.enabled) enabledCount++;
  const summary = $("#push-summary");
  if (summary) summary.textContent = `${enabledCount}/${Object.keys(pushTypes).length} 个渠道已开启`;
  const sig = JSON.stringify(channels);
  const list = $("#push-list");
  // Keep the form when config is unchanged, avoiding flashes on inputs and switches and preserving unsaved drafts.
  if (sig === pushSig && list.querySelector(".push-card")) return;
  pushSig = sig;
  list.textContent = "";

  for (const [type, meta] of Object.entries(pushTypes)) {
    const ch = byType[type] || { type, enabled: false, params: {} };
    const saved = ch.params || {};

    const card = document.createElement("div");
    card.className = "push-card";

    const head = document.createElement("div");
    head.className = "push-card-head";
    const info = document.createElement("div");
    const name = document.createElement("div");
    name.className = "push-card-name";
    name.textContent = meta.label;
    const desc = document.createElement("div");
    desc.className = "push-card-desc";
    desc.textContent = meta.desc;
    info.append(name, desc);

    const sw = document.createElement("label");
    sw.className = "switch";
    const swInput = document.createElement("input");
    swInput.type = "checkbox";
    swInput.checked = !!ch.enabled;
    swInput.setAttribute("aria-label", `启用 ${meta.label} 推送`);
    const slider = document.createElement("i");
    sw.append(swInput, slider);
    swInput.addEventListener("change", () => saveChannel(type, swInput.checked, collectParams(card), swInput));
    head.append(info, sw);
    card.append(head);

    const fields = document.createElement("div");
    fields.className = "push-fields";
    const inputs = {};
    for (const [key, label, required, def] of meta.fields) {
      const field = document.createElement("label");
      field.className = "push-field";
      const fieldLabel = document.createElement("span");
      fieldLabel.textContent = required ? `${label}（必填）` : label;
      const input = document.createElement("input");
      input.type = key.includes("token") || key.includes("key") ? "password" : "text";
      input.className = "push-param-input";
      input.value = saved[key] !== undefined ? saved[key] : (def || "");
      input.placeholder = label;
      input.setAttribute("aria-label", label);
      input.dataset.key = key;
      if (required) input.required = true;
      inputs[key] = input;
      field.append(fieldLabel, input);
      fields.append(field);
    }
    card.append(fields);

    const ops = document.createElement("div");
    ops.className = "push-card-ops";
    const saveBtn = button("保存参数", "btn", () => saveChannel(type, swInput.checked, collectParams(fields), saveBtn));
    const testBtn = button("发送测试", "btn", async () => {
      const params = collectParams(fields);
      setBusy(testBtn, true);
      try {
        await api(`/api/settings/push/${type}/test`, { method: "POST", body: JSON.stringify({ params }) });
        toast("测试消息已发送，请查收", "ok");
      } catch (err) {
        toast(`测试失败：${err.message}`, "error");
      }
      setBusy(testBtn, false);
    });
    ops.append(saveBtn, testBtn);
    card.append(ops);

    function collectParams(scope) {
      const out = {};
      scope.querySelectorAll(".push-param-input").forEach((i) => { out[i.dataset.key] = i.value.trim(); });
      return out;
    }

    list.append(card);
  }
}

async function saveChannel(type, enabled, params, btn) {
  setBusy(btn, true);
  try {
    await api("/api/settings/push", {
      method: "POST",
      body: JSON.stringify({ type, enabled, params }),
    });
    // Config changed, so invalidate the cache; the next visit to this page must refetch.
    dropFresh("push");
    pushSig = "";
    toast(enabled ? "已开启" : "配置已保存（未开启）", "ok");
  } catch (err) {
    toast(`保存失败：${err.message}`, "error");
  }
  setBusy(btn, false);
}

/* ---------- Bootstrap ---------- */

renderIcons();
// A valid view hash opens that page directly (e.g. reload while on Logs); otherwise land on Accounts.
const initialView = location.hash.slice(1);
if (VIEW_NAMES.includes(initialView)) {
  routeView(initialView);
} else {
  loadAccounts();
}
