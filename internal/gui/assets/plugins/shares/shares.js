import { call, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

const modes = [
  { id: "local_user", label: "shares.user" },
  { id: "local_group", label: "shares.group" },
];

export default {
  async mount(root) {
    const error = h("p", { class: "error" });
    const account = h("select");
    const sharesEl = h("div");
    const refresh = h("button", { class: "btn", type: "button" }, [t("common.refresh")]);
    const overlay = h("div", { class: "overlay" }, [h("div", { class: "spinner" })]);
    overlay.hidden = true;
    let mode = "local_user";
    let page = { shares: [], users: [], groups: [] };
    const seg = h("div", { class: "seg" });

    root.append(
      h("div", { class: "shares-page" }, [
        h("div", { class: "page-head" }, [
          h("div", { class: "page-title" }, [h("h1", {}, [t("shares.title")]), h("p", { class: "page-sub" }, [t("shares.subtitle")])]),
          h("div", { class: "actions" }, [seg, refresh]),
        ]),
        error,
        h("div", { class: "split" }, [
          h("div", { class: "pane card pane-card" }, [h("h2", {}, [t("shares.account")]), account]),
          h("div", { class: "pane card pane-card" }, [h("h2", {}, [t("shares.folders")]), sharesEl]),
        ]),
      ]),
      overlay,
    );

    function paintSeg() {
      seg.replaceChildren(...modes.map((item) => {
        const button = h("button", { type: "button", class: item.id === mode ? "on" : "" }, [t(item.label)]);
        button.addEventListener("click", () => {
          mode = item.id;
          paintSeg();
          paintAccounts("");
          sharesEl.replaceChildren();
        });
        return button;
      }));
    }

    function names() {
      return mode === "local_user" ? page.users || [] : page.groups || [];
    }

    function paintAccounts(selected) {
      const options = [h("option", { value: "" }, [t("shares.choose")])];
      [...names()].sort((a, b) => a.localeCompare(b)).forEach((name) => {
        const option = h("option", { value: name }, [name]);
        if (name === selected) option.selected = true;
        options.push(option);
      });
      account.replaceChildren(...options);
    }

    async function paintPermissions() {
      const who = account.value;
      sharesEl.replaceChildren();
      if (!who) return;
      overlay.hidden = false;
      error.textContent = "";
      try {
        const perms = await call("Shares", "Permissions", mode, who) || {};
        const rows = [...(page.shares || [])].sort((a, b) => a.name.localeCompare(b.name));
        sharesEl.replaceChildren(...rows.map((share) => {
          const current = perms[share.name] || "na";
          const picker = h("div", { class: "seg" });
          ["rw", "ro", "na"].forEach((value) => {
            const button = h("button", { type: "button", class: value === current ? "on" : "" }, [value.toUpperCase()]);
            button.addEventListener("click", async () => {
              picker.querySelectorAll("button").forEach((node) => node.classList.toggle("on", node === button));
              try {
                await call("Shares", "Set", share.name, mode, who, value);
              } catch {
                /* write failures stay quiet, matching the original client */
              }
            });
            picker.append(button);
          });
          return h("div", { class: "share-row" }, [
            h("div", {}, [h("div", { class: "name" }, [share.name]), share.volPath ? h("div", { class: "meta" }, [share.volPath]) : null]),
            picker,
          ]);
        }));
      } catch (err) {
        error.textContent = messageOf(err, t("shares.permFailed"));
      } finally {
        overlay.hidden = true;
      }
    }

    async function load() {
      overlay.hidden = false;
      refresh.disabled = true;
      refresh.textContent = t("common.refreshing");
      error.textContent = "";
      try {
        page = await call("Shares", "Load");
        paintAccounts("");
        sharesEl.replaceChildren();
      } catch (err) {
        page = { shares: [], users: [], groups: [] };
        paintAccounts("");
        error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        overlay.hidden = true;
        refresh.disabled = false;
        refresh.textContent = t("common.refresh");
      }
    }

    account.addEventListener("change", () => paintPermissions());
    refresh.addEventListener("click", () => load());
    paintSeg();
    await load();
  },
};
