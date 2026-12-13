import { call, formatBytes, h, isCancel, messageOf, on } from "../../app.js";
import { t } from "../../prefs.js";
import { onTransferChange, trackTransfer, transferBusy } from "../../transfer-dock.js";
import { createBookReader, isReadableBook } from "./reader.js";

function formatModified(value) {
  const seconds = Number(value);
  if (!Number.isFinite(seconds) || seconds <= 0) return "–";
  const date = new Date(seconds * 1000);
  const pad = (part) => String(part).padStart(2, "0");
  return `${date.getFullYear()}.${pad(date.getMonth() + 1)}.${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fileExtension(item) {
  return item.name.toLowerCase().match(/\.[^.]+$/)?.[0] || "";
}

function typeLabel(item) {
  if (item.isdir) return t("files.folder");
  const extension = fileExtension(item).slice(1);
  return extension ? t("files.typeExt", { ext: extension.toUpperCase() }) : t("files.file");
}

function fileSymbol(isDirectory) {
  const icon = h("span", {
    class: `file-symbol ${isDirectory ? "folder" : "regular-file"}`,
    "aria-hidden": "true",
  });
  if (isDirectory) {
    icon.innerHTML = '<svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg"><path class="folder-back" d="M3.5 8.5V6.8c0-.9.7-1.6 1.6-1.6h4l2.1 2.1H19c.9 0 1.6.7 1.6 1.6v.5H3.5Z"/><path class="folder-front" d="M3.4 9.1h17.1l-1.4 8.7a1.8 1.8 0 0 1-1.8 1.5H5.4a1.8 1.8 0 0 1-1.8-1.5l-1.1-7.6a.95.95 0 0 1 .9-1.1Z"/></svg>';
  } else {
    icon.textContent = "📄";
  }
  return icon;
}

const IMAGE_EXTENSIONS = new Set([".apng", ".avif", ".bmp", ".gif", ".heic", ".heif", ".jpeg", ".jpg", ".png", ".tif", ".tiff", ".webp"]);
const VIDEO_EXTENSIONS = new Set([".3g2", ".3gp", ".avi", ".flv", ".m2ts", ".m4v", ".mkv", ".mov", ".mp4", ".mpeg", ".mpg", ".mts", ".ogv", ".ts", ".webm", ".wmv"]);

function isPreviewableImage(item) {
  return !item.isdir && IMAGE_EXTENSIONS.has(fileExtension(item));
}

function isPreviewableVideo(item) {
  return !item.isdir && VIDEO_EXTENSIONS.has(fileExtension(item));
}

function isPreviewableMedia(item) {
  return isPreviewableImage(item) || isPreviewableVideo(item);
}

function pathStack(path) {
  const parts = String(path || "/").split("/").filter(Boolean);
  const paths = ["/"];
  let current = "";
  for (const part of parts) {
    current += `/${part}`;
    paths.push(current);
  }
  return paths;
}

// Folder size cache. It lives at module level so it survives leaving and
// re-entering the Files page, and it is gone when the app quits.
const FOLDER_SIZE_TTL = 5 * 60 * 1000;
const folderSizeCache = new Map();

// Drops the cached size of a path, its ancestors (their totals change when
// something inside changes) and its descendants.
function invalidateFolderSizes(path) {
  const target = String(path || "").replace(/\/+$/, "");
  for (const key of [...folderSizeCache.keys()]) {
    if (target === "" || key === target || key.startsWith(`${target}/`) || target.startsWith(`${key}/`)) {
      folderSizeCache.delete(key);
    }
  }
}

export default {
  unmount() {
    this.generation = (this.generation || 0) + 1;
    document.querySelector("#shell")?.removeAttribute("data-file-drop-target");
    this.stopListening?.();
    this.stopDropListening?.();
    this.stopTransferWatch?.();
    this.stopTransferWatch = null;
    // Upload and download are owned by the window shelf and keep running.
    // Page work (rename, delete, move, new folder) does not.
    this.inflight?.cancel?.();
    this.previewTask?.cancel?.();
    this.bookReader?.close();
    this.bookReader = null;
    this.stopThumbnailScan?.();
    for (const task of this.thumbnailTasks || []) task.cancel?.();
    this.thumbnailTasks?.clear();
    for (const task of this.sizeTasks || []) task.cancel?.();
    this.sizeTasks?.clear();
    this.sizeTasks = null;
    this.thumbnailQueue?.splice(0);
    if (this.previewKeyHandler) document.removeEventListener("keydown", this.previewKeyHandler);
    this.previewTask = null;
    this.previewKeyHandler = null;
    this.stopThumbnailScan = null;
    this.thumbnailTasks = null;
    this.thumbnailQueue = null;
  },
  async mount(root, options = {}) {
    document.querySelector("#shell")?.setAttribute("data-file-drop-target", "");
    const stack = pathStack(options.path || "/");
    const selected = new Set();
    let items = [];
    let transferring = false;
    let loadGeneration = 0;
    let viewMode = "list";
    let sortBy = "modifiedAt";
    let sortDirection = -1;
    const sizeTasks = new Set();
    let sizeGeneration = 0;
    this.sizeTasks = sizeTasks;

    const error = h("p", { class: "error" });
    const pathLabel = h("div", { class: "file-path-label" }, ["/"]);
    const pathbar = h("div", { class: "file-pathbar" });
    const back = h("button", { class: "file-back", type: "button", "aria-label": t("files.back") }, ["‹"]);
    pathbar.append(back, pathLabel);
    pathbar.hidden = true;

    const generation = this.generation || 0;
    const stillHere = () => (this.generation || 0) === generation;
    let ownsTransfer = 0;

    const heading = h("h1", { class: "file-title" }, [t("files.all")]);
    const countLabel = h("span", { class: "file-count" }, [t("files.count", { n: 0 })]);
    const listToggle = h("button", { class: "file-view-toggle active", type: "button", "aria-label": t("files.listView"), "aria-pressed": "true" }, ["☷"]);
    const gridToggle = h("button", { class: "file-view-toggle", type: "button", "aria-label": t("files.gridView"), "aria-pressed": "false" }, ["▦"]);

    const newFolder = h("button", { class: "file-action", type: "button" }, [t("files.newFolder")]);
    const upload = h("button", { class: "file-action", type: "button" }, [t("files.upload")]);
    const uploadFolder = h("button", { class: "file-action", type: "button" }, [t("files.uploadFolder")]);
    const download = h("button", { class: "file-action", type: "button" }, [t("files.download")]);
    const rename = h("button", { class: "file-action", type: "button" }, [t("files.rename")]);
    const move = h("button", { class: "file-action", type: "button" }, [t("files.move")]);
    const del = h("button", { class: "file-action file-action-danger", type: "button" }, [t("files.delete")]);
    const refresh = h("button", { class: "file-action", type: "button" }, [t("files.refresh")]);
    const overlay = h("div", { class: "overlay" }, [h("div", { class: "spinner" })]);
    overlay.hidden = true;

    const masterCheckbox = h("input", { type: "checkbox", "aria-label": t("files.selectAll") });
    const tableBody = h("div", { class: "file-table-body" });
    const grid = h("div", { class: "file-grid" });

    function setSort(key) {
      if (sortBy === key) sortDirection *= -1;
      else {
        sortBy = key;
        sortDirection = key === "modifiedAt" ? -1 : 1;
      }
      paint();
    }

    function sortButton(key, label) {
      const button = h("button", { class: "file-sort", type: "button", "data-sort": key });
      button.addEventListener("click", () => setSort(key));
      button.dataset.label = label;
      return button;
    }

    const nameSort = sortButton("name", t("files.name"));
    const sizeSort = sortButton("size", t("files.size"));
    const typeSort = sortButton("type", t("files.type"));
    const modifiedSort = sortButton("modifiedAt", t("files.modified"));
    const tableHeader = h("div", { class: "file-row file-table-header" }, [
      h("div", { class: "file-cell file-select-cell" }, [masterCheckbox]),
      h("div", { class: "file-cell file-name-heading" }, [nameSort]),
      h("div", { class: "file-cell" }, [t("files.pool")]),
      h("div", { class: "file-cell" }, [sizeSort]),
      h("div", { class: "file-cell" }, [typeSort]),
      h("div", { class: "file-cell" }, [modifiedSort]),
    ]);
    const table = h("div", { class: "file-table" }, [tableHeader, tableBody]);
    grid.hidden = true;

    const empty = h("div", { class: "file-empty" }, [t("files.empty")]);
    empty.hidden = true;
    const savedNote = h("p", { class: "caption file-saved-note" });

    const previewTitle = h("span", { class: "image-preview-title" });
    const previewClose = h("button", { class: "image-preview-close", type: "button", "aria-label": t("files.closePreview") }, ["×"]);
    const previewMessage = h("p", { class: "image-preview-message", role: "status", "aria-live": "polite" }, [t("files.mediaLoading")]);
    const previewImage = h("img", { class: "image-preview-image", alt: "" });
    const previewVideo = h("video", {
      class: "image-preview-video",
      controls: true,
      playsinline: true,
      preload: "metadata",
    });
    previewImage.hidden = true;
    previewVideo.hidden = true;
    const previewStage = h("div", { class: "image-preview-stage" }, [previewMessage, previewImage, previewVideo]);
    const previewBack = h("div", { class: "image-preview-back", role: "dialog", "aria-modal": "true", "aria-label": t("files.mediaPreview") }, [
      h("div", { class: "image-preview-panel" }, [
        h("div", { class: "image-preview-header" }, [previewTitle, previewClose]),
        previewStage,
      ]),
    ]);
    previewBack.hidden = true;

    const page = h("div", { id: "files-drop-target", class: "files", "data-file-drop-target": true }, [
      h("div", { class: "file-sticky" }, [
        h("div", { class: "file-heading" }, [
          h("div", { class: "file-heading-main" }, [heading]),
          h("div", { class: "file-heading-right" }, [
            countLabel,
            h("div", { class: "file-view-switcher", role: "group", "aria-label": t("files.viewSwitcher") }, [listToggle, gridToggle]),
          ]),
        ]),
        h("div", { class: "file-toolbar" }, [
          h("div", { class: "file-actions" }, [
            newFolder, upload, uploadFolder,
            h("span", { class: "file-action-sep", "aria-hidden": "true" }),
            download, rename, move, del,
            h("span", { class: "file-action-sep", "aria-hidden": "true" }),
            refresh,
          ]),
        ]),
        pathbar,
      ]),
      error,
      table,
      grid,
      empty,
      savedNote,
    ]);
    const bookReader = createBookReader();
    this.bookReader = bookReader;
    root.append(page, overlay, previewBack, bookReader.element);

    let previewRequest = 0;
    let previewTask = null;
    let previewTrigger = null;

    const closePreview = () => {
      previewRequest += 1;
      previewTask?.cancel?.();
      previewTask = null;
      this.previewTask = null;
      previewImage.onload = null;
      previewImage.onerror = null;
      previewImage.removeAttribute("src");
      previewImage.hidden = true;
      previewVideo.pause();
      previewVideo.onloadedmetadata = null;
      previewVideo.onerror = null;
      previewVideo.removeAttribute("src");
      previewVideo.load();
      previewVideo.hidden = true;
      previewBack.hidden = true;
      const trigger = previewTrigger;
      previewTrigger = null;
      if (trigger?.isConnected) trigger.focus();
    };

    const showPreview = async (item, trigger) => {
      const requestID = ++previewRequest;
      const isVideo = isPreviewableVideo(item);
      previewTrigger = trigger;
      previewTitle.textContent = item.name;
      previewMessage.classList.remove("is-error");
      previewMessage.textContent = isVideo ? t("files.videoLoading") : t("files.imageLoading");
      previewMessage.hidden = false;
      previewImage.hidden = true;
      previewVideo.pause();
      previewVideo.onloadedmetadata = null;
      previewVideo.onerror = null;
      previewVideo.removeAttribute("src");
      previewVideo.hidden = true;
      previewVideo.load();
      previewBack.hidden = false;
      previewClose.focus();

      try {
        const task = call("Files", isVideo ? "VideoPreviewURL" : "PreviewImage", item.path);
        previewTask = task;
        this.previewTask = task;
        const source = await task;
        if (requestID !== previewRequest) return;
        if (isVideo) {
          previewVideo.onloadedmetadata = () => {
            if (requestID === previewRequest) previewMessage.hidden = true;
          };
          previewVideo.onerror = () => {
            if (requestID !== previewRequest) return;
            previewVideo.hidden = true;
            previewMessage.classList.add("is-error");
            previewMessage.textContent = t("files.videoUnsupported");
            previewMessage.hidden = false;
          };
          previewVideo.hidden = false;
          previewVideo.src = source;
          previewVideo.load();
        } else {
          previewImage.alt = item.name;
          previewImage.onload = () => {
            if (requestID !== previewRequest) return;
            previewMessage.hidden = true;
            previewImage.hidden = false;
          };
          previewImage.onerror = () => {
            if (requestID !== previewRequest) return;
            previewImage.hidden = true;
            previewMessage.classList.add("is-error");
            previewMessage.textContent = t("files.imageBroken");
            previewMessage.hidden = false;
          };
          previewImage.src = source;
        }
      } catch (err) {
        if (requestID !== previewRequest) return;
        previewMessage.classList.add("is-error");
        previewMessage.textContent = messageOf(err, isVideo ? t("files.videoFailed") : t("files.imageFailed"));
      } finally {
        if (requestID === previewRequest) {
          previewTask = null;
          this.previewTask = null;
        }
      }
    };

    previewClose.addEventListener("click", closePreview);
    previewBack.addEventListener("click", (event) => {
      if (event.target === previewBack) closePreview();
    });
    this.previewKeyHandler = (event) => {
      if (event.key === "Escape" && !previewBack.hidden) closePreview();
    };
    document.addEventListener("keydown", this.previewKeyHandler);

    const thumbnailCache = new Map();
    const thumbnailItems = new WeakMap();
    const thumbnailQueue = [];
    const thumbnailTasks = new Set();
    const thumbnailConcurrency = 3;
    let activeThumbnailRequests = 0;
    let thumbnailScanFrame = 0;
    const thumbnailScrollRoot = document.querySelector("#view");

    const applyThumbnail = (image, source) => {
      const fallback = image.parentElement?.querySelector(".file-thumbnail-placeholder");
      image.onload = () => {
        image.hidden = false;
        if (fallback) fallback.hidden = true;
      };
      image.onerror = () => {
        image.hidden = true;
        if (fallback) {
          fallback.textContent = t("files.noThumb");
          fallback.hidden = false;
        }
      };
      image.src = source;
    };

    const compactThumbnail = (source, item) => {
      const extension = fileExtension(item);
      let animatedPNG = false;
      if (extension === ".png" && source.startsWith("data:")) {
        try {
          animatedPNG = atob(source.slice(source.indexOf(",") + 1)).includes("acTL");
        } catch {
          animatedPNG = false;
        }
      }
      if ([".apng", ".gif", ".webp"].includes(extension) || animatedPNG) {
        return Promise.resolve(source);
      }
      return new Promise((resolve) => {
        const original = new Image();
        original.onload = () => {
          try {
            const scale = Math.min(1, 480 / original.naturalWidth, 320 / original.naturalHeight);
            if (scale >= 1) return resolve(source);
            const canvas = document.createElement("canvas");
            canvas.width = Math.max(1, Math.round(original.naturalWidth * scale));
            canvas.height = Math.max(1, Math.round(original.naturalHeight * scale));
            const context = canvas.getContext("2d");
            if (!context) return resolve(source);
            context.drawImage(original, 0, 0, canvas.width, canvas.height);
            const compact = canvas.toDataURL("image/webp", 0.78);
            resolve(compact.startsWith("data:image/webp,") ? compact : source);
          } catch {
            resolve(source);
          }
        };
        original.onerror = () => resolve(source);
        original.src = source;
      });
    };

    const rememberThumbnail = (path, source) => {
      thumbnailCache.delete(path);
      thumbnailCache.set(path, source);
      if (thumbnailCache.size > 12) thumbnailCache.delete(thumbnailCache.keys().next().value);
    };

    const processThumbnailQueue = () => {
      while (activeThumbnailRequests < thumbnailConcurrency && thumbnailQueue.length) {
        const { image, item } = thumbnailQueue.shift();
        if (!image.isConnected || grid.hidden) {
          if (image.isConnected) image.dataset.thumbnailState = "idle";
          continue;
        }
        const cached = thumbnailCache.get(item.path);
        if (cached) {
          image.dataset.thumbnailState = "loaded";
          applyThumbnail(image, cached);
          continue;
        }

        image.dataset.thumbnailState = "loading";
        const fallback = image.parentElement?.querySelector(".file-thumbnail-placeholder");
        if (fallback) fallback.textContent = t("common.loading");
        const task = call("Files", "Thumbnail", item.path);
        thumbnailTasks.add(task);
        activeThumbnailRequests += 1;
        task.then(async (source) => {
          const compact = await compactThumbnail(source, item);
          rememberThumbnail(item.path, compact);
          if (image.isConnected) {
            image.dataset.thumbnailState = "loaded";
            applyThumbnail(image, compact);
          }
        }).catch((err) => {
          if (image.isConnected) {
            image.dataset.thumbnailState = "failed";
            const fallback = image.parentElement?.querySelector(".file-thumbnail-placeholder");
            if (fallback) fallback.textContent = messageOf(err, t("files.noThumb"));
          }
        }).finally(() => {
          thumbnailTasks.delete(task);
          activeThumbnailRequests -= 1;
          processThumbnailQueue();
        });
      }
    };

    const queueThumbnail = (image, item) => {
      if (image.dataset.thumbnailState !== "idle") return;
      const cached = thumbnailCache.get(item.path);
      if (cached) {
        image.dataset.thumbnailState = "loaded";
        applyThumbnail(image, cached);
        return;
      }
      image.dataset.thumbnailState = "queued";
      thumbnailQueue.push({ image, item });
      processThumbnailQueue();
    };

    const scanNearbyThumbnails = () => {
      if (viewMode !== "grid" || grid.hidden || !thumbnailScrollRoot) return;
      const viewport = thumbnailScrollRoot.getBoundingClientRect();
      const margin = 280;
      for (const image of grid.querySelectorAll(".file-thumbnail[data-thumbnail-state=\"idle\"]")) {
        const bounds = image.parentElement?.getBoundingClientRect();
        if (!bounds || bounds.bottom < viewport.top - margin || bounds.top > viewport.bottom + margin) continue;
        const item = thumbnailItems.get(image);
        if (item) queueThumbnail(image, item);
      }
    };

    const scheduleThumbnailScan = () => {
      if (thumbnailScanFrame) return;
      thumbnailScanFrame = requestAnimationFrame(() => {
        thumbnailScanFrame = 0;
        scanNearbyThumbnails();
      });
    };

    thumbnailScrollRoot?.addEventListener("scroll", scheduleThumbnailScan, { passive: true });
    window.addEventListener("resize", scheduleThumbnailScan, { passive: true });
    this.stopThumbnailScan = () => {
      thumbnailScrollRoot?.removeEventListener("scroll", scheduleThumbnailScan);
      window.removeEventListener("resize", scheduleThumbnailScan);
      if (thumbnailScanFrame) cancelAnimationFrame(thumbnailScanFrame);
      thumbnailScanFrame = 0;
    };
    this.thumbnailTasks = thumbnailTasks;
    this.thumbnailQueue = thumbnailQueue;

    function current() {
      return stack[stack.length - 1];
    }

    function sortedItems() {
      return [...items].sort((a, b) => {
        if (a.isdir !== b.isdir) return a.isdir ? -1 : 1;
        let result = 0;
        if (sortBy === "name") result = a.name.localeCompare(b.name, undefined, { sensitivity: "base" });
        else if (sortBy === "size") result = sizeValue(a) - sizeValue(b);
        else if (sortBy === "type") result = typeLabel(a).localeCompare(typeLabel(b), undefined, { sensitivity: "base" });
        else result = (a.modifiedAt || 0) - (b.modifiedAt || 0);
        return result * sortDirection;
      });
    }

    function fileRow(item, mode) {
      const isSelected = selected.has(item.path);
      const row = h("div", {
        class: `file-row${isSelected ? " selected" : ""}${mode === "grid" ? " file-card" : ""}`,
        "aria-selected": String(isSelected),
      });
      const checkbox = h("input", { type: "checkbox", "aria-label": t("files.select", { name: item.name }) });
      checkbox.checked = isSelected;
      checkbox.addEventListener("change", () => {
        if (checkbox.checked) selected.add(item.path);
        else selected.delete(item.path);
        paint();
      });
      const hasImageThumbnail = mode === "grid" && isPreviewableImage(item);
      const hasVideoPreview = mode === "grid" && isPreviewableVideo(item);
      const hasMediaThumbnail = hasImageThumbnail || hasVideoPreview;
      if (hasMediaThumbnail) row.classList.add("file-card-has-thumbnail");
      const selectCell = h("div", { class: "file-cell file-select-cell" }, [checkbox]);
      if (hasImageThumbnail) {
        const thumbnailImage = h("img", {
          class: "file-thumbnail",
          alt: "",
          "data-thumbnail-state": "idle",
        });
        thumbnailImage.hidden = true;
        const thumbnailFallback = h("span", { class: "file-thumbnail-placeholder" }, [t("files.image")]);
        const thumbnailButton = h("button", {
          class: "file-thumbnail-button",
          type: "button",
          "aria-label": t("files.preview", { name: item.name }),
        }, [thumbnailImage, thumbnailFallback]);
        thumbnailItems.set(thumbnailImage, item);
        thumbnailButton.addEventListener("click", () => showPreview(item, thumbnailButton));
        row.append(selectCell, thumbnailButton);
      } else if (hasVideoPreview) {
        const videoPoster = h("div", { class: "file-video-poster" }, [
          h("span", { class: "file-video-play", "aria-hidden": "true" }, ["▶"]),
          h("span", { class: "file-video-label" }, [t("files.videoLabel")]),
        ]);
        const videoButton = h("button", {
          class: "file-thumbnail-button file-video-preview",
          type: "button",
          "aria-label": t("files.play", { name: item.name }),
        }, [videoPoster]);
        videoButton.addEventListener("click", () => showPreview(item, videoButton));
        row.append(selectCell, videoButton);
      } else {
        row.append(selectCell);
      }

      const nameChildren = [];
      if (!hasMediaThumbnail) nameChildren.push(fileSymbol(item.isdir));
      nameChildren.push(h("span", { class: "file-name-text" }, [item.name]));
      const nameButton = h("button", { class: "file-name", type: "button" }, nameChildren);
      nameButton.addEventListener("click", () => {
        if (transferring) return;
        if (item.isdir) {
          stack.push(item.path);
          selected.clear();
          load();
        } else if (isPreviewableMedia(item)) {
          showPreview(item, nameButton);
        } else if (isReadableBook(item)) {
          bookReader.open(item, nameButton);
        } else {
          if (selected.has(item.path)) selected.delete(item.path);
          else selected.add(item.path);
          paint();
        }
      });
      row.append(h("div", { class: "file-cell file-name-cell" }, [nameButton]));
      if (mode === "list") {
        row.append(
          h("div", { class: "file-cell file-pool-cell" }, [item.storagePool || (item.isdir ? t("common.unknown") : "–")]),
          h("div", { class: "file-cell file-size-cell", "data-size-path": item.isdir ? item.path : null }, [sizeText(item)]),
          h("div", { class: "file-cell file-type-cell" }, [typeLabel(item)]),
          h("div", { class: "file-cell file-date-cell" }, [formatModified(item.modifiedAt)]),
        );
      } else {
        row.append(h("div", { class: "file-card-meta" }, [
          h("span", {}, [typeLabel(item)]),
          h("span", { "data-size-path": item.isdir ? item.path : null }, [sizeText(item)]),
        ]));
        row.append(h("div", { class: "file-card-pool" }, [
          h("span", { class: "file-card-pool-label" }, [t("files.pool")]),
          h("span", { class: "file-card-pool-name" }, [item.storagePool || (item.isdir ? t("common.unknown") : "–")]),
        ]));
        row.append(h("div", { class: "file-card-date" }, [formatModified(item.modifiedAt)]));
      }
      return row;
    }

    function paint() {
      const folder = current();
      const locked = transferring || transferBusy();
      heading.textContent = folder === "/" ? t("files.all") : folder.split("/").filter(Boolean).pop() || folder;
      pathLabel.textContent = folder;
      pathbar.hidden = stack.length <= 1;
      back.disabled = stack.length <= 1 || transferring;
      newFolder.disabled = locked;
      upload.disabled = locked;
      uploadFolder.disabled = locked;
      download.disabled = locked || selected.size === 0;
      rename.disabled = locked || selected.size !== 1;
      move.disabled = locked || selected.size === 0;
      del.disabled = locked || selected.size === 0;
      refresh.disabled = transferring;
      countLabel.textContent = selected.size
        ? t("files.selectedCount", { selected: selected.size, total: items.length })
        : t("files.count", { n: items.length });

      const allSelected = items.length > 0 && items.every((item) => selected.has(item.path));
      masterCheckbox.checked = allSelected;
      masterCheckbox.indeterminate = selected.size > 0 && !allSelected;
      masterCheckbox.disabled = items.length === 0 || transferring;
      tableHeader.querySelectorAll(".file-sort").forEach((button) => {
        const active = button.dataset.sort === sortBy;
        button.classList.toggle("active", active);
        button.textContent = `${button.dataset.label}${active ? (sortDirection > 0 ? " ↑" : " ↓") : ""}`;
      });

      const ordered = sortedItems();
      tableBody.replaceChildren(...ordered.map((item) => fileRow(item, "list")));
      grid.replaceChildren(...ordered.map((item) => fileRow(item, "grid")));
      table.hidden = viewMode !== "list";
      grid.hidden = viewMode !== "grid";
      scheduleThumbnailScan();
      empty.hidden = items.length !== 0;
      listToggle.classList.toggle("active", viewMode === "list");
      gridToggle.classList.toggle("active", viewMode === "grid");
      listToggle.setAttribute("aria-pressed", String(viewMode === "list"));
      gridToggle.setAttribute("aria-pressed", String(viewMode === "grid"));
    }

    function toggleSelection(paths) {
      const allSelected = paths.length > 0 && paths.every((path) => selected.has(path));
      selected.clear();
      if (!allSelected) paths.forEach((path) => selected.add(path));
      paint();
    }

    masterCheckbox.addEventListener("change", () => toggleSelection(items.map((item) => item.path)));
    listToggle.addEventListener("click", () => { viewMode = "list"; paint(); });
    gridToggle.addEventListener("click", () => { viewMode = "grid"; paint(); });

    this.stopTransferWatch = onTransferChange(() => {
      if (!stillHere()) return;
      if (ownsTransfer) paint();
      else if (!transferBusy() && !transferring) load();
      else paint();
    });

    this.stopDropListening = on("hamster:files-dropped", (event) => {
      const paths = event?.files;
      if (!Array.isArray(paths) || paths.length === 0) return;
      if (transferring || transferBusy()) {
        error.textContent = t("files.transferBusy");
        return;
      }
      startTransfer(() => call("Files", "UploadPaths", paths, current()), { failKey: "files.uploadFailed" });
    });

    // Folder sizes: DSM's list API does not report them, so they are computed
    // per folder in the background and written into the cells in place.
    function sizeValue(item) {
      return (item.isdir ? item.folderSize : item.size) || 0;
    }

    function sizeText(item) {
      if (!item.isdir) return item.size == null ? "–" : formatBytes(item.size);
      if (item.folderSize != null) return formatBytes(item.folderSize);
      return item.sizeState === "failed" ? "–" : t("files.computing");
    }

    function updateSizeCells(item) {
      for (const cell of root.querySelectorAll("[data-size-path]")) {
        if (cell.dataset.sizePath === item.path) cell.textContent = sizeText(item);
      }
      if (sortBy === "size") paint();
    }

    function cancelFolderSizes() {
      sizeGeneration++;
      for (const task of sizeTasks) task.cancel?.();
      sizeTasks.clear();
    }

    // force=true ignores the cache (the refresh button). Otherwise a cached
    // size is shown right away; it is only recomputed once it is older than
    // FOLDER_SIZE_TTL, and the old value stays on screen until the new one lands.
    function startFolderSizes(force = false) {
      cancelFolderSizes();
      const generation = sizeGeneration;
      const now = Date.now();
      const queue = [];
      for (const item of items) {
        if (!item.isdir) continue;
        const cached = force ? null : folderSizeCache.get(item.path);
        if (cached) {
          item.folderSize = cached.size;
          item.sizeState = "done";
          if (now - cached.at < FOLDER_SIZE_TTL) continue;
        } else {
          item.folderSize = null;
          item.sizeState = "pending";
        }
        queue.push(item);
      }
      if (sortBy === "size") paint();
      const worker = async () => {
        while (generation === sizeGeneration && queue.length) {
          const item = queue.shift();
          const task = call("Files", "FolderSize", item.path);
          sizeTasks.add(task);
          try {
            item.folderSize = await task;
            item.sizeState = "done";
            folderSizeCache.set(item.path, { size: item.folderSize, at: Date.now() });
          } catch (err) {
            if (isCancel(err) || generation !== sizeGeneration) return;
            // Keep a stale cached value on screen if the refresh fails.
            if (item.folderSize == null) item.sizeState = "failed";
          } finally {
            sizeTasks.delete(task);
          }
          if (generation !== sizeGeneration) return;
          updateSizeCells(item);
        }
      };
      worker();
      worker();
    }

    async function load(force = false) {
      if (!stillHere()) return;
      const token = ++loadGeneration;
      const currentLoad = () => stillHere() && token === loadGeneration;
      cancelFolderSizes();
      overlay.hidden = false;
      refresh.disabled = true;
      refresh.textContent = t("files.refreshing");
      error.textContent = "";
      items = [];
      selected.clear();
      paint();
      try {
        const next = await call("Files", "List", current()) || [];
        if (!currentLoad()) return;
        items = next;
        startFolderSizes(force);
      } catch (err) {
        if (currentLoad() && !isCancel(err)) error.textContent = messageOf(err, t("common.loadFailed"));
      } finally {
        if (!currentLoad()) return;
        overlay.hidden = true;
        refresh.textContent = t("files.refresh");
        transferring = false;
        paint();
      }
    }

    async function run(work) {
      transferring = true;
      paint();
      try {
        await work();
      } finally {
        transferring = false;
        paint();
      }
    }

    back.addEventListener("click", () => {
      if (stack.length > 1) {
        stack.pop();
        load();
      }
    });
    refresh.addEventListener("click", () => load(true));
    // Upload and download are not cancelled when this page unmounts. The shelf
    // holds the task, and this page only refreshes if it is still on screen.
    async function startTransfer(start, { failKey, onSuccess } = {}) {
      if (transferring || transferBusy()) return;
      const owner = ++ownsTransfer;
      error.textContent = "";
      const dest = current();
      const mine = () => stillHere() && ownsTransfer === owner;
      try {
        const saved = await trackTransfer(start());
        if (!mine()) return;
        invalidateFolderSizes(dest);
        onSuccess?.(saved);
        await load();
      } catch (err) {
        if (!mine()) return;
        const message = isCancel(err) ? "" : messageOf(err, t(failKey));
        invalidateFolderSizes(dest);
        await load();
        if (mine() && message) error.textContent = message;
      } finally {
        if (ownsTransfer === owner) ownsTransfer = 0;
      }
    }
    upload.addEventListener("click", () => startTransfer(() => call("Files", "Upload", current()), { failKey: "files.uploadFailed" }));
    uploadFolder.addEventListener("click", () => startTransfer(() => call("Files", "UploadFolder", current()), { failKey: "files.uploadFailed" }));
    newFolder.addEventListener("click", () => {
      error.textContent = "";
      if (current() === "/" || transferring || transferBusy()) {
        if (current() === "/") error.textContent = t("files.openFolderFirst");
        return;
      }
      const input = h("input", { type: "text", value: t("files.newFolder"), placeholder: t("files.folderName") });
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const ok = h("button", { class: "btn primary", type: "submit" }, [t("files.ok")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("form", { class: "sheet" }, [
          h("h2", {}, [t("files.newFolder")]),
          h("label", { class: "field" }, [h("span", {}, [t("files.folderName")]), input]),
          h("div", { class: "actions" }, [cancel, ok]),
        ]),
      ]);
      const close = () => sheet.remove();
      cancel.addEventListener("click", close);
      sheet.querySelector("form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const name = input.value.trim();
        if (!name || transferring) return;
        ok.disabled = true;
        close();
        await run(async () => {
          try {
            const task = call("Files", "CreateFolder", current(), name);
            this.inflight = task;
            await task;
            invalidateFolderSizes(current());
            await load();
          } catch (err) {
            if (!isCancel(err)) error.textContent = messageOf(err, t("files.createFolderFailed"));
          }
        });
      });
      root.append(sheet);
      input.focus();
      input.select();
    });
    download.addEventListener("click", () => {
      savedNote.textContent = "";
      const paths = [...selected];
      startTransfer(() => call("Files", "Download", paths), {
        failKey: "files.downloadFailed",
        onSuccess(saved) {
          if (!saved || !stillHere()) return;
          savedNote.textContent = t("files.savedTo", { path: saved });
          setTimeout(() => { if (stillHere()) savedNote.textContent = ""; }, 4000);
        },
      });
    });
    rename.addEventListener("click", () => {
      const path = [...selected][0];
      const item = items.find((entry) => entry.path === path);
      if (!item) return;
      const input = h("input", { type: "text", value: item.name, placeholder: t("files.newName") });
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const ok = h("button", { class: "btn primary", type: "submit" }, [t("files.ok")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("form", { class: "sheet" }, [
          h("h2", {}, [t("files.rename")]),
          h("label", { class: "field" }, [h("span", {}, [t("files.newName")]), input]),
          h("div", { class: "actions" }, [cancel, ok]),
        ]),
      ]);
      const close = () => sheet.remove();
      cancel.addEventListener("click", close);
      sheet.querySelector("form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const name = input.value.trim();
        if (!name || transferring) return;
        ok.disabled = true;
        close();
        await run(async () => {
          try {
            const task = call("Files", "Rename", path, name);
            this.inflight = task;
            await task;
            invalidateFolderSizes(path);
            await load();
          } catch (err) {
            if (!isCancel(err)) error.textContent = messageOf(err, t("files.renameFailed"));
          }
        });
      });
      root.append(sheet);
      input.focus();
    });

    del.addEventListener("click", () => {
      const paths = [...selected];
      if (!paths.length) return;
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const confirm = h("button", { class: "btn-danger", type: "button" }, [t("files.delete")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("div", { class: "sheet" }, [
          h("h2", {}, [t("files.delete")]),
          h("p", {}, [t("files.confirmDelete", { n: paths.length })]),
          h("div", { class: "actions" }, [cancel, confirm]),
        ]),
      ]);
      const close = () => sheet.remove();
      cancel.addEventListener("click", close);
      confirm.addEventListener("click", async () => {
        confirm.disabled = true;
        close();
        await run(async () => {
          try {
            const task = call("Files", "Delete", paths);
            this.inflight = task;
            await task;
            paths.forEach((path) => invalidateFolderSizes(path));
            await load();
          } catch (err) {
            if (!isCancel(err)) error.textContent = messageOf(err, t("files.deleteFailed"));
          }
        });
      });
      root.append(sheet);
      confirm.focus();
    });

    move.addEventListener("click", () => {
      const paths = [...selected];
      if (!paths.length) return;
      const input = h("input", { type: "text", placeholder: t("files.moveDestinationPlaceholder") });
      const cancel = h("button", { class: "btn-quiet", type: "button" }, [t("common.cancel")]);
      const ok = h("button", { class: "btn primary", type: "submit" }, [t("files.ok")]);
      const sheet = h("div", { class: "sheet-back" }, [
        h("form", { class: "sheet" }, [
          h("h2", {}, [t("files.moveTitle")]),
          h("label", { class: "field" }, [h("span", {}, [t("files.moveDestination")]), input]),
          h("div", { class: "actions" }, [cancel, ok]),
        ]),
      ]);
      const close = () => sheet.remove();
      cancel.addEventListener("click", close);
      sheet.querySelector("form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const dest = input.value.trim();
        if (!dest || transferring) return;
        ok.disabled = true;
        close();
        await run(async () => {
          try {
            const task = call("Files", "Move", paths, dest);
            this.inflight = task;
            await task;
            paths.forEach((path) => invalidateFolderSizes(path));
            invalidateFolderSizes(dest);
            await load();
          } catch (err) {
            if (!isCancel(err)) error.textContent = messageOf(err, t("files.moveFailed"));
          }
        });
      });
      root.append(sheet);
      input.focus();
    });

    await load();
  },
};
