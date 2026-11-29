import { Browser } from "/wails/runtime.js";
import { call, getDisplayName, getState, h, messageOf, saveDisplayName } from "../../app.js";
import { getLang, getTheme, onLangChange, setLang, setTheme, t } from "../../prefs.js";

// Settings is a floating panel over the current page, not a routed view.

const REPOSITORY_URL = "https://github.com/1punishedtree/hamster";
const SECTIONS = ["profile", "about"];
const LANGUAGE_NAMES = { zh: "中文", en: "English" };

const ICONS = {
  user: '<svg viewBox="0 0 24 24"><circle cx="12" cy="8" r="4"/><path d="M4 20c1.5-4 4.5-5.5 8-5.5s6.5 1.5 8 5.5"/></svg>',
  info: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.01"/></svg>',
  close: '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>',
};

let panel = null;
let versionPromise = null;

function icon(name, className) {
  const node = h("span", { class: className, "aria-hidden": "true" });
  node.innerHTML = ICONS[name] || "";
  return node;
}

function appVersion() {
  // The version never changes while the app runs; ask Go once.
  versionPromise ||= call("Session", "AppVersion").catch((err) => {
    versionPromise = null;
    throw err;
  });
  return versionPromise;
}

// One row: title and caption on the left, the control on the right.
function settingRow(title, caption, control) {
  return h("div", { class: "set-row" }, [
    h("div", { class: "set-row-text" }, [
      h("span", { class: "set-row-title" }, [title]),
      caption ? h("span", { class: "set-row-caption" }, [caption]) : null,
    ]),
    h("div", { class: "set-row-control" }, [control]),
  ]);
}

// A segmented control whose buttons behave as a radio group.
function segmented(label, options, current, onPick) {
  const group = h("div", { class: "set-seg", role: "radiogroup", "aria-label": label });
  for (const [value, text] of options) {
    const button = h("button", {
      type: "button",
      role: "radio",
      "aria-checked": String(value === current),
      class: value === current ? "on" : "",
    }, [text]);
    button.addEventListener("click", () => {
      group.querySelectorAll("button").forEach((other) => {
        const on = other === button;
        other.classList.toggle("on", on);
        other.setAttribute("aria-checked", String(on));
      });
      onPick(value);
    });
    group.append(button);
  }
  return group;
}

function profileSection() {
  const state = getState();
  const account = state.account || "";
  const shownName = getDisplayName() || account || t("account.notSignedIn");
  const initial = Array.from(shownName.trim())[0]?.toLocaleUpperCase() || "?";

  const accountCard = h("section", { class: "set-card set-account" }, [
    h("span", { class: "set-avatar", "aria-hidden": "true" }, [initial]),
    h("div", { class: "set-account-text" }, [
      h("strong", {}, [shownName]),
      h("span", {}, [account ? `DSM · ${account}` : t("account.dsm")]),
    ]),
  ]);

  const nameInput = h("input", {
    type: "text",
    maxlength: "40",
    autocomplete: "nickname",
    placeholder: account || t("profile.namePlaceholder"),
    value: getDisplayName(),
    "aria-label": t("profile.displayName"),
  });
  const nameStatus = h("p", { class: "set-status", "aria-live": "polite" });
  const saveName = h("button", { class: "btn primary", type: "button" }, [t("profile.save")]);
  const commitName = () => {
    const saved = saveDisplayName(nameInput.value);
    nameStatus.classList.remove("error");
    nameStatus.textContent = saved ? t("profile.saved") : t("profile.cleared");
    const label = saved || account || t("account.notSignedIn");
    accountCard.querySelector("strong").textContent = label;
    accountCard.querySelector(".set-avatar").textContent = Array.from(label.trim())[0]?.toLocaleUpperCase() || "?";
  };
  saveName.addEventListener("click", commitName);
  nameInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") commitName();
  });

  const nameCard = h("section", { class: "set-card" }, [
    settingRow(t("profile.displayName"), t("profile.nameCaption"), h("div", { class: "set-inline" }, [nameInput, saveName])),
    nameStatus,
  ]);

  const theme = segmented(t("appearance.title"), [
    ["system", t("appearance.system")],
    ["light", t("appearance.light")],
    ["dark", t("appearance.dark")],
  ], getTheme(), setTheme);
  // setLang re-renders the whole panel through onLangChange.
  const language = segmented(t("language.title"), Object.entries(LANGUAGE_NAMES), getLang(), setLang);
  const lookCard = h("section", { class: "set-card" }, [
    settingRow(t("appearance.title"), t("appearance.caption"), theme),
    settingRow(t("language.title"), t("language.caption"), language),
  ]);

  const credentialStatus = h("p", { class: "set-status", "aria-live": "polite" });
  const clearCredentials = h("button", { class: "btn-quiet", type: "button" }, [t("credentials.clear")]);
  clearCredentials.addEventListener("click", async () => {
    clearCredentials.disabled = true;
    credentialStatus.classList.remove("error");
    credentialStatus.textContent = "";
    try {
      await call("Session", "ClearCredentials");
      credentialStatus.textContent = t("credentials.cleared");
    } catch (err) {
      credentialStatus.classList.add("error");
      credentialStatus.textContent = messageOf(err, t("credentials.failed"));
    } finally {
      clearCredentials.disabled = false;
    }
  });
  const credentialCard = h("section", { class: "set-card" }, [
    settingRow(t("credentials.title"), t("credentials.caption"), clearCredentials),
    credentialStatus,
  ]);

  return [accountCard, nameCard, lookCard, credentialCard];
}

