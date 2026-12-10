/* PeraPera web UI: account management, QR login, reading challenges, logs, and push settings.
   No framework; native fetch; icons use SVG path data from lucide.js. */

const ICONS = {
  "search": '<path d="m21 21-4.34-4.34" /><circle cx="11" cy="11" r="8" />',
  "gift": '<rect x="3" y="8" width="18" height="4" rx="1" /><path d="M12 8v13" /><path d="M19 12v7a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-7" /><path d="M7.5 8a2.5 2.5 0 0 1 0-5A4.8 8 0 0 1 12 8a4.8 8 0 0 1 4.5-5 2.5 2.5 0 0 1 0 5" />',
  "chevron-down": '<path d="m6 9 6 6 6-6" />',
  "refresh-cw": '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" /><path d="M21 3v5h-5" /><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" /><path d="M8 16H3v5" />',
  "book-open": '<path d="M12 5v16" /><path d="M20.001 19A2 2 0 0022 17V5a2 2 0 00-1.999-2L16 3.002A5 5 0 0012 5a5 5 0 00-4-2H4a2 2 0 00-2 2v12a2 2 0 001.999 2H8a5 5 0 014 2 5 5 0 014-2z" />',
  "circle-check": '<circle cx="12" cy="12" r="10" /><path d="m16 9-5.5 5.5L8 12" />',
  "settings-2": '<path d="M14 17H5" /><path d="M19 7h-9" /><circle cx="17" cy="17" r="3" /><circle cx="7" cy="7" r="3" />',
  "save": '<path d="M15.2 3a2 2 0 0 1 1.4.6l3.8 3.8a2 2 0 0 1 .6 1.4V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z" /><path d="M17 21v-7a1 1 0 0 0-1-1H8a1 1 0 0 0-1 1v7" /><path d="M7 3v4a1 1 0 0 0 1 1h7" />',
  "square": '<rect width="18" height="18" x="3" y="3" rx="2" />',
  "play": '<path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z" />',
  "trash": '<path d="M10 11v6" /><path d="M14 11v6" /><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6" /><path d="M3 6h18" /><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />',
  "sun": '<circle cx="12" cy="12" r="4" /><path d="M12 2v2" /><path d="M12 20v2" /><path d="m4.93 4.93 1.41 1.41" /><path d="m17.66 17.66 1.41 1.41" /><path d="M2 12h2" /><path d="M20 12h2" /><path d="m6.34 17.66-1.41 1.41" /><path d="m19.07 4.93-1.41 1.41" />',
  "scroll-text": '<path d="M15 12h-5" /><path d="M15 8h-5" /><path d="M19 17V5a2 2 0 0 0-2-2H4" /><path d="M8 21h12a2 2 0 0 0 2-2v-1a1 1 0 0 0-1-1H11a1 1 0 0 0-1 1v1a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v2a1 1 0 0 0 1 1h3" />',
  "user": '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2" /><circle cx="12" cy="7" r="4" />',
  "users-round": '<path d="M18 21a8 8 0 0 0-16 0" /><circle cx="10" cy="8" r="5" /><path d="M22 20c0-3.37-2-6.5-4-8a5 5 0 0 0-.45-8.3" />',
  "moon": '<path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401" />',
  "alert": '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 20h16a2 2 0 0 0 1.73-2" /><path d="M12 9v4" /><path d="M12 17h.01" />',
  "info": '<circle cx="12" cy="12" r="10" /><path d="M12 16v-4" /><path d="M12 8h.01" />',
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => document.querySelectorAll(sel);

function el(tag, cls = "", text = "") {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text !== "") node.textContent = text;
  return node;
}

function button(text, cls, onClick) {
  const b = el("button", cls, text);
  b.type = "button";
  b.addEventListener("click", onClick);
  return b;
}

async function checkAppVersion() {
  const badge = $("#app-version");
  const pop = $("#version-popover");
  const status = $("#version-status");
  if (!badge || !pop) return;

  if (!badge.dataset.bound) {
    badge.dataset.bound = "1";
    badge.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      const open = pop.classList.toggle("hidden") === false;
      badge.setAttribute("aria-expanded", String(open));
    });
    document.addEventListener("click", (e) => {
      if (!badge.contains(e.target) && !pop.contains(e.target)) {
        pop.classList.add("hidden");
        badge.setAttribute("aria-expanded", "false");
      }
    });
  }

  const render = (v) => {
    const current = `v${v.current_version || "未知"}`;
    badge.textContent = current;
    badge.title = v.has_update ? "发现新版本，点击查看" : "查看版本信息";
    badge.classList.toggle("has-update", !!v.has_update);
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
    render(await api("/api/version"));
  } catch (_) {
    render({ current_version: badge.textContent.replace(/^v/, ""), check_failed: true });
  }
}
setTimeout(checkAppVersion, 300);

/* ---------- Shared helpers ---------- */

function iconSvg(name) {
  const paths = ICONS[name];
  return paths
    ? `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${paths}</svg>`
    : "";
}

function renderIcons(root = document) {
  root.querySelectorAll("[data-icon]").forEach((node) => { node.innerHTML = iconSvg(node.dataset.icon); });
}

async function api(path, opts = {}) {
  const resp = await fetch(path, { headers: { "content-type": "application/json" }, ...opts });
  const data = await resp.json().catch(() => ({}));
  if (resp.status === 401) { window.location.assign("/login"); throw new Error("登录已过期，请重新登录"); }
  if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
  return data;
}

function fmtTime(unix) { return unix ? new Date(unix * 1000).toLocaleString("zh-CN", { hour12: false }) : "—"; }
function fmtDay(unix) { return unix ? new Date(unix * 1000).toLocaleDateString("zh-CN") : "—"; }
function fmtRemain(sec) {
  if (!sec || sec <= 0) return "—";
  const days = Math.floor(sec / 86400);
  return days >= 1 ? `约 ${days} 天` : "不足 1 天";
}
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function setBusy(btn, busy) {
  if (!btn) return;
  btn.disabled = busy;
  btn.classList.toggle("loading", busy);
}

function skeletonHTML(lines = 3) {
  return `<div class="skeleton-lines"><span class="sr-only" role="status">正在加载…</span>${'<div class="skeleton-line" aria-hidden="true"></div>'.repeat(lines)}</div>`;
}

function skeletonCardsHTML(count, height, cover = false) {
  return `<div class="skeleton-cards${cover ? " covers" : ""}"><span class="sr-only" role="status">正在加载…</span>${`<div class="skeleton-card" style="height:${height}px" aria-hidden="true"></div>`.repeat(count)}</div>`;
}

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

const freshData = new Map();
function isFresh(key, ttl) { const at = freshData.get(key); return at !== undefined && Date.now() - at < ttl; }
function markFresh(key) { freshData.set(key, Date.now()); }
function dropFresh(key) { freshData.delete(key); }

function syncOptions(sel, options, value) {
  const sig = options.map((o) => `${o.value}\t${o.text}`).join("\n");
  if (sel.dataset.sig === sig) {
    if (sel.value !== value) { sel.value = value; sel.ddSync?.(); }
    return;
  }
  sel.dataset.sig = sig;
  sel.textContent = "";
  const frag = document.createDocumentFragment();
  for (const o of options) {
    const opt = el("option", "", o.text);
    opt.value = o.value;
    frag.append(opt);
  }
  sel.append(frag);
  sel.value = value;
  sel.ddSync?.();
}

/* ---------- Current account ---------- */

const PICKED_KEY = "perapera-account";
let pickedAlias = null;
try { pickedAlias = localStorage.getItem(PICKED_KEY) || null; } catch (_) { pickedAlias = null; }

