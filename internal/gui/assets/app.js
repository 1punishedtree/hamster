import { Call, Events } from "/wails/runtime.js";
import { getLang, onLangChange, t } from "./prefs.js";
import { clearTransfers, installTransferDock } from "./transfer-dock.js";

const PKG = "github.com/15b883/hamster/internal/services";

const loaders = {
  login: () => import("./plugins/login/login.js"),
  dashboard: () => import("./plugins/dashboard/dashboard.js"),
  files: () => import("./plugins/files/files.js"),
  users: () => import("./plugins/users/users.js"),
  groups: () => import("./plugins/groups/groups.js"),
  shares: () => import("./plugins/shares/shares.js"),
  docker: () => import("./plugins/docker/docker.js"),
};

const icons = {
  gauge: '<svg viewBox="0 0 24 24"><path d="M5 16a7 7 0 1 1 14 0"/><path d="M12 16l4-5"/></svg>',
  folder: '<svg viewBox="0 0 24 24"><path d="M3 7h6l2 2h10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>',
  image: '<svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.5" cy="9" r="1.5"/><path d="m21 15-5-5L5 20"/></svg>',
  users: '<svg viewBox="0 0 24 24"><circle cx="9" cy="9" r="3"/><path d="M3 19c1-3 3-4 6-4s5 1 6 4"/><circle cx="17" cy="9" r="2"/><path d="M16 15c2.5 0 4 1 5 3"/></svg>',
  groups: '<svg viewBox="0 0 24 24"><circle cx="8" cy="9" r="2.4"/><circle cx="16" cy="9" r="2.4"/><circle cx="12" cy="12" r="2.2"/><path d="M3 19c.8-2.4 2.4-3.4 5-3.4M16 15.6c2.6 0 4.2 1 5 3.4M8 19c.6-1.6 1.8-2.4 4-2.4s3.4.8 4 2.4"/></svg>',
  lock: '<svg viewBox="0 0 24 24"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg>',
  box: '<svg viewBox="0 0 24 24"><path d="M3 8l9-4 9 4-9 4z"/><path d="M3 8v8l9 4 9-4V8"/><path d="M12 12v8"/></svg>',
  book: '<svg viewBox="0 0 24 24"><path d="M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3z"/><path d="M5 17a3 3 0 0 1 3-3h11"/></svg>',
  music: '<svg viewBox="0 0 24 24"><path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/></svg>',
  gear: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4"/></svg>',
};

export function call(service, method, ...args) {
  return Call.ByName(`${PKG}.${service}.${method}`, ...args);
}

export function on(name, fn) {
  return Events.On(name, (event) => fn(event?.data));
}

export function h(tag, props = {}, children = []) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (value == null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key.startsWith("on") && typeof value === "function") node.addEventListener(key.slice(2).toLowerCase(), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
  for (const child of children) {
    if (child == null || child === false) continue;
    node.append(child.nodeType ? child : document.createTextNode(String(child)));
  }
  return node;
}

export function messageOf(err, fallback) {
  if (!err) return fallback;
  if (typeof err === "string" && err) return err;
  if (err.message) return err.message;
  return fallback;
}

export function avatar(label) {
  const first = Array.from(String(label || "?").trim())[0];
  return h("span", { class: "row-avatar", "aria-hidden": "true" }, [first ? first.toLocaleUpperCase() : "?"]);
}

export function isCancel(err) {
  const text = err && (err.name || err.message || "");
  return text === "CancelError" || text === "context canceled" || text === "Promise cancelled.";
}

export function formatBytes(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return "";
  const units = ["bytes", "KB", "MB", "GB", "TB", "PB"];
  let size = n;
  let index = 0;
  while (size >= 1000 && index < units.length - 1) {
    size /= 1000;
    index += 1;
  }
  const digits = index === 0 || size >= 10 ? 0 : 1;
  return `${size.toFixed(digits)} ${units[index]}`;
}

export function formatUptime(seconds) {
  if (!seconds || seconds <= 0) return "-";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return t("uptime.daysHours", { d: days, h: hours });
  if (hours > 0) return t("uptime.hoursMinutes", { h: hours, m: minutes });
  return t("uptime.minutes", { m: minutes });
}

export function dash(value) {
  return value ? String(value) : "-";
}

const DISPLAY_NAME_KEY = "hamster.profile.displayName";
let fallbackDisplayName = "";
let state = emptyState();
let active = null;
let activeID = "";
let activeOptions;
let noticeTimer = 0;

function showNotice(message) {
  const notice = document.querySelector("#notice");
  if (!notice) return;
  if (noticeTimer) clearTimeout(noticeTimer);
  notice.textContent = message || "";
  notice.hidden = !message;
  if (message) {
    noticeTimer = setTimeout(() => {
      notice.hidden = true;
      notice.textContent = "";
    }, 6000);
  }
}

export function getState() {
  return state;
}

export function getDisplayName() {
  try {
    return localStorage.getItem(DISPLAY_NAME_KEY) || fallbackDisplayName;
  } catch {
    return fallbackDisplayName;
  }
}

export function saveDisplayName(value) {
  const displayName = String(value || "").trim();
  fallbackDisplayName = displayName;
  try {
    if (displayName) localStorage.setItem(DISPLAY_NAME_KEY, displayName);
    else localStorage.removeItem(DISPLAY_NAME_KEY);
  } catch {
    // Keep the updated name for this app session if storage is unavailable.
  }
  renderAccount();
  return displayName;
}

