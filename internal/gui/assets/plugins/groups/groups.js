import { avatar, call, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

export default {
  async mount(root) {
    const error = h("p", { class: "error" });
    const groupsEl = h("div", { class: "list" });
    const usersEl = h("div", { class: "checks" });
    const title = h("div", { class: "name" }, [t("groups.pick")]);
    const save = h("button", { class: "btn primary", type: "button" }, [t("common.save")]);
    const refresh = h("button", { class: "btn", type: "button" }, [t("common.refresh")]);
    const overlay = h("div", { class: "overlay" }, [h("div", { class: "spinner" })]);
    overlay.hidden = true;
    let groups = [];
    let users = [];
    let selected = "";
    const checked = new Set();

    root.append(
      h("div", { class: "groups-page" }, [
        h("div", { class: "page-head" }, [h("div", { class: "page-title" }, [h("h1", {}, [t("groups.title")]), h("p", { class: "page-sub" }, [t("groups.subtitle")])]), refresh]),
        error,
        h("div", { class: "split" }, [
          h("div", { class: "pane card-list" }, [groupsEl]),
          h("div", { class: "pane card pane-card" }, [h("h2", {}, [t("groups.members")]), title, usersEl, h("div", { class: "foot" }, [save])]),
        ]),
      ]),
      overlay,
    );

    function paintUsers() {
      const group = groups.find((item) => item.name === selected);
      title.textContent = group ? group.name : t("groups.pick");
      save.disabled = !group;
      usersEl.replaceChildren(...users.map((name) => {
        const box = h("input", { type: "checkbox" });
        box.checked = checked.has(name);
        box.addEventListener("change", () => {
          if (box.checked) checked.add(name);
          else checked.delete(name);
        });
        return h("label", { class: "item" }, [box, h("span", {}, [name])]);
      }));
    }

    function paintGroups() {
      groupsEl.replaceChildren(...groups.map((group) => {
        const row = h("button", { class: `item${group.name === selected ? " selected" : ""}`, type: "button" }, [
          avatar(group.name),
          h("span", { class: "name" }, [group.name]),
        ]);
        row.addEventListener("click", () => {
          selected = group.name;
          checked.clear();
          (group.users || []).forEach((name) => checked.add(name));
          paintGroups();
          paintUsers();
        });
        return row;
      }));
    }

    async function load() {
      overlay.hidden = true;
      overlay.hidden = false;
      refresh.disabled = true;
      refresh.textContent = t("common.refreshing");
      error.textContent = "";
      try {
        const page = await call("Groups", "Load");
        groups = page.groups || [];
        users = page.users || [];
        groups.sort((a, b) => a.name.localeCompare(b.name));
        users.sort((a, b) => a.localeCompare(b));
        if (!groups.some((group) => group.name === selected)) selected = groups[0]?.name || "";
        const group = groups.find((item) => item.name === selected);
        checked.clear();
        (group?.users || []).forEach((name) => checked.add(name));
        paintGroups();
        paintUsers();
      } catch (err) {
        groups = [];
        users = [];
        selected = "";
        paintGroups();
        paintUsers();
        error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        overlay.hidden = true;
        refresh.disabled = false;
        refresh.textContent = t("common.refresh");
      }
    }

    save.addEventListener("click", async () => {
      if (!selected) return;
      error.textContent = "";
      save.disabled = true;
      try {
        await call("Groups", "Save", selected, [...checked]);
        await load();
      } catch (err) {
        error.textContent = messageOf(err, t("common.saveFailed"));
        save.disabled = false;
      }
    });
    refresh.addEventListener("click", () => load());
    await load();
  },
};