function setPickedAlias(vid) {
  pickedAlias = vid || null;
  try {
    if (pickedAlias) localStorage.setItem(PICKED_KEY, pickedAlias);
    else localStorage.removeItem(PICKED_KEY);
  } catch (_) {}
}

function resolvePicked(accounts, current) {
  const list = accounts || [];
  if (!list.length) return current || null;
  const vid = (pickedAlias && list.some((a) => a.vid === pickedAlias)) ? pickedAlias
    : (current && list.some((a) => a.vid === current)) ? current : list[0].vid;
  setPickedAlias(vid);
  return vid;
}

/* ---------- View switching ---------- */

let currentView = "accounts";
const viewScroll = {};
const VIEW_NAMES = ["accounts", "reading", "challenge", "logs", "settings"];

function setView(view) {
  if (currentView === view) return;
  viewScroll[currentView] = window.scrollY;
  currentView = view;
  if (location.hash !== "#" + view) location.hash = view;
  for (const name of VIEW_NAMES) $("#view-" + name).classList.toggle("hidden", view !== name);
  $$(".nav-item").forEach((node) => {
    const active = node.dataset.view === view;
    node.classList.toggle("active", active);
    if (active) node.setAttribute("aria-current", "page");
    else node.removeAttribute("aria-current");
  });
  window.scrollTo(0, viewScroll[view] || 0);
}

/* ---------- Custom dropdown (lazy menu + single global listener) ---------- */

const dropdownRegistry = [];

