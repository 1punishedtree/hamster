// App-wide preferences kept on this Mac: appearance (theme) and UI language.
// Importing this module applies both right away, before any page mounts.

import { PAGE_MESSAGES } from "./messages.js";

const LANG_KEY = "hamster.lang";
const THEME_KEY = "hamster.appearance";
export const LANGS = ["zh", "en"];
export const THEMES = ["system", "light", "dark"];
const HTML_LANG = { zh: "zh-Hans", en: "en" };

const MESSAGES = {
  zh: {
    "boot.connecting": "正在连接…",
    "nav.aria": "功能",
    "nav.dashboard": "概览",
    "nav.filesGroup": "文件",
    "nav.files": "文件",
    "nav.photos": "照片",
    "nav.books": "书籍",
    "nav.music": "音乐",
    "nav.accountsGroup": "账号与权限",
    "nav.users": "用户",
    "nav.groups": "群组",
    "nav.shares": "共享权限",
    "nav.appsGroup": "应用",
    "nav.docker": "Docker",
    "menu.settings": "设置",
    "menu.logout": "退出登录",
    "menu.logoutFailed": "退出登录失败",
    "account.notSignedIn": "未登录",
    "account.dsm": "DSM 账号",
    "settings.title": "设置",
    "settings.close": "关闭设置",
    "settings.nav.profile": "个人设置",
    "settings.nav.about": "关于软件",
    "profile.displayName": "显示名称",
    "profile.nameCaption": "仅保存在本机，不会修改 DSM 账号",
    "profile.namePlaceholder": "输入显示名称",
    "profile.save": "保存",
    "profile.saved": "已保存，左下角名称已更新。",
    "profile.cleared": "已清除自定义名称，左下角将显示 DSM 账号。",
    "appearance.title": "外观",
    "appearance.caption": "选择浅色、深色或跟随系统",
    "appearance.system": "跟随系统",
    "appearance.light": "浅色",
    "appearance.dark": "深色",
    "language.title": "应用语言",
    "language.caption": "切换整个应用的显示语言",
    "credentials.title": "登录凭据",
    "credentials.caption": "用户名和密码只保存在本机 macOS 钥匙串中",
    "credentials.clear": "清除凭据",
    "credentials.cleared": "已清除本机保存的登录凭据。",
    "credentials.failed": "清除保存凭据失败",
    "about.version": "版本 {version}",
    "about.description": "面向群晖 DSM 的桌面客户端，基于 Go 和 Wails v3 构建，可在一个应用中管理系统概览、文件、用户、群组、共享权限和 Docker。",
    "about.github": "GitHub 项目主页 ↗",
    "about.openFailed": "无法打开 GitHub 项目主页",
  },
  en: {
    "boot.connecting": "Connecting…",
    "nav.aria": "Features",
    "nav.dashboard": "Overview",
    "nav.filesGroup": "Files",
    "nav.files": "Files",
    "nav.photos": "Photos",
    "nav.books": "Books",
    "nav.music": "Music",
    "nav.accountsGroup": "Access",
    "nav.users": "Users",
    "nav.groups": "Groups",
    "nav.shares": "Shares",
    "nav.appsGroup": "Apps",
    "nav.docker": "Docker",
    "menu.settings": "Settings",
    "menu.logout": "Log Out",
    "menu.logoutFailed": "Could not log out",
    "account.notSignedIn": "Not signed in",
    "account.dsm": "DSM account",
    "settings.title": "Settings",
    "settings.close": "Close settings",
    "settings.nav.profile": "Personal",
    "settings.nav.about": "About",
    "profile.displayName": "Display name",
    "profile.nameCaption": "Stored on this Mac only; your DSM account is unchanged",
    "profile.namePlaceholder": "Enter a display name",
    "profile.save": "Save",
    "profile.saved": "Saved. The name in the sidebar is updated.",
    "profile.cleared": "Custom name cleared. The sidebar shows your DSM account.",
    "appearance.title": "Appearance",
    "appearance.caption": "Light, dark, or match the system",
    "appearance.system": "System",
    "appearance.light": "Light",
    "appearance.dark": "Dark",
    "language.title": "Language",
    "language.caption": "Applies to the whole app",
    "credentials.title": "Sign-in credentials",
    "credentials.caption": "Your user name and password stay in the macOS Keychain on this Mac",
    "credentials.clear": "Clear",
    "credentials.cleared": "Saved sign-in credentials were removed from this Mac.",
    "credentials.failed": "Could not clear saved credentials",
    "about.version": "Version {version}",
    "about.description": "A desktop client for Synology DSM, built with Go and Wails v3. Manage the system overview, files, users, groups, share permissions and Docker in one app.",
    "about.github": "GitHub repository ↗",
    "about.openFailed": "Could not open the GitHub repository",
  },
};
for (const code of LANGS) Object.assign(MESSAGES[code], PAGE_MESSAGES[code]);

function read(key, allowed, fallback) {
  try {
    const value = localStorage.getItem(key);
    return allowed.includes(value) ? value : fallback;
  } catch {
    return fallback;
  }
}

function write(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Storage blocked: the choice still applies for this session.
  }
}

let lang = read(LANG_KEY, LANGS, "zh");
let theme = read(THEME_KEY, THEMES, "system");
const listeners = new Set();

export function t(key, vars) {
  const text = MESSAGES[lang]?.[key] ?? MESSAGES.zh[key] ?? key;
  if (!vars) return text;
  return text.replace(/\{(\w+)\}/g, (match, name) => (name in vars ? String(vars[name]) : match));
}

export function getLang() {
  return lang;
}

export function getTheme() {
  return theme;
}

export function setTheme(next) {
  if (!THEMES.includes(next)) return;
  theme = next;
  write(THEME_KEY, next);
  applyTheme();
}

export function setLang(next) {
  if (!LANGS.includes(next) || next === lang) return;
  lang = next;
  write(LANG_KEY, next);
  applyLanguage();
  for (const fn of listeners) {
    try {
      fn(lang);
    } catch (err) {
      console.error(err);
    }
  }
}

// Returns a function that removes the listener.
export function onLangChange(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

// Static markup opts in with data-i18n (text) or data-i18n-aria (aria-label).
export function translateDOM(root = document) {
  root.querySelectorAll("[data-i18n]").forEach((node) => {
    node.textContent = t(node.dataset.i18n);
  });
  root.querySelectorAll("[data-i18n-aria]").forEach((node) => {
    node.setAttribute("aria-label", t(node.dataset.i18nAria));
  });
}

function applyTheme() {
  const root = document.documentElement;
  if (theme === "system") delete root.dataset.theme;
  else root.dataset.theme = theme;
}

function applyLanguage() {
  document.documentElement.lang = HTML_LANG[lang] || "zh-Hans";
  translateDOM();
}

applyTheme();
applyLanguage();