function renderAccount() {
  const account = state.account || "";
  const displayName = getDisplayName();
  const label = displayName || account || t("account.notSignedIn");
  const name = document.querySelector("#account-name");
  const subtitle = document.querySelector("#account-subtitle");
  const avatar = document.querySelector("#account-avatar");
  if (name) name.textContent = label;
  if (subtitle) subtitle.textContent = displayName && account ? `DSM · ${account}` : t("account.dsm");
  if (avatar) avatar.textContent = Array.from(label.trim())[0]?.toLocaleUpperCase() || "?";
}

export async function setState(next) {
  state = next || emptyState();
  renderAccount();
  showNotice(state.warning || "");
  const boot = document.querySelector("#boot");
  const login = document.querySelector("#login");
  const shell = document.querySelector("#shell");
  boot.hidden = true;
  if (!state.loggedIn) {
    clearTransfers();
    shell.hidden = true;
    login.hidden = false;
    await mount("login", login);
    return;
  }
  login.hidden = true;
  shell.hidden = false;
  const nextID = activeID && activeID !== "login" ? activeID : "dashboard";
  await open(nextID);
}

function emptyState() {
  return {
    loggedIn: false,
    account: "",
    error: "",
    warning: "",
    busy: false,
    connection: { host: "", port: 5001, https: true, trustInvalidCertificates: false, remember: false },
  };
}

function ensureCSS(id) {
  const href = `plugins/${id}/${id}.css`;
  if (document.querySelector(`link[data-plugin-style="${id}"]`)) return;
  const link = document.createElement("link");
  link.rel = "stylesheet";
  link.href = href;
  link.dataset.pluginStyle = id;
  document.head.appendChild(link);
}

async function mount(id, root, options) {
  if (active && active.unmount) active.unmount();
  active = null;
  ensureCSS(id);
  const mod = await loaders[id]();
  active = mod.default;
  activeID = id;
  activeOptions = options;
  root.replaceChildren();
  await active.mount(root, options);
}

async function open(id, options) {
  if (!state.loggedIn) return;
  const targetPath = options?.path || "/";
  document.querySelectorAll(".nav-item").forEach((button) => {
    const samePlugin = button.dataset.plugin === id;
    const samePath = id !== "files" || (button.dataset.path || "/") === targetPath;
    button.classList.toggle("active", samePlugin && samePath);
  });
  await mount(id, document.querySelector("#view"), options);
}

function paintIcons() {
  document.querySelectorAll("[data-icon]").forEach((node) => {
    node.innerHTML = icons[node.dataset.icon] || "";
  });
}

document.querySelectorAll(".nav-item").forEach((button) => {
  button.addEventListener("click", () => {
    const options = button.dataset.path ? { path: button.dataset.path } : undefined;
    open(button.dataset.plugin, options).catch((err) => console.error(err));
  });
});

// Settings floats over the current page instead of replacing it.
async function openSettingsPanel(section) {
  ensureCSS("settings");
  const mod = await import("./plugins/settings/settings.js");
  mod.openSettings(section, accountButton);
}

const accountArea = document.querySelector("#account-area");
const accountButton = document.querySelector("#account-button");
const accountMenu = document.querySelector("#account-menu");
const accountMenuError = document.querySelector("#account-menu-error");

accountButton?.addEventListener("click", () => {
  accountMenu.hidden = !accountMenu.hidden;
  accountButton.setAttribute("aria-expanded", String(!accountMenu.hidden));
  if (!accountMenu.hidden) accountMenuError.textContent = "";
});

document.addEventListener("click", (event) => {
  if (accountArea && !accountArea.contains(event.target) && accountMenu && accountButton) {
    accountMenu.hidden = true;
    accountButton.setAttribute("aria-expanded", "false");
  }
});

accountMenu?.addEventListener("click", async (event) => {
  const actionButton = event.target.closest("[data-profile-action]");
  if (!actionButton) return;

  accountMenu.hidden = true;
  accountButton?.setAttribute("aria-expanded", "false");
  if (actionButton.dataset.profileAction === "settings") {
    openSettingsPanel().catch((err) => console.error(err));
    return;
  }

  if (actionButton.dataset.profileAction === "logout") {
    actionButton.disabled = true;
    accountMenuError.textContent = "";
    try {
      const next = await call("Session", "Logout");
      await setState(next);
    } catch (err) {
      accountMenuError.textContent = messageOf(err, t("menu.logoutFailed"));
      accountMenu.hidden = false;
      accountButton?.setAttribute("aria-expanded", "true");
    } finally {
      actionButton.disabled = false;
    }
  }
});

paintIcons();
installTransferDock({ call, on, isCancel, messageOf });
// Pages build their text once, so a language switch re-mounts the current one.
onLangChange((lang) => {
  renderAccount();
  // Go words its errors and labels in the app language too, so tell it first.
  call("Session", "SetLanguage", lang)
    .catch((err) => console.error(err))
    .then(() => {
      if (!activeID) return undefined;
      return activeID === "login"
        ? mount("login", document.querySelector("#login"))
        : open(activeID, activeOptions);
    })
    .catch((err) => console.error(err));
});
call("Session", "SetLanguage", getLang())
  .catch((err) => console.error(err))
  .then(() => call("Session", "Restore"))
  .then((next) => setState(next))
  .catch((err) => setState({ ...emptyState(), error: messageOf(err, t("app.restoreFailed")) }));