function enhanceSelect(sel) {
  if (sel.dataset.dd) return;
  sel.dataset.dd = "1";
  sel.setAttribute("aria-hidden", "true");
  sel.tabIndex = -1;
  const dd = el("div", "dd");
  sel.before(dd);
  dd.append(sel);
  const toggle = el("button", "dd-toggle");
  toggle.type = "button";
  toggle.setAttribute("aria-haspopup", "listbox");
  toggle.setAttribute("aria-expanded", "false");
  toggle.setAttribute("aria-controls", `${sel.id}-menu`);
  toggle.innerHTML = '<span class="dd-label"></span><span class="nav-icon" data-icon="chevron-down"></span>';
  const menu = el("div", "dd-menu");
  menu.id = `${sel.id}-menu`;
  menu.setAttribute("role", "listbox");
  dd.append(toggle, menu);
  renderIcons(toggle);

  let renderedSig = null;
  const optionsSig = () => [...sel.options].map((o) => `${o.value}\t${o.textContent}`).join("\n");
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
    const sig = optionsSig();
    if (sig === renderedSig) { sync(); return; }
    renderedSig = sig;
    menu.textContent = "";
    const frag = document.createDocumentFragment();
    for (const opt of sel.options) {
      const item = el("button", "dd-item", opt.textContent);
      item.type = "button";
      item.setAttribute("role", "option");
      item.id = `${sel.id}-option-${opt.value || opt.index}`;
      item.tabIndex = -1;
      item.dataset.value = opt.value;
      frag.append(item);
    }
    menu.append(frag);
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
    if (!dd.classList.contains("open")) return;
    dd.classList.remove("open");
    toggle.setAttribute("aria-expanded", "false");
  }

  menu.addEventListener("click", (e) => {
    const item = e.target.closest(".dd-item");
    if (!item) return;
    sel.value = item.dataset.value;
    sync();
    close();
    toggle.focus();
    sel.dispatchEvent(new Event("change"));
  });
  menu.addEventListener("keydown", (e) => {
    const item = e.target.closest(".dd-item");
    if (!item) return;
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
  toggle.addEventListener("click", () => (dd.classList.contains("open") ? close() : open()));
  toggle.addEventListener("keydown", (e) => {
    if (["Enter", " ", "ArrowDown"].includes(e.key)) { e.preventDefault(); open(); }
  });
  sel.addEventListener("change", sync);
  sel.ddSync = sync;
  dropdownRegistry.push({ dd, toggle, close });
  new MutationObserver(() => {
    renderedSig = null;
    sync();
    if (dd.classList.contains("open")) renderMenu();
  }).observe(sel, { childList: true });
  sync();
}

document.addEventListener("click", (e) => {
  for (const d of dropdownRegistry) if (!d.dd.contains(e.target)) d.close();
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape") return;
  for (const d of dropdownRegistry) {
    if (d.dd.classList.contains("open")) { d.close(); d.toggle.focus(); }
  }
});

const runatSel = $("#challenge-runat-input");
{
  const frag = document.createDocumentFragment();
  for (let h = 0; h < 24; h++) {
    for (const m of [0, 30]) {
      const t = `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
      const opt = el("option", "", t);
      opt.value = t;
      frag.append(opt);
    }
  }
  runatSel.append(frag);
  runatSel.value = "03:00";
}
$$("select.select").forEach(enhanceSelect);

function routeView(view) {
  setView(view);
  if (view === "accounts") loadAccounts();
  if (view === "reading") openReading();
  if (view === "challenge") openChallenge();
  if (view === "logs") openLogs();
  if (view === "settings") loadPushChannels();
}

$$(".nav-item").forEach((node) => {
  node.addEventListener("click", (e) => { e.preventDefault(); routeView(node.dataset.view); });
});
window.addEventListener("hashchange", () => {
  const view = location.hash.slice(1);
  if (VIEW_NAMES.includes(view) && view !== currentView) routeView(view);
});

/* ---------- Theme switching ---------- */

$("#theme-toggle").addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("perapera-theme", next);
  syncThemeUI();
});

function syncThemeUI() {
  const dark = document.documentElement.dataset.theme === "dark";
  $("#theme-label").textContent = dark ? "浅色" : "深色";
  $("#theme-toggle [data-icon]").dataset.icon = dark ? "sun" : "moon";
  renderIcons($("#theme-toggle"));
  const color = dark ? "#121212" : "#f4f3ee";
  $$('meta[name="theme-color"]').forEach((m) => (m.content = color));
}
syncThemeUI();

/* ---------- Toast ---------- */

let toastTimer = null;
function toast(msg, type = "info") {
  const box = $("#toast");
  box.textContent = "";
  const icon = el("span", "nav-icon");
  icon.dataset.icon = type === "error" ? "alert" : type === "ok" ? "circle-check" : "info";
  box.append(icon, el("span", "", msg));
  renderIcons(box);
  box.classList.remove("hidden", "ok", "error");
  box.classList.add(type);
  try { box.showPopover(); } catch {}
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    box.classList.add("hidden");
    try { box.hidePopover(); } catch {}
  }, type === "error" ? 4200 : 3200);
}

/* ---------- Account list ---------- */

let allAccounts = [];
let listRequest = 0;
let accountsSig = "";

async function ensureAccounts() {
  if (allAccounts.length) return allAccounts;
  try {
    const list = await api("/api/accounts");
    allAccounts = list;
    markFresh("accounts");
    return list;
  } catch (_) {
    return [];
  }
}

async function loadAccounts(force = false) {
  if (!force && isFresh("accounts", 15000)) {
    renderAccounts();
    return;
  }
  const request = ++listRequest;
  try {
    const list = await api("/api/accounts");
    if (request !== listRequest) return;
    allAccounts = list;
    markFresh("accounts");
    renderAccounts();
  } catch (err) {
    if (request !== listRequest) return;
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

function displayName(a) { return a.remark || a.name || a.vid; }

function renderAccounts() {
  const query = $("#account-search").value.trim().toLocaleLowerCase();
  const accounts = allAccounts.filter((a) =>
    `${a.remark || ""} ${a.name || ""} ${a.vid}`.toLocaleLowerCase().includes(query)
  );
  $("#account-count").textContent = accounts.length;
  $("#account-count-label").textContent = query ? "搜索结果" : "全部账号";
  $("#empty").classList.toggle("hidden", accounts.length > 0);
  $("#empty-title").textContent = !accounts.length && query ? `没有找到「${query}」` : "从连接第一个账号开始";
  $("#empty-desc").textContent = !accounts.length && query ? "换个关键词试试" : "扫码即可把阅读账号添加到这里。";

  const sig = query + "\n" + accounts.map((a) =>
    [a.vid, a.remark || "", a.name || "", a.avatar || "", a.has_access_token ? 1 : 0, a.rotated_at || "",
      a.vid === pickedAlias ? 1 : 0].join("\t")
  ).join("\n");
  if (sig === accountsSig) return;
  accountsSig = sig;
  reconcileAccountRows(accounts);
}

function accountRowSig(a) {
  return [a.vid, a.name || "", a.avatar || "", a.has_access_token ? 1 : 0, a.rotated_at || "",
    a.vid === pickedAlias ? 1 : 0].join("\t");
}

function reconcileAccountRows(accounts) {
  const list = $("#account-list");
  const rows = new Map();
  for (const row of [...list.children]) rows.set(row.dataset.vid, row);
  const existingAll = new Set(allAccounts.map((a) => a.vid));
  const wanted = new Set(accounts.map((a) => a.vid));
  for (const [vid, row] of rows) {
    if (!existingAll.has(vid)) {
      // Remove rows for deleted accounts so zombie DOM nodes / avatars never leak.
      row.remove();
      rows.delete(vid);
    } else {
      row.hidden = !wanted.has(vid);
    }
  }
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
      if (cursor === old) cursor = fresh;
    } else {
      const input = row.querySelector(".account-name");
      const want = displayName(a);
      if (input && document.activeElement !== input && input.value !== want) input.value = want;
    }
    rows.set(a.vid, row);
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
  const row = el("div", "account-row");
  row.dataset.vid = a.vid;
  row.dataset.sig = accountRowSig(a);

  const avatar = el("div", "avatar");
  if (a.avatar) {
    const img = el("img");
    img.src = a.avatar;
    img.alt = "";
    img.loading = "lazy";
    avatar.append(img);
  } else {
    avatar.textContent = Array.from(displayName(a))[0] || "读";
  }

  const info = el("div", "account-info");
  const name = el("input", "account-name");
  name.value = displayName(a);
  name.placeholder = "点击设置备注";
  name.setAttribute("aria-label", `账号 ${displayName(a)} 的备注`);
  name.maxLength = 100;
  name.title = "点击修改备注";
  name.addEventListener("keydown", (e) => {
    if (e.key === "Enter") name.blur();
    if (e.key === "Escape") { name.value = displayName(a); name.blur(); }
  });
  name.addEventListener("change", async () => {
    try {
      await api(`/api/accounts/${encodeURIComponent(a.vid)}/remark`, {
        method: "PUT", body: JSON.stringify({ remark: name.value.trim() }),
      });
      a.remark = name.value.trim();
      toast("备注已保存", "ok");
    } catch (err) {
      name.value = displayName(a);
      toast(`保存失败：${err.message}`, "error");
    }
  });
  info.append(name, el("div", "account-sub", `ID ${a.vid}`));

  const cred = el("div", "account-meta");
  const badge = el("span", "badge " + (a.has_access_token ? "ok" : "missing"), a.has_access_token ? "凭据有效" : "待刷新");
  badge.title = "表示本地是否保存凭据，不代表实时登录状态";
  cred.append(badge, el("span", "account-time", fmtTime(a.rotated_at)));
  if (a.vid === pickedAlias) {
    const cur = el("span", "badge current", "当前账号");
    cur.title = "「我的阅读」与「阅读挑战」默认跟着这个账号";
    cred.append(cur);
  }

  const ops = el("div", "ops");
  const detailBtn = button("详情", "btn", () => { setPickedAlias(a.vid); renderAccounts(); showDetails(a); });
  detailBtn.setAttribute("aria-label", `查看账号 ${displayName(a)} 详情`);
  const refreshBtn = button("刷新", "btn", async () => {
    setBusy(refreshBtn, true);
    try {
      await api(`/api/accounts/${encodeURIComponent(a.vid)}/refresh`, { method: "POST" });
      toast(`已刷新 ${displayName(a)}`, "ok");
      await loadAccounts(true);
    } catch (err) {
      toast(`刷新失败：${err.message}`, "error");
    } finally {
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
      if (pickedAlias === a.vid) setPickedAlias(null);
      dropFresh(challengeCacheKey(a.vid));
      dropFresh(officialCacheKey(a.vid));
      dropFresh(weeklyCacheKey(a.vid));
      await loadAccounts(true);
    } catch (err) {
      toast(`删除失败：${err.message}`, "error");
    }
  });
  delBtn.setAttribute("aria-label", `删除账号 ${displayName(a)}`);
  ops.append(detailBtn, refreshBtn, delBtn);

  row.append(avatar, info, cred, ops);
  return row;
}

$("#account-search").addEventListener("input", renderAccounts);

/* ---------- QR login ---------- */

let loginId = null;
let loginPollTimer = null;
let loginGeneration = 0;
let loginCloseTimer = null;

function stopLoginPolling() {
  if (loginPollTimer) { clearInterval(loginPollTimer); loginPollTimer = null; }
}

function cancelLoginById(id) {
  if (id) fetch(`/api/login/${encodeURIComponent(id)}`, { method: "DELETE" }).catch(() => {});
}

function cancelLoginSession() {
  if (!loginId) return;
  cancelLoginById(loginId);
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
  const node = $("#login-status");
  const label = status in loginStatusText ? loginStatusText[status] : status;
  const duplicated = !errMsg || errMsg === label || label.includes(errMsg) || errMsg.includes(label);
  node.textContent = duplicated ? label : `${label}:${errMsg}`;
  node.className = "status" + (status === "success" ? " ok" : ["expired", "declined", "error", "canceled"].includes(status) ? " err" : "");
}

function resetLoginUI() {
  // Bump generation so any in-flight POST /api/login that resolves after close cancels itself instead of polling.
  loginGeneration++;
  stopLoginPolling();
  cancelLoginSession();
  $("#qr-area").classList.add("hidden");
  $("#login-status").textContent = "";
  $("#login-status").className = "status";
  $("#login-start").disabled = false;
}

function setStartBtnText(text) { $("#login-start-text").textContent = text; }

async function startLogin() {
  const generation = ++loginGeneration;
  stopLoginPolling();
  cancelLoginSession();
  $("#login-start").disabled = true;
  setStartBtnText("正在生成二维码…");
  try {
    const data = await api("/api/login", { method: "POST", body: "{}" });
    if (generation !== loginGeneration) {
      cancelLoginById(data.id);
      return;
    }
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
  try { data = await api(`/api/login/${loginId}`); } catch { return; }
  if (generation !== loginGeneration) return;
  setLoginStatus(data.status, data.error);
  if (data.status === "success") {
    stopLoginPolling();
    loginId = null;
    toast(`账号「${data.account.vid}」登录成功`, "ok");
    loginCloseTimer = setTimeout(() => $("#login-dialog").close(), 900);
  } else if (["expired", "declined", "canceled", "error"].includes(data.status)) {
    stopLoginPolling();
    $("#login-start").disabled = false;
    setStartBtnText("重新生成二维码");
  }
}

function openLogin() {
  if (loginCloseTimer) { clearTimeout(loginCloseTimer); loginCloseTimer = null; }
  resetLoginUI();
  $("#login-dialog").showModal();
  startLogin();
}

$("#add-btn").addEventListener("click", openLogin);
$("#login-start").addEventListener("click", startLogin);
$("#login-close").addEventListener("click", () => $("#login-dialog").close());
$("#login-dialog").addEventListener("close", () => { resetLoginUI(); loadAccounts(true); });

/* ---------- Account details ---------- */

let detailAccount = null;
let detailRequest = 0;

async function showDetails(account, force = false) {
  if (!account) return;
  const generation = ++detailRequest;
  detailAccount = account;
  $("#detail-title").textContent = displayName(account);
  $("#detail-content").innerHTML = force ? '<p class="empty">正在更新…</p>' : skeletonHTML(4);
  if (!$("#detail-dialog").open) $("#detail-dialog").showModal();
  setBusy($("#detail-reload"), true);
  try {
    const data = await api(`/api/accounts/${encodeURIComponent(account.vid)}/details`, {
      method: force ? "POST" : "GET",
    });
    if (generation !== detailRequest) return;
    if (force) {
      dropFresh(challengeCacheKey(account.vid));
      dropFresh(weeklyCacheKey(account.vid));
    }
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
    root.append(el("p", "detail-warn", `部分数据未能获取（${failed.map(([k]) => detailSectionNames[k] || k).join("、")})，可点击「刷新数据」重试。`));
  }
  const user = nested(d.user, "user");
  if (user) root.append(detailSection("用户信息", userCard(user)));
  if (d.card) root.append(detailSection("会员卡", memberCardBlock(d.card)));
  const books = Array.isArray(d.books) ? d.books : [];
  root.append(detailSection(`书架（${books.length} 本）`, shelfGrid(books)));
}

function detailSection(title, content) {
  const sec = el("section", "detail-section");
  sec.append(el("h3", "", title), content);
  return sec;
}

function nested(obj, ...keys) {
  if (!obj || typeof obj !== "object") return null;
  for (const k of keys) if (obj[k] && typeof obj[k] === "object" && !Array.isArray(obj[k])) return obj[k];
  return obj;
}

function kvListEl(entries) {
  const wrap = el("div", "kv-list");
  for (const [k, v, cls] of entries) {
    const row = el("div", "kv-row");
    row.append(el("span", "kv-key", k), el("span", "kv-val" + (cls ? " " + cls : ""), v));
    wrap.append(row);
  }
  return wrap;
}

function userCard(u) {
  const wrap = el("div", "user-head");
  if (u.avatar) {
    const img = el("img", "user-avatar");
    img.src = u.avatar;
    img.alt = "头像";
    wrap.append(img);
  }
  const info = el("div");
  info.append(
    el("div", "user-name", (u.name || u.nickname || "用户").trim()),
    el("div", "user-vid", `用户 ID:${u.userVid || u.vid || "—"}`),
  );
  wrap.append(info);
  return wrap;
}

function memberCardBlock(c) {
  return kvListEl([
    ["起始日期", fmtDay(c.startTime)],
    ["到期时间", fmtDay(c.expiredTime)],
    ["当前状态", c.expired ? "已过期" : "有效中", c.expired ? "off" : "on"],
    ["剩余时长", c.expired ? "—" : fmtRemain(c.remainTime)],
  ]);
}

function shelfGrid(books) {
  const wrap = el("div", "shelf-grid");
  if (!books.length) { wrap.innerHTML = '<p class="empty">书架暂无书籍</p>'; return wrap; }
  const frag = document.createDocumentFragment();
  for (const b of books) {
    const item = el("div", "shelf-item");
    if (b.cover) {
      const img = el("img");
      img.loading = "lazy";
      img.src = b.cover;
      img.alt = "";
      item.append(img);
    }
    const title = el("div", "shelf-title", b.title || b.bookId);
    title.title = b.title || b.bookId || "";
    item.append(title, el("div", "shelf-author", b.author || ""));
    frag.append(item);
  }
  wrap.append(frag);
  return wrap;
}

$("#detail-close").addEventListener("click", () => $("#detail-dialog").close());
$("#detail-reload").addEventListener("click", () => showDetails(detailAccount, true));

/* ---------- Reading challenge ---------- */

let challengeAlias = null;
let challengeRenderedFor = null;
let officialRenderedFor = null;
let officialSig = "";
let challengeBooks = [];
const challengePicked = new Set();
let challengeRunning = false;
let challengeRunTimer = null;

function challengeCacheKey(vid) { return `challenge:${vid}`; }
function officialCacheKey(vid) { return `official:${vid}`; }
function weeklyCacheKey(vid) { return `weekly:${vid}`; }

function bindAccountToggle(input, getVid, path, cacheKeyFn, onMsg, offMsg) {
  if (!input) return;
  input.addEventListener("change", async () => {
    const enabled = input.checked;
    const vid = getVid();
    if (!vid) { input.checked = !enabled; return; }
    try {
      await api(`/api/accounts/${encodeURIComponent(vid)}${path}`, {
        method: "POST", body: JSON.stringify({ enabled }),
      });
      if (cacheKeyFn) dropFresh(cacheKeyFn(vid));
      toast(enabled ? onMsg : offMsg, "ok");
    } catch (err) {
      if (getVid() === vid) input.checked = !enabled;
      toast(`保存失败：${err.message}`, "error");
    }
  });
}

async function openChallenge() {
  setView("challenge");
  const accounts = await ensureAccounts();
  if (!accounts.length) {
    $("#challenge-panel").classList.add("hidden");
    $("#official-challenge-wrap").hidden = true;
    $("#challenge-empty").classList.remove("hidden");
    $("#challenge-banner").classList.add("hidden");
    challengeAlias = challengeRenderedFor = officialRenderedFor = null;
    return;
  }
  $("#challenge-panel").classList.remove("hidden");
  $("#challenge-empty").classList.add("hidden");
  $("#challenge-banner").classList.remove("hidden");
  challengeAlias = resolvePicked(accounts, challengeAlias);
  if (officialRenderedFor !== challengeAlias) $("#official-challenge-wrap").hidden = true;
  syncOptions($("#challenge-account"), accounts.map((a) => ({ value: a.vid, text: displayName(a) })), challengeAlias);
  await loadChallenge();
}

async function loadChallenge() {
  if (!challengeAlias) return;
  const vid = challengeAlias;
  const firstLoad = challengeRenderedFor !== vid;
  if (firstLoad) {
    challengeBooksSig = "";
    $("#challenge-books").innerHTML = skeletonCardsHTML(18, 190, true);
    setChallengePanelEnabled(false);
  } else if (isFresh(challengeCacheKey(vid), 30000)) {
    // Re-attach progress polling if a reading session was running when we navigated away.
    if (challengeRunning && !challengeRunTimer) startChallengePolling(vid);
    loadOfficialChallenge();
    return;
  }
  try {
    const d = await api(`/api/accounts/${encodeURIComponent(vid)}/details`);
    if (vid !== challengeAlias) return;
    challengeRenderedFor = vid;
    renderChallenge(d);
    markFresh(challengeCacheKey(vid));
  } catch (err) {
    if (vid !== challengeAlias) return;
    if (challengeRenderedFor !== vid) {
      $("#challenge-books").innerHTML = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
    } else {
      toast(`书架刷新失败：${err.message}`, "error");
    }
  }
  loadOfficialChallenge();
}

function setChallengePanelEnabled(enabled) {
  for (const id of ["challenge-enabled", "challenge-runat-input", "challenge-minutes-input", "challenge-skip-if-read", "challenge-save", "challenge-run"]) {
    const node = $("#" + id);
    if (node) node.disabled = !enabled;
  }
}

/* ---------- Official challenge progress ---------- */

async function loadOfficialChallenge() {
  const vid = challengeAlias;
  if (!vid) return;
  const wrap = $("#official-challenge-wrap");
  if (officialRenderedFor !== vid) {
    officialSig = "";
    wrap.hidden = true;
    wrap.textContent = "";
  } else if (isFresh(officialCacheKey(vid), 30000)) {
    return;
  }
  try {
    const [d, h] = await Promise.all([
      api(`/api/accounts/${encodeURIComponent(vid)}/challenge`),
      api(`/api/accounts/${encodeURIComponent(vid)}/challenge/history`).catch(() => null),
    ]);
    if (vid !== challengeAlias) return;
    officialRenderedFor = vid;
    renderOfficialChallenge(((d.challenge || {}).challengeList || []), !!d.auto_join, h);
    markFresh(officialCacheKey(vid));
  } catch (err) {
    console.warn("官方挑战进度加载失败:", err.message);
  }
}

function renderOfficialChallenge(challengeList, autoJoin = false, historyData) {
  const wrap = $("#official-challenge-wrap");
  const active = challengeList.filter((c) => c.id && c.status);
  if (!active.length) { officialSig = ""; wrap.hidden = true; return; }
  const pastRows = (historyData && historyData.history && historyData.history.challenges) || [];
  const ordered = [...active].sort((a, b) => ((b.challenge || {}).challengeDay || 0) - ((a.challenge || {}).challengeDay || 0));
  const officialKey = JSON.stringify([
    ordered.map((c) => [
      c.id || "", c.status || 0, c.readDays || 0, (c.readDateList || []).length, c.readTime || 0,
      c.remainDays ?? 0, c.startTime || 0, c.endTime || 0, c.challenge || {},
      c.baseMedalPicUrl || "", c.challengingCnt || 0, c.succCnt || 0,
    ]),
    autoJoin,
    pastRows.map((h) => [h.startTime || 0, h.endTime || 0, h.challengeDay || 0, h.status || 0]),
  ]);
  if (officialKey === officialSig && wrap.childElementCount && !wrap.hidden) return;
  officialSig = officialKey;

  const pastRowHtml = (h) => `<p>${fmtDay(h.startTime)} — ${fmtDay(h.endTime)} · ${escapeHtml(h.challengeDay)} 天 · <b class="${h.status === 2 ? "ok" : "dim"}">${h.status === 2 ? "挑战成功" : "未完成"}</b></p>`;
  const historyRow = pastRows.length
    ? `<div class="challenge-history"><span>挑战记录</span><div>
          <div class="challenge-history-latest">${pastRowHtml(pastRows[0])}${pastRows.length > 1 ? `<button type="button" class="challenge-history-toggle" aria-expanded="false">展开全部 ${pastRows.length} 条</button>` : ""}</div>
          ${pastRows.length > 1 ? `<div class="challenge-history-more" hidden>${pastRows.slice(1).map(pastRowHtml).join("")}</div>` : ""}
        </div></div>`
    : "";
  const autoRow = `<label class="challenge-auto-row"><span class="switch"><input type="checkbox" id="challenge-auto-join"${autoJoin ? " checked" : ""}><i></i></span><span>挑战结束后自动参与下一期（免费 21 天挑战，勋章与奖励由官方自动发放）</span></label>`;
  const statusText = (c) => (c.status === 1 ? "进行中" : c.status === 2 ? "已完成" : "已结束");
  const sharedIndex = Math.max(0, ordered.findIndex((c) => c.id === "ChallengeLongTermFree"));
  const badge = ordered.some((c) => c.status === 1) ? "进行中" : statusText(ordered[0]);

  wrap.textContent = "";
  const panel = el("div", "panel official-challenge-panel");
  const R = 52;
  const circ = (2 * Math.PI * R).toFixed(1);
  const ring = (pct, value, unit, label, target) => `
    <div class="challenge-metric">
      <div class="challenge-ring" role="img" aria-label="${escapeHtml(label + " " + value + " " + unit + "，目标 " + target + " " + unit + "，完成 " + Math.round(pct) + "%")}">
        <svg viewBox="0 0 120 120" aria-hidden="true">
          <circle class="ring-track" cx="60" cy="60" r="${R}"></circle>
          <circle class="ring-fill" cx="60" cy="60" r="${R}" stroke-dasharray="${circ}"
            stroke-dashoffset="${(circ * (1 - pct / 100)).toFixed(1)}"${pct <= 0 ? ' style="opacity:0"' : ""}></circle>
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
    const remainDays = c.remainDays ?? (c.endTime ? Math.max(0, Math.ceil((c.endTime - now) / 86400)) : 0);
    const targetHours = Number(((ch.targetTime || 0) / 3600).toFixed(1));
    return `
    <div class="challenge-section">
      <div class="challenge-section-grid">
        <div class="challenge-rings">
          ${ring(dayPct, signedDays, "天", "累计打卡", ch.targetDay)}
          ${ring(timePct, ((c.readTime || 0) / 3600).toFixed(1), "小时", "阅读时长", targetHours)}
        </div>
        <div class="challenge-info">
          <div class="challenge-period">
            <span>挑战周期</span>
            <div><b>${escapeHtml(ch.challengeDay)} 天<span class="challenge-remaining">剩余 ${escapeHtml(remainDays)} 天</span></b>
              <p>${fmtDay(c.startTime)} — ${fmtDay(c.endTime)}</p></div>
          </div>
          <div><span>达标条件</span><b>累计阅读 ${escapeHtml(fmtDuration(ch.targetTime))} · 打卡 ${escapeHtml(ch.targetDay)} 天</b></div>
          ${c.baseMedalPicUrl ? `<div><span>挑战勋章</span><b class="challenge-medal"><img src="${escapeHtml(c.baseMedalPicUrl)}" alt="挑战勋章" loading="lazy"><small>${c.status === 2 ? "已获得" : "完成挑战自动发放"}</small></b></div>` : ""}
          <div><span>报名费用</span><b>${ch.price ? `¥${(ch.price / 100).toFixed(0)}<small>报名即得体验卡 ${escapeHtml(ch.initRewardCard)} 天</small>` : "免费"}</b></div>
          ${(ch.reachRewardCard || ch.reachRewardCoin) ? `<div><span>达标奖励</span><b>体验卡 ${escapeHtml(ch.reachRewardCard || 0)} 天 或 书币 ${escapeHtml(ch.reachRewardCoin || 0)} 个</b></div>` : ""}
          <div><span>全站数据</span><b>${escapeHtml(c.challengingCnt ?? 0)} 人参赛 · ${escapeHtml(c.succCnt ?? 0)} 人成功</b></div>
        </div>
      </div>${shared}
    </div>`;
  };
  panel.innerHTML = `<div class="panel-bar"><span class="panel-title">官方挑战赛进度</span><span class="award-badge">${badge}</span></div><div class="official-challenge-body">${ordered.map((c, i) => sectionHtml(c, i === sharedIndex ? `${historyRow}${autoRow}` : "")).join("")}</div>`;
  wrap.append(panel);
  wrap.hidden = false;

  const toggle = wrap.querySelector(".challenge-history-toggle");
  if (toggle) {
    toggle.addEventListener("click", () => {
      const more = wrap.querySelector(".challenge-history-more");
      const open = more.hasAttribute("hidden");
      if (open) more.removeAttribute("hidden"); else more.setAttribute("hidden", "");
      toggle.setAttribute("aria-expanded", String(open));
      toggle.textContent = open ? "收起" : `展开全部 ${pastRows.length} 条`;
    });
  }
  bindAccountToggle($("#challenge-auto-join"), () => challengeAlias, "/challenge/auto-join", officialCacheKey, "已开启：挑战结束后自动参与下一期", "已关闭自动参与");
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
    const opt = el("option", "", runatValue);
    opt.value = runatValue;
    runatInput.append(opt);
  }
  if (runatInput.value !== runatValue) {
    runatInput.value = runatValue;
    runatInput.dispatchEvent(new Event("change"));
  }
  $("#challenge-minutes-input").value = cfg.minutes || 30;
  $("#challenge-skip-if-read").checked = cfg.skip_if_read !== false;
  updateChallengeButtons(!!d.running);
  if (d.running) startChallengePolling(challengeAlias);
  else stopChallengePolling();
  $("#challenge-laststatus").textContent = cfg.last_status
    ? `上次执行（${cfg.last_run_date || "—"}):${cfg.last_status}` : "尚未执行过";
  setChallengePanelEnabled(true);

  const grid = $("#challenge-books");
  const bookSig = [
    savedIds.join(","),
    challengeBooks.map((b) => [b.bookId, b.cover || "", b.title || "", b.author || b.authorName || ""].join("\t")).join("\n"),
  ].join("\n");
  if (bookSig === challengeBooksSig && grid.childElementCount && !grid.querySelector(".skeleton-cards")) return;
  challengeBooksSig = bookSig;
  challengePicked.clear();
  for (const id of savedIds) challengePicked.add(id);
  grid.textContent = "";
  if (!challengeBooks.length) {
    grid.innerHTML = '<p class="empty">书架缓存为空，可在详情页刷新数据；不影响「从书架随机阅读」。</p>';
    return;
  }
  const frag = document.createDocumentFragment();
  for (const b of challengeBooks) {
    const card = el("div", "book-card" + (challengePicked.has(b.bookId) ? " selected" : ""));
    card.dataset.bookId = b.bookId;
    card.title = b.title || b.bookId || "";
    if (b.cover) {
      const img = el("img");
      img.loading = "lazy";
      img.src = b.cover;
      img.alt = "";
      card.append(img);
    } else {
      card.append(el("div", "book-card-placeholder", "▤"));
    }
    const meta = el("div", "book-meta");
    const bookTitle = b.title || "未命名书籍";
    const bookAuthor = b.author || b.authorName || "未知作者";
    meta.innerHTML = `<div class="book-title" title="${escapeHtml(bookTitle)}">${escapeHtml(bookTitle)}</div><div class="book-author">${escapeHtml(bookAuthor)}</div>`;
    card.append(meta, el("span", "check", "✓"));
    frag.append(card);
  }
  grid.append(frag);
}

