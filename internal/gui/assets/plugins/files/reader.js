import { call, h, messageOf } from "../../app.js";
import { t } from "../../prefs.js";

// The reader only opens books that live under the Books shelf. Everywhere else
// a click on a file name keeps its normal meaning: toggle the selection.
const BOOK_ROOT = "/home/Books/";
const BOOK_EXTENSIONS = new Set([".azw", ".azw3", ".epub", ".mobi", ".pdf", ".txt"]);
const FOLIATE_VIEW = "../../vendor/foliate/view.js";
const TEXT_BLOCK_LINES = 200;

const READER_CSS = `
  html { color-scheme: light dark; }
  p, li, blockquote, dd { line-height: 1.75; text-align: justify; hyphens: manual; }
  pre { white-space: pre-wrap !important; }
  [align="left"] { text-align: left; }
  [align="right"] { text-align: right; }
  [align="center"] { text-align: center; }
`;

function extensionOf(name) {
  return String(name || "").toLowerCase().match(/\.[^.]+$/)?.[0] || "";
}

export function isReadableBook(item) {
  return !item.isdir && String(item.path || "").startsWith(BOOK_ROOT) && BOOK_EXTENSIONS.has(extensionOf(item.name));
}

// Plain text books are often GBK or Big5, so UTF-8 is tried strictly first.
function decodeText(buffer) {
  for (const label of ["utf-8", "gb18030", "big5"]) {
    try {
      return new TextDecoder(label, { fatal: true }).decode(buffer);
    } catch (err) {
      // try the next encoding
    }
  }
  return new TextDecoder("utf-8").decode(buffer);
}

function flattenToc(items, depth = 0, out = []) {
  for (const item of items || []) {
    const label = String(item.label || "").trim();
    if (item.href && label) out.push({ label: `${"　".repeat(depth)}${label}`, href: item.href });
    flattenToc(item.subitems, depth + 1, out);
  }
  return out;
}