function aboutSection() {
  const version = h("span", { class: "set-version" }, [t("about.version", { version: "…" })]);
  appVersion()
    .then((value) => {
      version.textContent = t("about.version", { version: value || "dev" });
    })
    .catch(() => {
      version.textContent = t("about.version", { version: "-" });
    });

  const error = h("p", { class: "set-status error", "aria-live": "polite" });
  const link = h("a", { class: "set-link", href: REPOSITORY_URL, target: "_blank", rel: "noopener noreferrer" }, [t("about.github")]);
  link.addEventListener("click", (event) => {
    event.preventDefault();
    error.textContent = "";
    Browser.OpenURL(REPOSITORY_URL).catch((err) => {
      error.textContent = messageOf(err, t("about.openFailed"));
    });
  });

  return [
    h("section", { class: "set-card set-about" }, [
      h("img", { class: "set-about-icon", src: "app-icon.png", alt: "", "aria-hidden": "true" }),
      h("strong", { class: "set-about-name" }, ["Hamster"]),
      version,
      h("p", { class: "set-about-text" }, [t("about.description")]),
      link,
      error,
    ]),
  ];
}

function createPanel(trigger) {
  let section = "profile";

  const heading = h("h2", { class: "set-title", id: "settings-title" });
  const closeButton = h("button", { class: "set-close", type: "button" }, [icon("close", "set-close-icon")]);
  const nav = h("nav", { class: "set-nav" });
  const body = h("div", { class: "set-body" });
  const dialog = h("div", { class: "set-dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": "settings-title" }, [
    h("div", { class: "set-side" }, [heading, nav]),
    h("div", { class: "set-main" }, [h("div", { class: "set-top" }, [closeButton]), body]),
  ]);
  const back = h("div", { class: "set-back" }, [dialog]);

  function render() {
    heading.textContent = t("settings.title");
    closeButton.setAttribute("aria-label", t("settings.close"));
    nav.setAttribute("aria-label", t("settings.title"));
    nav.replaceChildren(...SECTIONS.map((id) => {
      const button = h("button", {
        type: "button",
        class: `set-nav-item${id === section ? " active" : ""}`,
        "aria-current": id === section ? "page" : null,
      }, [icon(id === "about" ? "info" : "user", "set-nav-icon"), t(`settings.nav.${id}`)]);
      button.addEventListener("click", () => show(id));
      return button;
    }));
    body.replaceChildren(...(section === "about" ? aboutSection() : profileSection()));
  }

  function show(next) {
    section = SECTIONS.includes(next) ? next : "profile";
    render();
    body.scrollTop = 0;
  }

  const onKey = (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      close();
      return;
    }
    if (event.key !== "Tab") return;
    // Keep keyboard focus inside the dialog while it is open.
    const focusable = [...dialog.querySelectorAll("button, input, a[href], select, [tabindex]:not([tabindex='-1'])")]
      .filter((node) => !node.disabled && node.offsetParent !== null);
    if (!focusable.length) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  const stopLang = onLangChange(() => {
    render();
    // Keep focus on the language control the user just used.
    dialog.querySelectorAll(".set-seg")[1]?.querySelector(".on")?.focus();
  });

  function close() {
    document.removeEventListener("keydown", onKey, true);
    stopLang();
    back.remove();
    panel = null;
    if (trigger?.isConnected) trigger.focus();
  }

  closeButton.addEventListener("click", close);
  back.addEventListener("mousedown", (event) => {
    if (event.target === back) close();
  });
  document.addEventListener("keydown", onKey, true);
  document.body.append(back);

  return { show, close, focus: () => closeButton.focus() };
}

export function openSettings(section, trigger) {
  if (!panel) panel = createPanel(trigger);
  panel.show(section);
  panel.focus();
  return panel;
}

export function closeSettings() {
  panel?.close();
}