$("#challenge-books").addEventListener("click", (e) => {
  const card = e.target.closest(".book-card");
  if (!card) return;
  const id = card.dataset.bookId;
  if (challengePicked.has(id)) { challengePicked.delete(id); card.classList.remove("selected"); }
  else { challengePicked.add(id); card.classList.add("selected"); }
});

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
  accountsSig = "";
  stopChallengePolling();
  loadChallenge();
});

$("#challenge-save").addEventListener("click", async () => {
  const vid = challengeAlias;
  if (!vid) return;
  const btn = $("#challenge-save");
  const enabled = $("#challenge-enabled").checked;
  const skipIfRead = $("#challenge-skip-if-read").checked;
  const minutes = Number($("#challenge-minutes-input").value) || 30;
  const runAt = $("#challenge-runat-input").value || "03:00";
  setBusy(btn, true);
  try {
    await api(`/api/accounts/${encodeURIComponent(vid)}/reading`, {
      method: "POST",
      body: JSON.stringify({ enabled, book_ids: Array.from(challengePicked), minutes, run_at: runAt, skip_if_read: skipIfRead }),
    });
    dropFresh(challengeCacheKey(vid));
    if (vid === challengeAlias) {
      $("#challenge-state").textContent = enabled ? "已开启" : "未开启";
      $("#challenge-banner").classList.toggle("on", enabled);
      $("#challenge-banner").classList.toggle("off", !enabled);
      $("#challenge-runat").textContent = runAt;
      $("#challenge-minutes").textContent = `${minutes} 分钟`;
    }
    toast(enabled ? (skipIfRead ? "已保存，到点检查当日阅读，未读时自动补读" : "已保存，到点自动参与阅读挑战") : "配置已保存（未开启）", "ok");
  } catch (err) {
    toast(`保存失败：${err.message}`, "error");
  } finally {
    setBusy(btn, false);
  }
});

