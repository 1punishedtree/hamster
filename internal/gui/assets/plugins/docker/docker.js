import { call, formatBytes, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

const POLL_MS = 3000;
const STATS_HISTORY = 40;

function isRunning(status) {
  return /^(up|running)/i.test(String(status || "").trim());
}

// DSM reports container states in English ("running", "Up 3 hours"); show them in the app language.
const DOCKER_STATES = ["running", "stopped", "exited", "paused", "restarting", "created", "dead", "removing"];
const DOCKER_HEALTH = ["healthy", "unhealthy", "starting"];

function statusLabel(status) {
  const raw = String(status || "").trim();
  const word = raw.toLowerCase();
  if (DOCKER_STATES.includes(word)) return t(`docker.state.${word}`);
  if (/^up\b/.test(word)) return t("docker.state.running");
  if (/^exited\b/.test(word)) return t("docker.state.exited");
  return raw;
}

function healthLabel(health) {
  const word = String(health || "").trim().toLowerCase();
  return DOCKER_HEALTH.includes(word) ? t(`docker.health.${word}`) : health;
}

function formatTime(value) {
  if (!value) return "–";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleString();
}

export default {
  unmount() {
    this.stopDetail?.();
    this.stopDetail = null;
  },
  async mount(root) {
    const owner = this;
    const error = h("p", { class: "error" });
    const list = h("div", { class: "list card-list" });
    const refresh = h("button", { class: "btn", type: "button" }, [t("common.refresh")]);
    const overlay = h("div", { class: "overlay" }, [h("div", { class: "spinner" })]);
    overlay.hidden = true;
    let mode = "containers";
    let page = { containers: [], images: [] };
    let operating = false;
    const seg = h("div", { class: "seg" });

    // Detail view state. tabToken changes whenever the tab or container changes,
    // so late responses and old poll timers can tell they are stale.
    let detail = null;
    let tabToken = 0;
    let pollTimer = 0;

    const listView = h("div", { class: "docker-list-view" }, [
      h("div", { class: "page-head" }, [
        h("div", { class: "page-title" }, [h("h1", {}, ["Docker"]), h("p", { class: "page-sub" }, [t("docker.subtitle")])]),
        h("div", { class: "actions" }, [seg, refresh]),
      ]),
      error,
      list,
    ]);
    const detailView = h("div", { class: "docker-detail-view" });
    detailView.hidden = true;

    root.append(h("div", { class: "docker-page" }, [listView, detailView]), overlay);

    owner.stopDetail = () => {
      clearTimeout(pollTimer);
      tabToken++;
      detail = null;
    };

    // ---------- list view ----------

    function paintSeg() {
      seg.replaceChildren(...[
        ["containers", t("docker.containers")],
        ["images", t("docker.images")],
      ].map(([id, label]) => {
        const button = h("button", { type: "button", class: id === mode ? "on" : "" }, [label]);
        button.addEventListener("click", () => {
          mode = id;
          paintSeg();
          paint();
        });
        return button;
      }));
    }

    function paint() {
      const rows = mode === "containers" ? page.containers || [] : page.images || [];
      rows.sort((a, b) => (a.name || "").localeCompare(b.name || ""));
      list.replaceChildren(...rows.map((item) => {
        const actions = [];
        if (mode === "containers") {
          actions.push(action(t("docker.start"), () => operate("Start", item.id)));
          actions.push(action(t("docker.stop"), () => operate("Stop", item.id)));
        }
        actions.push(action(t("common.delete"), () => confirmDelete(item), true));

        const title = item.name || item.id;
        let titleNode;
        if (mode === "containers") {
          titleNode = h("button", { class: "docker-name-link", type: "button", title: t("docker.viewDetail") }, [
            h("span", { class: `docker-dot${isRunning(item.status) ? " on" : ""}` }),
            h("span", { class: "docker-name-text" }, [title]),
          ]);
          titleNode.addEventListener("click", () => openDetail(item));
        } else {
          titleNode = h("div", { class: "name" }, [title]);
        }
        return h("div", { class: "item" }, [
          h("div", { class: "grow" }, [
            titleNode,
            item.status ? h("div", { class: "meta" }, [statusLabel(item.status)]) : null,
          ]),
          ...actions,
        ]);
      }));
      refresh.disabled = operating;
      list.querySelectorAll("button").forEach((button) => { button.disabled = operating; });
    }

    function action(label, fn, danger) {
      return h("button", { class: danger ? "btn-danger" : "btn-quiet", type: "button", onclick: fn }, [label]);
    }

    function confirmDelete(item) {
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const ok = h("button", { class: "btn-danger", type: "button" }, [t("common.delete")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("div", { class: "sheet" }, [
          h("h2", {}, [t("docker.confirmDelete", { name: item.name || item.id })]),
          h("div", { class: "actions" }, [cancel, ok]),
        ]),
      ]);
      cancel.addEventListener("click", () => sheet.remove());
      ok.addEventListener("click", () => {
        sheet.remove();
        operate(mode === "containers" ? "DeleteContainer" : "DeleteImage", item.id);
      });
      root.append(sheet);
    }

    async function operate(method, id) {
      if (!id) return;
      operating = true;
      paint();
      error.textContent = "";
      try {
        await call("Docker", method, id);
        await load();
      } catch (err) {
        error.textContent = messageOf(err, t("docker.opFailed"));
      } finally {
        operating = false;
        paint();
      }
    }

    async function load() {
      overlay.hidden = false;
      refresh.disabled = true;
      refresh.textContent = t("common.refreshing");
      error.textContent = "";
      try {
        page = await call("Docker", "Load");
        paint();
      } catch (err) {
        page = { containers: [], images: [] };
        paint();
        error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        overlay.hidden = true;
        refresh.disabled = false;
        refresh.textContent = t("common.refresh");
      }
    }

    // ---------- detail view ----------

    function stopPolling() {
      clearTimeout(pollTimer);
      tabToken++;
      return tabToken;
    }

    // Runs fn every POLL_MS until the token goes stale. Timers chain after each
    // run finishes, so slow NAS responses never pile up.
    function poll(token, fn) {
      const tick = async () => {
        if (token !== tabToken) return;
        await fn(token);
        if (token !== tabToken) return;
        pollTimer = setTimeout(tick, POLL_MS);
      };
      pollTimer = setTimeout(tick, POLL_MS);
    }

    function openDetail(item) {
      stopPolling();
      detail = { item, tab: "info", body: h("div", { class: "docker-detail-body" }), actions: null, tabs: null, title: null };
      listView.hidden = true;
      detailView.hidden = false;
      buildDetailHeader();
      showTab("info");
    }

    function closeDetail() {
      stopPolling();
      detail = null;
      detailView.hidden = true;
      detailView.replaceChildren();
      listView.hidden = false;
      load();
    }

    function buildDetailHeader() {
      const back = h("button", { class: "btn-quiet", type: "button" }, [t("docker.back")]);
      back.addEventListener("click", closeDetail);
      detail.title = h("h1", { class: "docker-detail-title" }, [detail.item.name || detail.item.id]);
      detail.tabs = h("div", { class: "seg" });
      detail.actions = h("div", { class: "actions" });
      detailView.replaceChildren(
        h("div", { class: "page-head" }, [
          h("div", { class: "docker-detail-head" }, [back, detail.title]),
          detail.actions,
        ]),
        detail.tabs,
        detail.body,
      );
      paintDetailChrome();
    }

    function paintDetailChrome() {
      if (!detail) return;
      const running = isRunning(detail.item.status);
      detail.tabs.replaceChildren(...[
        ["info", t("docker.info")],
        ["stats", t("docker.stats")],
        ["logs", t("docker.logs")],
      ].map(([id, label]) => {
        const button = h("button", { type: "button", class: id === detail.tab ? "on" : "" }, [label]);
        button.addEventListener("click", () => { if (detail.tab !== id) showTab(id); });
        return button;
      }));
      const toggle = h("button", { class: "btn", type: "button" }, [running ? t("docker.stop") : t("docker.start")]);
      toggle.addEventListener("click", () => toggleRunning(toggle));
      detail.actions.replaceChildren(
        h("span", { class: `docker-badge${running ? " on" : ""}` }, [detail.item.status ? statusLabel(detail.item.status) : t("common.unknown")]),
        toggle,
      );
    }

    async function toggleRunning(button) {
      if (!detail) return;
      const running = isRunning(detail.item.status);
      const name = detail.item.name;
      button.disabled = true;
      try {
        await call("Docker", running ? "Stop" : "Start", detail.item.id);
        page = await call("Docker", "Load");
        if (!detail || detail.item.name !== name) return;
        const fresh = (page.containers || []).find((c) => c.name === name);
        if (fresh) detail.item = fresh;
        paintDetailChrome();
        showTab(detail.tab);
      } catch (err) {
        if (detail) renderError(messageOf(err, t("docker.opFailed")));
      } finally {
        button.disabled = false;
      }
    }

    function showTab(tab) {
      if (!detail) return;
      detail.tab = tab;
      const token = stopPolling();
      paintDetailChrome();
      detail.body.replaceChildren(h("p", { class: "meta docker-loading" }, [t("common.loading")]));
      if (tab === "info") renderInfo(token);
      else if (tab === "stats") renderStats(token);
      else renderLogs(token);
    }

    function renderError(message) {
      if (!detail) return;
      detail.body.replaceChildren(h("p", { class: "error" }, [message]));
    }

    function kvCard(rows) {
      return h("div", { class: "docker-card" }, rows.map(([label, value, mono]) =>
        h("div", { class: "docker-kv" }, [
          h("span", { class: "docker-kv-label" }, [label]),
          h("span", { class: `docker-kv-value${mono ? " mono" : ""}` }, [value || "–"]),
        ])));
    }

    function section(title, headers, rows) {
      if (!rows.length) return null;
      const head = h("div", { class: "docker-row docker-row-head" }, headers.map((text) => h("span", {}, [text])));
      return h("div", { class: "docker-section" }, [
        h("h2", {}, [title]),
        h("div", { class: "docker-table", style: `--cols:${headers.length}` }, [head, ...rows]),
      ]);
    }

    // LAN address cell: click to copy. Loopback-only ports have no LAN address.
    function lanCell(p) {
      if (p.localOnly) return h("span", { class: "meta", title: t("docker.localOnlyTitle") }, [t("docker.localOnly")]);
      if (!p.lan) return h("span", { class: "meta" }, ["–"]);
      const cell = h("span", { class: "mono docker-lan", title: t("docker.clickCopy") }, [p.lan]);
      cell.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(p.lan);
          cell.textContent = t("docker.copied");
          setTimeout(() => { cell.textContent = p.lan; }, 1000);
        } catch (err) {
          // Clipboard unavailable: the text is still selectable.
        }
      });
      return cell;
    }

    function labelKey(key) {
      const index = key.lastIndexOf(".");
      if (index <= 0) return h("span", {}, [key]);
      return h("span", {}, [
        h("span", { class: "docker-label-prefix" }, [key.slice(0, index + 1)]),
        key.slice(index + 1),
      ]);
    }

    async function renderInfo(token) {
      const name = detail.item.name;
      try {
        const info = await call("Docker", "Detail", name);
        if (token !== tabToken) return;
        const rawStatus = detail.item.status || info.status;
        const status = info.health ? `${statusLabel(rawStatus)} (${healthLabel(info.health)})` : statusLabel(rawStatus);
        const nodes = [
          kvCard([
            [t("docker.name"), info.name],
            ["ID", info.id, true],
            [t("docker.image"), info.image],
            [t("docker.status"), status],
          ]),
          kvCard([
            ["IP", info.ip, true],
            [t("docker.startedAt"), info.running ? formatTime(info.startedAt) : ""],
          ]),
          section(t("docker.ports"), [t("docker.hostPort"), t("docker.lanAddress"), t("docker.containerPort"), t("docker.protocol")], (info.ports || []).map((p) =>
            h("div", { class: "docker-row" }, [
              h("span", { class: "docker-host" }, [
                h("span", { class: "mono docker-accent" }, [p.host]),
                p.family ? h("span", { class: `docker-family ${p.family === "IPv6" ? "v6" : "v4"}` }, [p.family]) : null,
              ]),
              lanCell(p),
              h("span", { class: "mono" }, [p.container]),
              h("span", {}, [p.protocol]),
            ]))),
          section(t("docker.mounts"), [t("docker.source"), t("docker.target")], (info.mounts || []).map((m) =>
            h("div", { class: "docker-row" }, [
              h("span", { class: "mono docker-accent", title: m.source }, [m.source]),
              h("span", { class: "mono", title: m.destination }, [m.destination]),
            ]))),
          section(t("docker.labels"), [t("docker.key"), t("docker.value")], (info.labels || []).map((l) =>
            h("div", { class: "docker-row" }, [
              labelKey(l.key),
              h("span", { class: "mono", title: l.value }, [l.value]),
            ]))),
        ].filter(Boolean);
        detail.body.replaceChildren(...nodes);
      } catch (err) {
        if (token === tabToken) renderError(messageOf(err, t("docker.detailFailed")));
      }
    }

    function sparkline(values) {
      const width = 240;
      const height = 48;
      if (values.length < 2) return "";
      const max = Math.max(5, ...values);
      const step = width / (STATS_HISTORY - 1);
      const offset = (STATS_HISTORY - values.length) * step;
      const points = values.map((v, i) => `${(offset + i * step).toFixed(1)},${(height - (v / max) * (height - 4) - 2).toFixed(1)}`).join(" ");
      return `<svg viewBox="0 0 ${width} ${height}" preserveAspectRatio="none"><polyline points="${points}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/></svg>`;
    }

    function statCard(title, value, percent, history) {
      const bar = h("i");
      bar.style.width = `${Math.max(0, Math.min(100, percent))}%`;
      const graph = h("div", { class: "docker-spark" });
      graph.innerHTML = sparkline(history || []);
      return h("div", { class: "docker-stat" }, [
        h("div", { class: "docker-stat-title" }, [title]),
        h("div", { class: "docker-stat-value" }, [value]),
        h("div", { class: "meter" }, [bar]),
        graph,
      ]);
    }

    function renderStats(token) {
      const name = detail.item.name;
      const cpuHistory = [];
      const memHistory = [];
      const refreshStats = async (current) => {
        try {
          const stats = await call("Docker", "Stats", name);
          if (current !== tabToken) return;
          if (!stats.found) {
            detail.body.replaceChildren(h("p", { class: "meta" }, [
              isRunning(detail.item.status) ? t("docker.noStatsYet") : t("docker.notRunning"),
            ]));
            return;
          }
          cpuHistory.push(stats.cpu);
          memHistory.push(stats.memoryPercent);
          if (cpuHistory.length > STATS_HISTORY) cpuHistory.shift();
          if (memHistory.length > STATS_HISTORY) memHistory.shift();
          detail.body.replaceChildren(h("div", { class: "docker-stats" }, [
            statCard("CPU", `${stats.cpu.toFixed(1)}%`, stats.cpu, cpuHistory),
            statCard(t("dashboard.memory"), `${formatBytes(stats.memory)} · ${stats.memoryPercent.toFixed(1)}%`, stats.memoryPercent, memHistory),
          ]));
        } catch (err) {
          if (current === tabToken) renderError(messageOf(err, t("docker.statsFailed")));
        }
      };
      refreshStats(token).then(() => poll(token, refreshStats));
    }

    function renderLogs(token) {
      const name = detail.item.name;
      let auto = true;
      const autoBox = h("input", { type: "checkbox" });
      autoBox.checked = true;
      const reload = h("button", { class: "btn-quiet", type: "button" }, [t("common.refresh")]);
      const count = h("span", { class: "meta" });
      const pre = h("div", { class: "docker-log", tabindex: "0" });
      const toolbar = h("div", { class: "docker-log-bar" }, [
        h("label", { class: "docker-auto" }, [autoBox, h("span", {}, [t("docker.autoRefresh")])]),
        reload,
        count,
      ]);
      detail.body.replaceChildren(toolbar, pre);

      const fetchLogs = async (current) => {
        try {
          const lines = await call("Docker", "Logs", name);
          if (current !== tabToken) return;
          const nearBottom = pre.scrollHeight - pre.scrollTop - pre.clientHeight < 40;
          pre.replaceChildren(...(lines || []).map((line) => h("div", { class: `docker-log-line${line.stream === "stderr" ? " err" : ""}` }, [
            line.time ? h("span", { class: "docker-log-time" }, [formatTime(line.time)]) : null,
            h("span", {}, [line.text]),
          ])));
          if (!lines || lines.length === 0) pre.append(h("div", { class: "meta" }, [t("docker.noLogs")]));
          count.textContent = lines && lines.length ? t("docker.recentLines", { n: lines.length }) : "";
          if (nearBottom) pre.scrollTop = pre.scrollHeight;
        } catch (err) {
          if (current === tabToken) count.textContent = messageOf(err, t("docker.logsFailed"));
        }
      };

      const start = async () => {
        await fetchLogs(token);
        if (token !== tabToken) return;
        pre.scrollTop = pre.scrollHeight;
        poll(token, async (current) => { if (auto) await fetchLogs(current); });
      };
      autoBox.addEventListener("change", () => { auto = autoBox.checked; });
      reload.addEventListener("click", () => fetchLogs(token));
      start();
    }

    refresh.addEventListener("click", () => load());
    paintSeg();
    await load();
  },
};
