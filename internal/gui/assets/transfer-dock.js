// Session-wide upload/download shelf. It lives on the window, not on the
// Files page, so a transfer keeps running when the user changes pages.
// Only one transfer runs at a time; the shelf remembers the recent ones.

import { onLangChange, t } from "./prefs.js";

const MAX_ITEMS = 8;

let deps = null;
let current = null;
let items = [];
let nextID = 0;
let lastSeq = 0;
let lastBusy = false;
const watchers = new Set();

let dock;
let button;
let panel;
let list;
let titleNode;
let ringValue;
let glyph;
let open = false;
let signature = "";

export function transferBusy() {
  return current != null;
}

export function onTransferChange(fn) {
  watchers.add(fn);
  return () => watchers.delete(fn);
}

function notify(busy) {
  const next = !!busy;
  if (next === lastBusy) return;
  lastBusy = next;
  for (const fn of watchers) {
    try {
      fn(next);
    } catch (err) {
      console.error(err);
    }
  }
}

// Registers the cancellable call. The row appears on the first progress
// event, so cancelling the file dialog does not leave an empty entry.
export function trackTransfer(task) {
  const entry = { id: ++nextID, task, item: null };
  current = entry;
  notify(true);
  task.then(
    (saved) => settle(entry, "done", typeof saved === "string" ? saved : ""),
    (err) => settle(entry, deps?.isCancel(err) ? "cancelled" : "failed", deps ? deps.messageOf(err, "") : ""),
  );
  return task;
}

function settle(entry, status, detail) {
  if (current === entry) current = null;
  notify(false);
  if (entry.item && entry.item.status === "active") {
    entry.item.status = status;
    entry.item.paused = false;
    entry.item.detail = status === "done" || status === "failed" ? (detail || "") : "";
    if (status === "done") entry.item.progress = 1;
  }
  render();
}

export function clearTransfers() {
  const task = current?.task;
  current = null;
  items = [];
  open = false;
  signature = "";
  notify(false);
  render();
  task?.cancel?.();
}

function percentOf(item) {
  return Math.max(0, Math.min(100, Math.round((item?.progress || 0) * 100)));
}

function statusText(item) {
  const percent = percentOf(item);
  if (item.status === "active") {
    if (item.paused) return `${t("files.paused")} · ${percent}%`;
    const verb = item.kind === "download" ? t("files.downloading") : t("files.uploading");
    return `${verb} · ${percent}%`;
  }
  if (item.status === "cancelled") return t("files.transferCancelled");
  if (item.status === "failed") return t("files.transferFailed");
  return t("files.transferDone");
}

function icon(kind, paused) {
  if (paused) {
    return '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6v12M15 6v12"/></svg>';
  }
  if (kind === "upload") {
    return '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V8"/><path d="m8 12 4-4 4 4"/><path d="M6 5h12"/></svg>';
  }
  return '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v11"/><path d="m8 12 4 4 4-4"/><path d="M6 19h12"/></svg>';
}

function activeItem() {
  return items.find((item) => item.status === "active") || null;
}

function trim() {
  const finished = items.filter((item) => item.status !== "active");
  while (items.length > MAX_ITEMS && finished.length) {
    const drop = finished.pop();
    const index = items.indexOf(drop);
    if (index >= 0) items.splice(index, 1);
  }
}

function applyEvent(event) {
  if (event?.seq && event.seq < lastSeq) return;
  if (event?.seq) lastSeq = event.seq;
  if (!current) return;
  if (!event?.active || (event.kind !== "upload" && event.kind !== "download")) return;
  if (!event.determinate || !event.fileName) return;
  if (!current.item) {
    current.item = {
      id: current.id,
      kind: event.kind,
      name: event.fileName,
      progress: event.progress || 0,
      paused: !!event.paused,
      status: "active",
      detail: "",
    };
    items.unshift(current.item);
    trim();
  } else if (current.item.status === "active") {
    current.item.kind = event.kind;
    current.item.name = event.fileName;
    current.item.progress = event.progress || 0;
    current.item.paused = !!event.paused;
  }
  render();
}

function setOpen(next) {
  open = !!next && items.length > 0;
  if (!panel || !button) return;
  panel.hidden = !open;
  button.setAttribute("aria-expanded", String(open));
  if (open) {
    signature = "";
    render();
  }
}

function renderRow(item) {
  const row = document.createElement("li");
  row.className = `transfer-row is-${item.status}`;
  row.dataset.id = String(item.id);

  const mark = document.createElement("span");
  mark.className = "transfer-row-icon";
  mark.innerHTML = icon(item.kind, item.status === "active" && item.paused);

  const body = document.createElement("div");
  body.className = "transfer-row-body";
  const name = document.createElement("div");
  name.className = "transfer-row-name";
  name.textContent = item.name || "";
  name.title = item.name || "";
  const status = document.createElement("div");
  status.className = "transfer-row-status";
  status.textContent = statusText(item);
  const meter = document.createElement("div");
  meter.className = "transfer-row-meter";
  meter.hidden = item.status !== "active";
  const bar = document.createElement("i");
  bar.style.width = `${percentOf(item)}%`;
  meter.append(bar);
  const detail = document.createElement("div");
  detail.className = "transfer-row-detail";
  detail.hidden = !item.detail;
  detail.textContent = item.detail || "";
  body.append(name, status, meter, detail);

  row.append(mark, body);
  if (item.status === "active") {
    const actions = document.createElement("div");
    actions.className = "transfer-row-actions";
    const pause = document.createElement("button");
    pause.type = "button";
    pause.className = "transfer-text-button transfer-row-pause";
    pause.textContent = item.paused ? t("files.resumeTransfer") : t("files.pauseTransfer");
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "transfer-text-button danger transfer-row-cancel";
    cancel.textContent = t("common.cancel");
    actions.append(pause, cancel);
    row.append(actions);
  }
  return row;
}