async function runChallengeNow() {
  const vid = challengeAlias;
  if (!vid) return;
  const btn = $("#challenge-run");
  setBusy(btn, true);
  try {
    const data = await api(`/api/accounts/${encodeURIComponent(vid)}/reading/run`, { method: "POST" });
    dropFresh(challengeCacheKey(vid));
    toast(data.resumed ? "继续上次未完成的阅读" : "阅读会话已启动，每 30 秒记 0.5 分钟", "ok");
    if (vid === challengeAlias) {
      updateChallengeButtons(true);
      startChallengePolling(vid);
    }
  } catch (err) {
    toast(`启动失败：${err.message}`, "error");
  } finally {
    setBusy(btn, false);
  }
}

function stopChallengePolling() {
  if (challengeRunTimer) { clearInterval(challengeRunTimer); challengeRunTimer = null; }
}

function startChallengePolling(vid) {
  stopChallengePolling();
  challengeRunTimer = setInterval(async () => {
    if (vid !== challengeAlias || currentView !== "challenge") { stopChallengePolling(); return; }
    if (document.hidden) return;
    try {
      const cfg = await api(`/api/accounts/${encodeURIComponent(vid)}/reading`);
      if (vid !== challengeAlias) return;
      updateChallengeButtons(!!cfg.running);
      $("#challenge-laststatus").textContent = cfg.last_status || (cfg.running ? "阅读中…" : "已结束");
      if (!cfg.running) { dropFresh(challengeCacheKey(vid)); stopChallengePolling(); }
    } catch {}
  }, 5000);
}