export function createBookReader() {
  let requestID = 0;
  let view = null;
  let task = null;
  let abort = null;
  let trigger = null;
  let storageKey = "";
  let tocHrefs = [];

  const title = h("span", { class: "image-preview-title" });
  const toc = h("select", { class: "book-toc", "aria-label": t("reader.toc") });
  const flow = h("button", { class: "btn-quiet book-flow", type: "button" }, [t("reader.scroll")]);
  const closeButton = h("button", { class: "image-preview-close", type: "button", "aria-label": t("reader.close") }, ["×"]);
  const message = h("p", { class: "image-preview-message book-message", role: "status", "aria-live": "polite" });
  const content = h("div", { class: "book-content" });
  const prev = h("button", { class: "btn-quiet book-nav", type: "button", "aria-label": t("reader.prev") }, [t("reader.prevButton")]);
  const next = h("button", { class: "btn-quiet book-nav", type: "button", "aria-label": t("reader.next") }, [t("reader.nextButton")]);
  const progress = h("span", { class: "book-progress" });
  const footer = h("div", { class: "book-footer" }, [prev, progress, next]);
  toc.hidden = true;
  flow.hidden = true;
  footer.hidden = true;

  const back = h("div", { class: "image-preview-back book-back", role: "dialog", "aria-modal": "true", "aria-label": t("reader.dialog") }, [
    h("div", { class: "image-preview-panel book-panel" }, [
      h("div", { class: "image-preview-header" }, [title, h("div", { class: "book-tools" }, [toc, flow, closeButton])]),
      h("div", { class: "book-stage" }, [content, message]),
      footer,
    ]),
  ]);
  back.hidden = true;

  function showMessage(text, isError) {
    message.classList.toggle("is-error", Boolean(isError));
    message.textContent = text;
    message.hidden = !text;
  }

  const onKey = (event) => {
    if (back.hidden) return;
    if (event.key === "Escape") {
      close();
    } else if (view && (event.key === "ArrowLeft" || event.key === "PageUp")) {
      event.preventDefault();
      view.goLeft();
    } else if (view && (event.key === "ArrowRight" || event.key === "PageDown")) {
      event.preventDefault();
      view.goRight();
    }
  };

  // Drops whatever is on screen and cancels any request still in flight.
  function reset() {
    task?.cancel?.();
    task = null;
    abort?.abort();
    abort = null;
    if (view) {
      try { view.close(); } catch (err) { /* half-opened book */ }
      view.remove();
      view = null;
    }
    content.replaceChildren();
    tocHrefs = [];
    toc.replaceChildren();
    toc.hidden = true;
    flow.hidden = true;
    flow.textContent = t("reader.scroll");
    footer.hidden = true;
    progress.textContent = "";
    showMessage("");
  }

  function close() {
    requestID += 1;
    reset();
    document.removeEventListener("keydown", onKey);
    back.hidden = true;
    const from = trigger;
    trigger = null;
    if (from?.isConnected) from.focus();
  }

  function showText(buffer) {
    const lines = decodeText(buffer).replace(/\r\n?/g, "\n").split("\n");
    const text = h("div", { class: "book-text", tabindex: "0" });
    // Long novels are split into blocks the browser can skip while off screen.
    for (let i = 0; i < lines.length; i += TEXT_BLOCK_LINES) {
      text.append(h("div", { class: "book-text-block" }, [lines.slice(i, i + TEXT_BLOCK_LINES).join("\n")]));
    }
    content.replaceChildren(text);
    showMessage("");
    text.focus();
  }

  async function showBook(buffer, item, requestNo) {
    await import(FOLIATE_VIEW);
    if (requestNo !== requestID) return;
    const file = new File([buffer], item.name);
    const book = document.createElement("foliate-view");
    view = book;
    content.replaceChildren(book);

    book.addEventListener("load", (event) => {
      // Keys pressed inside the book iframe never reach the document.
      event.detail?.doc?.addEventListener("keydown", onKey);
    });
    book.addEventListener("relocate", (event) => {
      const detail = event.detail || {};
      const fraction = Number(detail.fraction);
      progress.textContent = Number.isFinite(fraction) ? `${Math.round(fraction * 100)}%` : "";
      const index = tocHrefs.indexOf(detail.tocItem?.href);
      if (index >= 0) toc.value = String(index);
      if (typeof detail.cfi === "string" && storageKey) {
        try { localStorage.setItem(storageKey, detail.cfi); } catch (err) { /* storage full or blocked */ }
      }
    });

    await book.open(file);
    if (requestNo !== requestID) return;
    book.renderer?.setStyles?.(READER_CSS);

    const entries = flattenToc(book.book?.toc);
    tocHrefs = entries.map((entry) => entry.href);
    toc.replaceChildren(...entries.map((entry, index) => h("option", { value: String(index) }, [entry.label])));
    toc.hidden = entries.length === 0;
    flow.hidden = Boolean(book.isFixedLayout);
    footer.hidden = false;

    let last = null;
    try { last = localStorage.getItem(storageKey); } catch (err) { /* ignore */ }
    try {
      await book.init({ lastLocation: last || undefined, showTextStart: false });
    } catch (err) {
      if (!last) throw err;
      await book.init({ showTextStart: false });
    }
    if (requestNo !== requestID) return;
    showMessage("");
    book.focus();
  }

  async function open(item, openedFrom) {
    const requestNo = ++requestID;
    reset();
    trigger = openedFrom || null;
    storageKey = `hamster.book.${item.path}`;
    title.textContent = item.name;
    showMessage(t("reader.loading"));
    back.hidden = false;
    document.addEventListener("keydown", onKey);
    closeButton.focus();

    try {
      task = call("Files", "BookPreviewURL", item.path);
      const url = await task;
      if (requestNo !== requestID) return;
      task = null;
      abort = new AbortController();
      const response = await fetch(url, { signal: abort.signal });
      if (!response.ok) throw new Error(t("reader.httpFailed", { status: response.status }));
      const buffer = await response.arrayBuffer();
      if (requestNo !== requestID) return;
      if (extensionOf(item.name) === ".txt") showText(buffer);
      else await showBook(buffer, item, requestNo);
    } catch (err) {
      if (requestNo !== requestID) return;
      console.error(err);
      if (view) {
        try { view.close(); } catch (closeErr) { /* half-opened book */ }
        view.remove();
        view = null;
      }
      content.replaceChildren();
      footer.hidden = true;
      toc.hidden = true;
      flow.hidden = true;
      showMessage(messageOf(err, t("reader.unreadable")), true);
    }
  }

  toc.addEventListener("change", () => {
    const href = tocHrefs[Number(toc.value)];
    if (href && view) view.goTo(href).catch((err) => console.error(err));
  });
  flow.addEventListener("click", () => {
    if (!view?.renderer) return;
    const scrolled = view.renderer.getAttribute("flow") === "scrolled";
    view.renderer.setAttribute("flow", scrolled ? "paginated" : "scrolled");
    flow.textContent = scrolled ? t("reader.scroll") : t("reader.paged");
  });
  prev.addEventListener("click", () => view?.goLeft());
  next.addEventListener("click", () => view?.goRight());
  closeButton.addEventListener("click", close);
  back.addEventListener("click", (event) => {
    if (event.target === back) close();
  });

  return { element: back, open, close };
}
