import { avatar, call, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

export default {
  async mount(root) {
    const error = h("p", { class: "error" });
    const list = h("div", { class: "list card-list" });
    const refresh = h("button", { class: "btn", type: "button" }, [t("common.refresh")]);
    const create = h("button", { class: "btn primary", type: "button" }, [t("users.new")]);
    const overlay = h("div", { class: "overlay" }, [h("div", { class: "spinner" })]);
    overlay.hidden = true;
    root.append(
      h("div", { class: "users" }, [
        h("div", { class: "page-head" }, [h("div", { class: "page-title" }, [h("h1", {}, [t("users.title")]), h("p", { class: "page-sub" }, [t("users.subtitle")])]), h("div", { class: "actions" }, [create, refresh])]),
        error,
        list,
      ]),
      overlay,
    );

    async function load() {
      overlay.hidden = false;
      refresh.disabled = true;
      refresh.textContent = t("common.refreshing");
      error.textContent = "";
      try {
        const users = (await call("Users", "List")) || [];
        users.sort((a, b) => a.name.localeCompare(b.name));
        list.replaceChildren(...users.map((user) => h("div", { class: "item" }, [
          avatar(user.name),
          h("div", { class: "grow" }, [
            h("div", { class: "name" }, [user.name]),
            user.description ? h("div", { class: "meta" }, [user.description]) : null,
            user.email ? h("div", { class: "meta" }, [user.email]) : null,
          ]),
          user.disabled ? h("span", { class: "badge" }, [t("users.disabled")]) : null,
          h("button", { class: "btn-danger", type: "button", onclick: () => remove(user.name) }, [t("common.delete")]),
        ])));
      } catch (err) {
        error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        overlay.hidden = true;
        refresh.disabled = false;
        refresh.textContent = t("common.refresh");
      }
    }

    async function remove(name) {
      error.textContent = "";
      try {
        await call("Users", "Delete", name);
        await load();
      } catch (err) {
        error.textContent = messageOf(err, t("common.deleteFailed"));
      }
    }

    create.addEventListener("click", () => {
      const name = h("input", { type: "text" });
      const password = h("input", { type: "password" });
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const ok = h("button", { class: "btn primary", type: "submit" }, [t("users.create")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("form", { class: "sheet" }, [
          h("h2", {}, [t("users.newUser")]),
          h("label", { class: "field" }, [h("span", {}, [t("users.username")]), name]),
          h("label", { class: "field" }, [h("span", {}, [t("users.password")]), password]),
          h("div", { class: "actions" }, [cancel, ok]),
        ]),
      ]);
      cancel.addEventListener("click", () => sheet.remove());
      sheet.querySelector("form").addEventListener("submit", async (event) => {
        event.preventDefault();
        if (!name.value.trim() || !password.value) return;
        ok.disabled = true;
        try {
          await call("Users", "Create", name.value, password.value);
          sheet.remove();
          await load();
        } catch (err) {
          error.textContent = messageOf(err, t("users.createFailed"));
          ok.disabled = false;
        }
      });
      root.append(sheet);
      name.focus();
    });
    refresh.addEventListener("click", () => load());
    await load();
  },
};