async function stopChallenge() {
  const vid = challengeAlias;
  if (!vid) return;
  const okStop = await confirmAction({
    title: "停止阅读",
    message: "确定停止本次阅读会话？已上报的时长会保留，当日不再重跑。",
    confirmText: "停止",
  });
  if (!okStop) return;
  try {
    await api(`/api/accounts/${encodeURIComponent(vid)}/reading/stop`, { method: "POST" });
    dropFresh(challengeCacheKey(vid));
    if (vid === challengeAlias) $("#challenge-laststatus").textContent = "正在停止…";
  } catch (err) {
    toast(`停止失败：${err.message}`, "error");
  }
}

$("#challenge-run").addEventListener("click", () => (challengeRunning ? stopChallenge() : runChallengeNow()));

/* ---------- My Reading (weekly rewards) ---------- */

let readingAlias = null;
let readingData = null;
let readingCard = null;
let readingPrefs = {};
let weeklyRequest = 0;
let weeklyRenderedFor = null;
let weeklySig = "";

async function openReading() {
  setView("reading");
  const accounts = await ensureAccounts();
  if (!accounts.length) {
    $("#reading-empty").classList.remove("hidden");
    $$("#view-reading .panel, #reading-stats").forEach((node) => node.classList.add("hidden"));
    readingAlias = weeklyRenderedFor = null;
    return;
  }
  $("#reading-empty").classList.add("hidden");
  $$("#view-reading .panel, #reading-stats").forEach((node) => node.classList.remove("hidden"));
  readingAlias = resolvePicked(accounts, readingAlias);
  syncOptions($("#reading-account"), accounts.map((a) => ({ value: a.vid, text: displayName(a) })), readingAlias);
  await loadWeekly();
}