function rowSignature() {
  return items.map((item) => `${item.id}:${item.status}:${item.kind}`).join("|");
}

function updateRows() {
  if (!list) return;
  for (const item of items) {
    const row = list.querySelector(`[data-id="${item.id}"]`);
    if (!row) continue;
    const mark = row.querySelector(".transfer-row-icon");
    if (mark) mark.innerHTML = icon(item.kind, item.status === "active" && item.paused);
    const name = row.querySelector(".transfer-row-name");
    if (name) {
      name.textContent = item.name || "";
      name.title = item.name || "";
    }
    const status = row.querySelector(".transfer-row-status");
    if (status) status.textContent = statusText(item);
    const meter = row.querySelector(".transfer-row-meter");
    const bar = meter?.querySelector("i");
    if (meter && bar) {
      meter.hidden = item.status !== "active";
      bar.style.width = `${percentOf(item)}%`;
    }
    const detail = row.querySelector(".transfer-row-detail");
    if (detail) {
      detail.hidden = !item.detail;
      detail.textContent = item.detail || "";
    }
    const pause = row.querySelector(".transfer-row-pause");
    if (pause) pause.textContent = item.paused ? t("files.resumeTransfer") : t("files.pauseTransfer");
  }
}

function render() {
  if (!dock) return;
  const active = activeItem();
  dock.hidden = items.length === 0;
  if (items.length === 0) open = false;
  panel.hidden = !open;
  button.setAttribute("aria-expanded", String(open));
  button.classList.toggle("is-busy", !!active);
  button.setAttribute("aria-label", active ? `${t("files.transfers")}，${statusText(active)}` : t("files.transfers"));
  if (ringValue) ringValue.style.strokeDashoffset = String(100 - percentOf(active));
  if (glyph) glyph.innerHTML = icon(active?.kind || "download", !!active?.paused);
  if (!open) return;
  const nextSignature = rowSignature();
  if (nextSignature !== signature) {
    signature = nextSignature;
    list.replaceChildren(...items.map(renderRow));
  } else {
    updateRows();
  }
}

export function installTransferDock(next) {
  if (dock) return;
  deps = next;
  const shell = document.querySelector("#shell");
  if (!shell) return;

  dock = document.createElement("div");
  dock.className = "transfer-dock";
  dock.hidden = true;

  button = document.createElement("button");
  button.type = "button";
  button.className = "transfer-dock-button";
  button.setAttribute("aria-haspopup", "dialog");
  button.setAttribute("aria-expanded", "false");
  button.setAttribute("aria-controls", "transfer-dock-panel");
  button.setAttribute("aria-label", t("files.transfers"));
  button.innerHTML = '<span class="transfer-dock-ring" aria-hidden="true"><svg viewBox="0 0 36 36"><circle class="track" cx="18" cy="18" r="15.5" pathLength="100"></circle><circle class="value" cx="18" cy="18" r="15.5" pathLength="100"></circle></svg></span><span class="transfer-dock-glyph"></span>';
  ringValue = button.querySelector(".value");
  glyph = button.querySelector(".transfer-dock-glyph");

  panel = document.createElement("div");
  panel.id = "transfer-dock-panel";
  panel.className = "transfer-panel";
  panel.hidden = true;
  panel.setAttribute("role", "dialog");
  panel.setAttribute("aria-labelledby", "transfer-dock-title");
  titleNode = document.createElement("div");
  titleNode.id = "transfer-dock-title";
  titleNode.className = "transfer-panel-title";
  titleNode.textContent = t("files.transfers");
  list = document.createElement("ul");
  list.className = "transfer-list";
  panel.append(titleNode, list);
  dock.append(button, panel);
  shell.append(dock);

  button.addEventListener("click", (event) => {
    event.stopPropagation();
    setOpen(!open);
  });
  list.addEventListener("click", (event) => {
    const pause = event.target.closest(".transfer-row-pause");
    const cancel = event.target.closest(".transfer-row-cancel");
    if (!pause && !cancel) return;
    const row = event.target.closest("[data-id]");
    const item = items.find((entry) => String(entry.id) === row?.dataset.id);
    if (!item || item.status !== "active") return;
    if (cancel) {
      current?.task?.cancel?.();
      return;
    }
    deps.call("Files", item.paused ? "ResumeTransfer" : "PauseTransfer").catch(() => {});
  });
  document.addEventListener("click", (event) => {
    if (!open || dock.contains(event.target)) return;
    setOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && open) setOpen(false);
  });
  deps.on("hamster:transfer", applyEvent);
  onLangChange(() => {
    if (titleNode) titleNode.textContent = t("files.transfers");
    signature = "";
    render();
  });
  render();
}
