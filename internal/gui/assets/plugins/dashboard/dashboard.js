import { call, dash, formatBytes, formatUptime, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

const ICONS = {
  nas: '<svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/></svg>',
  clock: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>',
  chip: '<svg viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3"/></svg>',
  tag: '<svg viewBox="0 0 24 24"><path d="M3 12V4h8l10 10-8 8z"/><circle cx="7.5" cy="8.5" r="1"/></svg>',
  temp: '<svg viewBox="0 0 24 24"><path d="M10 14V5a2 2 0 0 1 4 0v9a4 4 0 1 1-4 0z"/></svg>',
  disk: '<svg viewBox="0 0 24 24"><ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/></svg>',
  box: '<svg viewBox="0 0 24 24"><path d="M3 8l9-4 9 4-9 4z"/><path d="M3 8v8l9 4 9-4V8"/><path d="M12 12v8"/></svg>',
  cpu: '<svg viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="3"/><rect x="9" y="9" width="6" height="6" rx="1"/></svg>',
};

function icon(name) {
  const node = h("span", { class: "dash-icon", "aria-hidden": "true" });
  node.innerHTML = ICONS[name] || "";
  return node;
}

// A summary card: tinted icon + label, a big value and a one-line note.
function metric(tone, iconName, title, value, note) {
  return h("section", { class: `card metric tone-${tone}` }, [
    h("div", { class: "metric-head" }, [icon(iconName), h("span", { class: "k" }, [title])]),
    value,
    note,
  ]);
}

// A panel with a title, a subtitle and a body.
function panel(tone, iconName, title, subtitle, body, extraClass = "") {
  return h("section", { class: `group dash-panel tone-${tone} ${extraClass}`.trim() }, [
    h("div", { class: "panel-head" }, [
      icon(iconName),
      h("div", {}, [h("h2", {}, [title]), h("p", { class: "panel-sub" }, [subtitle])]),
    ]),
    ...body,
  ]);
}

export default {
  async mount(root) {
    const error = h("p", { class: "error" });
    const button = h("button", { class: "btn", type: "button" }, [t("common.refresh")]);
    const model = h("div", { class: "v" }, ["-"]);
    const uptime = h("div", { class: "v" }, ["-"]);
    const firmware = h("div", { class: "v v-wrap" }, ["-"]);
    const hostname = h("div", { class: "v" }, ["-"]);
    const tempText = h("span", { class: "panel-value" }, ["-"]);
    const tempBar = h("i");
    const tempNote = h("div", { class: "caption" }, [t("common.noData")]);
    const cpu = h("span", {}, ["-"]);
    const ram = h("span", {}, ["-"]);
    const storageText = h("div", { class: "storage-total-value" }, ["-"]);
    const storageBar = h("i");
    const storageNote = h("div", { class: "caption" }, [t("dashboard.used", { pct: "0.0" })]);
    const storagePools = h("div", { class: "storage-pools" });
    const dockerText = h("span", { class: "panel-value" }, ["0/0"]);
    const dockerNote = h("div", { class: "caption" }, [t("dashboard.runningOfTotal")]);
    const dockerBar = h("i");

    root.append(
      h("div", { class: "dashboard" }, [
        h("div", { class: "page-head" }, [
          h("div", { class: "page-title" }, [
            h("h1", {}, [t("dashboard.title")]),
            h("p", { class: "page-sub" }, [t("dashboard.subtitle")]),
          ]),
          button,
        ]),
        error,
        h("div", { class: "metrics" }, [
          metric("indigo", "nas", t("dashboard.model"), model, h("div", { class: "note" }, [t("dashboard.device")])),
          metric("blue", "clock", t("dashboard.uptime"), uptime, h("div", { class: "note" }, [t("dashboard.sinceBoot")])),
          metric("orange", "tag", t("dashboard.firmware"), firmware, h("div", { class: "note" }, ["DSM"])),
          metric("green", "chip", t("dashboard.hostname"), hostname, h("div", { class: "note" }, [t("dashboard.lanName")])),
        ]),
        h("div", { class: "groups" }, [
          panel("orange", "temp", t("dashboard.system"), t("dashboard.deviceTemp"), [
            h("div", { class: "row" }, [h("span", {}, [t("dashboard.temperature")]), tempText]),
            h("div", { class: "meter" }, [tempBar]),
            tempNote,
          ]),
          panel("blue", "cpu", t("dashboard.hardware"), t("dashboard.cpuMemory"), [
            h("div", { class: "row" }, [h("span", {}, ["CPU"]), cpu]),
            h("div", { class: "row" }, [h("span", {}, [t("dashboard.memory")]), ram]),
          ]),
          panel("indigo", "disk", t("dashboard.storage"), t("dashboard.storageSub"), [
            h("div", { class: "storage-summary" }, [
              h("span", { class: "storage-summary-label" }, [t("dashboard.totalCapacity")]),
              storageText,
            ]),
            h("div", { class: "meter" }, [storageBar]),
            storageNote,
            storagePools,
          ], "storage-card"),
          panel("green", "box", "Docker", t("dashboard.dockerSub"), [
            h("div", { class: "row" }, [h("span", {}, [t("dashboard.running")]), dockerText]),
            h("div", { class: "meter" }, [dockerBar]),
            dockerNote,
          ]),
        ]),
      ]),
    );

    async function load() {
      button.disabled = true;
      button.textContent = t("common.refreshing");
      error.textContent = "";
      try {
        const view = await call("Dashboard", "Load");
        model.textContent = dash(view.model);
        uptime.textContent = formatUptime(view.uptime);
        firmware.textContent = dash(view.firmware);
        hostname.textContent = dash(view.hostname);
        cpu.textContent = view.cpu || "-";
        ram.textContent = view.ram || "-";
        if (view.temp > 0) {
          tempText.textContent = `${Math.round(view.temp)}°C`;
          tempBar.style.width = `${Math.max(0, Math.min(1, view.temp / 100)) * 100}%`;
          tempNote.hidden = true;
        } else {
          tempText.textContent = "-";
          tempBar.style.width = "0";
          tempNote.hidden = false;
          tempNote.textContent = t("common.noData");
        }
        const total = view.storageTotal || 0;
        const used = view.storageUsed || 0;
        storageText.textContent = `${formatBytes(used) || "0 bytes"} / ${formatBytes(total) || "0 bytes"}`;
        const ratio = total > 0 ? used / total : 0;
        storageBar.style.width = `${Math.max(0, Math.min(1, ratio)) * 100}%`;
        storageNote.textContent = t("dashboard.used", { pct: (ratio * 100).toFixed(1) });
        const pools = Array.isArray(view.storagePools) ? view.storagePools : [];
        if (pools.length === 0) {
          storagePools.replaceChildren(h("div", { class: "caption" }, [t("dashboard.noPools")]));
        } else {
          storagePools.replaceChildren(...pools.map((pool) => {
            const poolTotal = Number(pool.total) || 0;
            return h("div", { class: "storage-pool" }, [
              h("strong", {}, [pool.name || t("dashboard.pool")]),
              h("span", {}, [poolTotal > 0 ? formatBytes(poolTotal) : t("dashboard.noCapacity")]),
            ]);
          }));
        }
        const running = view.dockerRunning || 0;
        const containers = view.dockerTotal || 0;
        dockerText.textContent = `${running}/${containers}`;
        dockerBar.style.width = `${containers > 0 ? (running / containers) * 100 : 0}%`;
        error.textContent = (view.errors || []).join("\n");
      } catch (err) {
        error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        button.disabled = false;
        button.textContent = t("common.refresh");
      }
    }
    button.addEventListener("click", () => load());
    await load();
  },
};
