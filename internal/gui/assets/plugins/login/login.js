import { call, getState, h, messageOf, setState } from "../../app.js";
import { t } from "../../prefs.js";

export default {
  async mount(root) {
    const state = getState();
    const conn = state.connection || {};
    const host = h("input", { type: "text", value: conn.host || "", placeholder: t("login.hostPlaceholder") });
    const port = h("input", { type: "text", value: String(conn.port || 5001), placeholder: "5001" });
    const https = h("input", { type: "checkbox" });
    https.checked = conn.https !== false;
    const trust = h("input", { type: "checkbox" });
    trust.checked = !!conn.trustInvalidCertificates;
    const remember = h("input", { type: "checkbox" });
    remember.checked = !!conn.remember;
    const rememberCredentials = h("input", { type: "checkbox" });
    rememberCredentials.checked = true;
    const credentialsHint = h("p", { class: "caption credentials-hint" });
    const updateCredentialsHint = () => {
      credentialsHint.textContent = https.checked
        ? t("login.hintHttps")
        : t("login.hintHttp");
      credentialsHint.classList.toggle("insecure", !https.checked);
    };
    updateCredentialsHint();
    https.addEventListener("change", updateCredentialsHint);
    const username = h("input", { type: "text", placeholder: t("login.usernamePlaceholder"), autocomplete: "username" });
    const password = h("input", { type: "password", placeholder: t("login.passwordPlaceholder"), autocomplete: "current-password" });
    const error = h("p", { class: "error" }, [state.error || ""]);
    const button = h("button", { class: "btn primary", type: "submit" }, [t("login.submit")]);

    const form = h("form", { class: "card login-card" }, [
      h("h1", {}, ["Hamster"]),
      h("p", { class: "hint" }, [t("login.subtitle")]),
      h("div", { class: "login-grid" }, [
        h("label", {}, ["Host"]), host,
        h("label", {}, ["Port"]), port,
        h("label", {}, ["HTTPS"]), https,
        h("label", {}, [t("login.trust")]), trust,
        h("label", {}, [t("login.rememberHost")]), remember,
        h("label", {}, [t("login.rememberCredentials")]), rememberCredentials,
        h("label", {}, [t("login.username")]), username,
        h("label", {}, [t("login.password")]), password,
      ]),
      credentialsHint,
      error,
      button,
    ]);

    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      button.disabled = true;
      button.textContent = t("login.submitting");
      error.textContent = "";
      const parsed = Number.parseInt(port.value.trim(), 10);
      try {
        const next = await call("Session", "Login", username.value, password.value, {
          host: host.value.trim(),
          port: Number.isFinite(parsed) ? parsed : 5001,
          https: https.checked,
          trustInvalidCertificates: trust.checked,
          remember: remember.checked,
          rememberCredentials: rememberCredentials.checked,
        });
        if (!next.loggedIn) {
          error.textContent = next.error || t("login.failed");
          button.disabled = false;
          button.textContent = t("login.submit");
          return;
        }
        await setState(next);
      } catch (err) {
        error.textContent = messageOf(err, t("login.failed"));
        button.disabled = false;
        button.textContent = t("login.submit");
      }
    });
    const appIcon = h("img", {
      class: "login-brand-mark",
      src: "app-icon.png",
      alt: "Hamster",
    });
    root.append(appIcon, form);
    let credentialChoiceChanged = false;
    rememberCredentials.addEventListener("change", () => { credentialChoiceChanged = true; });
    try {
      const saved = await call("Session", "LoadCredentials");
      if (saved?.saved) {
        if (!username.value) username.value = saved.username || "";
        if (!password.value) password.value = saved.password || "";
        if (!credentialChoiceChanged) rememberCredentials.checked = true;
      }
      if (saved?.error && !error.textContent) error.textContent = saved.error;
    } catch (err) {
      if (!error.textContent) error.textContent = messageOf(err, t("login.credentialsFailed"));
    }
    if (username.value) password.focus();
    else host.focus();
  },
};