function resetWeeklyUI() {
  readingData = readingCard = null;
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
      const msg = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
      $("#reading-time-awards").innerHTML = msg;
      $("#reading-day-awards").innerHTML = msg;
    } else {
      toast(`刷新失败：${err.message}`, "error");
    }
  }
}

async function loadBalance(vid, request, firstLoad) {
  try {
    const b = await api(`/api/accounts/${encodeURIComponent(vid)}/balance`);
    if (request !== weeklyRequest) return;
    $("#reading-stat-coin").textContent = `${b.balance ?? 0} 个`;
    $("#reading-stat-coin-sub").textContent = `含赠币 ${b.gift_balance ?? 0} 个`;
  } catch {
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

function parseLevelGoal(desc) {
  const sec = desc && desc.match(/读 (\d+) 分钟/);
  if (sec) return { seconds: Number(sec[1]) * 60 };
  const hour = desc && desc.match(/读 (\d+) 小时/);
  if (hour) return { seconds: Number(hour[1]) * 3600 };
  const day = desc && desc.match(/读 (\d+) 天/);
  if (day) return { days: Number(day[1]) };
  return {};
}

function choiceLabel(choiceType, num) {
  return choiceType === 1 ? `体验卡 ${num} 天` : `书币 ${num} 个`;
}

function choicesDesc(a) {
  const choices = a.awardChoices || [];
  if (choices.length) return "可得 " + choices.map((c) => choiceLabel(c.choiceType, c.awardNum)).join(" 或 ");
  return String(a.awardChoicesDesc || "").replaceAll("无限卡", "体验卡");
}

function weeklyCard(a, weekly, prefs) {
  const goal = parseLevelGoal(a.awardLevelDesc);
  const claimed = a.awardStatus === 2;
  const claimable = a.awardStatus === 1;
  const prefChoice = Number(prefs[a.awardLevelId]) || 0;

  const card = el("div", "reward-card");
  const top = el("div", "reward-top");
  top.innerHTML = `<span class="reward-title">${escapeHtml(a.awardLevelDesc || "阅读奖励")}</span>`;
  top.append(el("span", "award-badge", a.awardStatusDesc || (claimed ? "已领取" : claimable ? "可领取" : "未达成")));
  card.append(top, el("div", "reward-desc", choicesDesc(a)));

  if (goal.seconds || goal.days) {
    const done = goal.seconds ? weekly.readingTime : weekly.readingDay;
    const need = goal.seconds || goal.days;
    const pct = Math.min(100, Math.round((done / need) * 100));
    let label = goal.seconds ? `${Math.floor(done / 60)} / ${need / 60} 分钟` : `${done} / ${need} 天`;
    if (goal.seconds && need >= 3600) label = `${Math.round((done / 3600) * 10) / 10} / ${need / 3600} 小时`;
    const row = el("div", "reward-progress-row");
    row.innerHTML = `<div class="reward-progress"><i style="transform:scaleX(${(pct / 100).toFixed(4)})"></i></div>`;
    row.append(el("span", "reward-progress-label", label));
    card.append(row);
  }

  const actions = el("div", "reward-actions");
  for (const c of a.awardChoices || []) {
    const label = choiceLabel(c.choiceType, c.awardNum);
    const btn = button(label, "reward-btn", () => saveRewardChoice(a, c, btn));
    btn.title = `设为每周自动领取：${label}`;
    if (claimable) {
      btn.classList.add("claimable");
    } else {
      btn.classList.add(prefChoice === c.choiceType ? "selected" : "plain");
      if (claimed && a.awardChooseType === c.choiceType) {
        btn.classList.add("claimed");
        btn.textContent = `✓ ${label}`;
      }
    }
    actions.append(btn);
  }
  card.append(actions);
  return card;
}

function renderWeekBars(root, readDays) {
  const labels = ["一", "二", "三", "四", "五", "六", "日"];
  const days = readDays.slice(-labels.length);
  const signature = days.join(",");
  if (root.dataset.days === signature) return;
  root.dataset.days = signature;
  const offset = labels.length - days.length;
  root.textContent = "";
  if (!days.length || days.every((s) => !s)) { root.textContent = "本周还没有阅读记录"; return; }
  const max = Math.max(...days, 1);
  const today = days.length === labels.length ? (new Date().getDay() + 6) % 7 : -1;
  const bars = el("div", "week-bars");
  bars.setAttribute("role", "list");
  bars.setAttribute("aria-label", "本周每日阅读时长");
  days.forEach((sec, i) => {
    const label = labels[offset + i];
    const value = sec > 0 ? fmtDuration(sec) : "没有阅读";
    const col = el("span", "week-bar" + (i === today ? " today" : ""));
    col.setAttribute("role", "listitem");
    col.tabIndex = 0;
    col.setAttribute("aria-label", `周${label}:${value}`);
    col.dataset.tip = `周${label} · ${value}`;
    if (sec > 0) {
      const bar = el("i");
      bar.style.height = Math.max(4, Math.round((sec / max) * 40)) + "px";
      col.append(bar);
    }
    col.append(el("b", "", label));
    bars.append(col);
  });
  root.append(bars);
}

function renderWeekly() {
  const w = readingData || {};
  const sig = JSON.stringify({
    readingTime: w.readingTime, readingDay: w.readingDay,
    week: (w.weekReadDaysDetail || {}).readDays, month: w.monthReadDaysDetail,
    card: readingCard, ic: w.infiniteCard, prefs: readingPrefs,
    timeAwards: w.readtimeAwards, dayAwards: w.readdayAwards, rules: w.rewardRules,
  });
  if (sig === weeklySig) return;
  weeklySig = sig;
  $("#reading-stat-time").textContent = fmtDuration(w.readingTime);
  renderWeekBars($("#reading-stat-week-detail"), (w.weekReadDaysDetail || {}).readDays || []);
  $("#reading-stat-days").textContent = `${w.readingDay ?? 0} 天`;
  $("#reading-stat-month").textContent = fmtDuration((w.monthReadDaysDetail || {}).readTimes);
  const monthDays = ((w.monthReadDaysDetail || {}).readDays || []).filter((s) => s > 0).length;
  $("#reading-stat-month-detail").textContent = `本月有 ${monthDays} 天读过`;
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
    const ga = parseLevelGoal(a.awardLevelDesc);
    const gb = parseLevelGoal(b.awardLevelDesc);
    return (ga.seconds || (ga.days || 0) * 86400) - (gb.seconds || (gb.days || 0) * 86400);
  };
  const fillGrid = (sel, list) => {
    const grid = $(sel);
    grid.textContent = "";
    const frag = document.createDocumentFragment();
    for (const a of [...(list || [])].sort(byGoal)) frag.append(weeklyCard(a, w, readingPrefs));
    grid.append(frag);
  };
  fillGrid("#reading-time-awards", w.readtimeAwards);
  $("#reading-time-progress-label").innerHTML = `本周已读 <b>${escapeHtml(fmtDuration(w.readingTime))}</b>`;
  fillGrid("#reading-day-awards", w.readdayAwards);
  $("#reading-day-progress-label").innerHTML = `本周已读 <b>${escapeHtml(w.readingDay ?? 0)} 天</b>`;

  const rules = $("#reading-rules");
  rules.textContent = "";
  const rFrag = document.createDocumentFragment();
  for (const rule of w.rewardRules || []) rFrag.append(el("li", "", rule));
  rules.append(rFrag);
}

async function saveRewardChoice(a, c, btn) {
  const vid = readingAlias;
  if (!vid) return;
  setBusy(btn, true);
  try {
    const p = await api(`/api/accounts/${encodeURIComponent(vid)}/weekly/pref`, {
      method: "POST",
      body: JSON.stringify({ award_level_id: a.awardLevelId, choice_type: c.choiceType }),
    });
    dropFresh(weeklyCacheKey(vid));
    if (vid === readingAlias) {
      readingPrefs = p.prefs || {};
      renderWeekly();
    }
    toast(`设置已保存：将自动领取${choiceLabel(c.choiceType, c.awardNum)}`, "ok");
  } catch (err) {
    toast(`设置保存失败：${err.message}`, "error");
  } finally {
    setBusy(btn, false);
  }
}

bindAccountToggle($("#act-auto-claim"), () => readingAlias, "/act/auto-claim", weeklyCacheKey, "已开启：自动领取体验卡活动", "已关闭自动领取");

$("#reading-account").addEventListener("change", (e) => {
  readingAlias = e.target.value;
  setPickedAlias(readingAlias);
  accountsSig = "";
  loadWeekly();
});

for (const id of ["#challenge-goto-accounts", "#reading-goto-accounts"]) {
  $(id).addEventListener("click", () => { setView("accounts"); loadAccounts(true); });
}

/* ---------- Logs ---------- */

let logsTimer = null;
let logsRequest = 0;
let logsRenderedKey = "";

async function openLogs() {
  setView("logs");
  const sel = $("#log-alias");
  const current = sel.value;
  const accounts = await ensureAccounts();
  syncOptions(sel, [{ value: "", text: "全部账号" }].concat(accounts.map((a) => ({ value: a.vid, text: displayName(a) }))), current);
  await loadLogs();
  if (!logsTimer) logsTimer = setInterval(() => { if (currentView === "logs" && !document.hidden) loadLogs(true, true); }, 10000);
}

async function loadLogs(silent = false, force = false) {
  const params = new URLSearchParams({ limit: "200" });
  if ($("#log-alias").value) params.set("vid", $("#log-alias").value);
  if ($("#log-level").value) params.set("level", $("#log-level").value);
  const cacheKey = `logs:${params}`;
  if (!force && isFresh(cacheKey, 10000)) return;
  const req = ++logsRequest;
  try {
    const logs = await api(`/api/logs?${params}`);
    if (req !== logsRequest) return;
    markFresh(cacheKey);
    $("#logs-updated").textContent = `更新于 ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}`;
    const key = `${params}|${logs.length}|${logs[0]?.id ?? ""}`;
    if (key === logsRenderedKey && $("#logs-rows").childElementCount) return;
    logsRenderedKey = key;
    const container = $("#logs-rows");
    container.textContent = "";
    if (!logs.length) {
      container.innerHTML = '<p class="empty">暂无日志</p>';
      return;
    }
    const rows = document.createDocumentFragment();
    for (const e of logs) {
      const row = el("div", `log-row log-${e.level}`);
      const account = el("span", "log-alias", e.name || e.vid || "-");
      account.title = e.vid;
      const msg = el("span", "log-msg", e.message);
      msg.title = e.message;
      row.append(
        el("span", "log-time", fmtTime(e.ts)),
        el("span", "log-level", e.level),
        el("span", "log-source", e.source || "-"),
        account, msg,
      );
      rows.append(row);
    }
    container.append(rows);
    if (!silent) $("#logs-list").scrollTop = 0;
  } catch (err) {
    if (req === logsRequest && !silent) toast(`加载日志失败：${err.message}`, "error");
  }
}

$("#log-alias").addEventListener("change", () => loadLogs());
$("#log-level").addEventListener("change", () => loadLogs());
$("#logs-clear").addEventListener("click", async () => {
  const okClear = await confirmAction({
    title: "清空日志", message: "确定清空全部日志？清空后无法恢复。", confirmText: "清空",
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

function updatePushSummary() {
  const summary = $("#push-summary");
  if (!summary) return;
  const total = Object.keys(pushTypes).length;
  const enabled = $$("#push-list .push-card .switch input:checked").length;
  summary.textContent = `${enabled}/${total} 个渠道已开启`;
}

async function loadPushChannels() {
  if (isFresh("push", 60000)) return;
  let channels;
  try {
    channels = await api("/api/settings/push");
  } catch (err) {
    if ($("#push-list").querySelector(".push-card")) {
      toast(`推送配置刷新失败：${err.message}`, "error");
      return;
    }
    pushSig = "";
    $("#push-list").innerHTML = `<p class="empty">加载失败：${escapeHtml(err.message)}</p>`;
    return;
  }
  markFresh("push");
  const byType = Object.fromEntries(channels.map((c) => [c.type, c]));
  const sig = JSON.stringify(channels);
  const list = $("#push-list");
  if (sig === pushSig && list.querySelector(".push-card")) { updatePushSummary(); return; }
  pushSig = sig;
  list.textContent = "";

  const frag = document.createDocumentFragment();
  for (const [type, meta] of Object.entries(pushTypes)) {
    const ch = byType[type] || { type, enabled: false, params: {} };
    const saved = ch.params || {};
    const card = el("div", "push-card");

    const head = el("div", "push-card-head");
    const info = el("div");
    info.append(el("div", "push-card-name", meta.label), el("div", "push-card-desc", meta.desc));

    const sw = el("label", "switch");
    const swInput = el("input");
    swInput.type = "checkbox";
    swInput.checked = !!ch.enabled;
    swInput.setAttribute("aria-label", `启用 ${meta.label} 推送`);
    sw.append(swInput, el("i"));
    head.append(info, sw);

    const fields = el("div", "push-fields");
    for (const [key, label, required, def] of meta.fields) {
      const field = el("label", "push-field");
      const input = el("input", "push-param-input");
      input.type = key.includes("token") || key.includes("key") ? "password" : "text";
      input.value = saved[key] !== undefined ? saved[key] : (def || "");
      input.placeholder = label;
      input.setAttribute("aria-label", label);
      input.dataset.key = key;
      if (required) input.required = true;
      field.append(el("span", "", required ? `${label}（必填）` : label), input);
      fields.append(field);
    }

    const collectParams = () => {
      const out = {};
      fields.querySelectorAll(".push-param-input").forEach((i) => { out[i.dataset.key] = i.value.trim(); });
      return out;
    };
    swInput.addEventListener("change", () => saveChannel(type, swInput.checked, collectParams(), swInput, swInput));

    const ops = el("div", "push-card-ops");
    const saveBtn = button("保存参数", "btn", () => saveChannel(type, swInput.checked, collectParams(), saveBtn));
    const testBtn = button("发送测试", "btn", async () => {
      setBusy(testBtn, true);
      try {
        await api(`/api/settings/push/${type}/test`, { method: "POST", body: JSON.stringify({ params: collectParams() }) });
        toast("测试消息已发送，请查收", "ok");
      } catch (err) {
        toast(`测试失败：${err.message}`, "error");
      } finally {
        setBusy(testBtn, false);
      }
    });
    ops.append(saveBtn, testBtn);
    card.append(head, fields, ops);
    frag.append(card);
  }
  list.append(frag);
  updatePushSummary();
}

async function saveChannel(type, enabled, params, btn, revertCheckbox = null) {
  setBusy(btn, true);
  try {
    await api("/api/settings/push", { method: "POST", body: JSON.stringify({ type, enabled, params }) });
    dropFresh("push");
    pushSig = "";
    updatePushSummary();
    toast(enabled ? "已开启" : "配置已保存（未开启）", "ok");
  } catch (err) {
    if (revertCheckbox) revertCheckbox.checked = !enabled;
    toast(`保存失败：${err.message}`, "error");
  } finally {
    setBusy(btn, false);
  }
}

/* ---------- Bootstrap ---------- */

renderIcons();
const initialView = location.hash.slice(1);
if (VIEW_NAMES.includes(initialView)) routeView(initialView);
else loadAccounts();
