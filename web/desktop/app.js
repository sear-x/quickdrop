(function () {
  "use strict";

  const qrBox = document.getElementById("qrBox");
  const lanAddr = document.getElementById("lanAddr");
  const itemCount = document.getElementById("itemCount");
  const openFolderBtn = document.getElementById("openFolderBtn");
  const emptyState = document.getElementById("emptyState");
  const itemList = document.getElementById("itemList");
  const dropDirText = document.getElementById("dropDirText");
  const statusText = document.getElementById("statusText");

  const renderedIDs = new Set();
  let statusTimer = null;

  const SVG_COPY =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>';
  const SVG_CHECK =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>';
  const SVG_FOLDER =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path></svg>';
  const SVG_NOTE =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="8" y1="13" x2="16" y2="13"></line><line x1="8" y1="17" x2="13" y2="17"></line></svg>';
  const SVG_IMAGE =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"></rect><circle cx="8.5" cy="10.5" r="1.5"></circle><path d="M21 15l-4.5-4.5a1.5 1.5 0 0 0-2.1 0L7 18"></path></svg>';

  function formatBytes(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  function formatTime(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  }

  function formatHost(phoneURL) {
    try {
      const u = new URL(phoneURL);
      return u.host;
    } catch (_) {
      return phoneURL || "";
    }
  }

  function setStatus(type, message) {
    if (statusTimer) {
      clearTimeout(statusTimer);
      statusTimer = null;
    }
    statusText.textContent = message || "";
    statusText.className =
      "status-text" + (type === "success" ? " is-success" : type === "error" ? " is-error" : "");
    if (message) {
      statusTimer = setTimeout(function () {
        statusText.textContent = "";
        statusText.className = "status-text";
      }, 2800);
    }
  }

  async function postAction(path) {
    const res = await fetch(path, {
      method: "POST",
      headers: {
        "X-QuickDrop-UI": "1"
      }
    });
    let data = null;
    try {
      data = await res.json();
    } catch (_) {
      data = null;
    }
    if (!res.ok || !data || !data.ok) {
      const msg = (data && data.error) || "Action failed (HTTP " + res.status + ")";
      throw new Error(msg);
    }
    return data;
  }

  function updateEmptyVisibility() {
    const count = renderedIDs.size;
    itemCount.textContent = String(count);
    emptyState.hidden = count > 0;
    itemList.hidden = count === 0;
  }

  function buildItemNode(item) {
    const li = document.createElement("li");
    li.className = "item-card";
    li.dataset.id = item.id;

    const thumbWrap = document.createElement("div");
    thumbWrap.className = "item-thumb-wrap";
    if (item.kind === "note") {
      thumbWrap.innerHTML = SVG_NOTE;
    } else {
      const img = document.createElement("img");
      img.className = "item-thumb";
      img.src = "./items/" + encodeURIComponent(item.id) + "/file";
      img.alt = item.name || "Received file";
      img.addEventListener("error", function () {
        thumbWrap.innerHTML = SVG_IMAGE;
      });
      thumbWrap.appendChild(img);
    }

    const info = document.createElement("div");
    info.className = "item-info";

    const primary = document.createElement("div");
    primary.className = "item-primary";
    if (item.kind === "note") {
      primary.textContent = item.preview || item.name;
      primary.title = item.preview || item.name;
    } else {
      primary.textContent = item.name;
      primary.title = item.name;
    }

    const secondary = document.createElement("div");
    secondary.className = "item-secondary";
    const timeLabel = formatTime(item.savedAt);
    if (item.kind === "note") {
      secondary.textContent = timeLabel ? item.name + " · " + timeLabel : item.name;
    } else {
      const sizeLabel = formatBytes(item.size || 0);
      secondary.textContent = timeLabel ? sizeLabel + " · " + timeLabel : sizeLabel;
    }

    info.appendChild(primary);
    info.appendChild(secondary);

    const actions = document.createElement("div");
    actions.className = "item-actions";

    const copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "action-btn";
    copyBtn.innerHTML = SVG_COPY + "<span>Copy</span>";
    copyBtn.title = item.kind === "note" ? "Copy note text" : "Copy image to clipboard";

    let copiedTimer = null;
    copyBtn.addEventListener("click", async function () {
      copyBtn.disabled = true;
      try {
        const res = await postAction("./items/" + encodeURIComponent(item.id) + "/copy");
        if (copiedTimer) clearTimeout(copiedTimer);
        copyBtn.classList.add("is-copied");
        copyBtn.innerHTML = SVG_CHECK + "<span>Copied</span>";
        setStatus("success", res.message || "Copied");
        copiedTimer = setTimeout(function () {
          copyBtn.classList.remove("is-copied");
          copyBtn.innerHTML = SVG_COPY + "<span>Copy</span>";
        }, 1600);
      } catch (err) {
        setStatus("error", err.message || "Copy failed");
      } finally {
        copyBtn.disabled = false;
      }
    });

    const folderBtn = document.createElement("button");
    folderBtn.type = "button";
    folderBtn.className = "icon-btn";
    folderBtn.innerHTML = SVG_FOLDER;
    folderBtn.title = "Show in folder";
    folderBtn.setAttribute("aria-label", "Show " + (item.name || "item") + " in folder");
    folderBtn.addEventListener("click", async function () {
      try {
        const res = await postAction("./items/" + encodeURIComponent(item.id) + "/open-folder");
        setStatus("success", res.message || "Opened in Explorer");
      } catch (err) {
        setStatus("error", err.message || "Could not open folder");
      }
    });

    actions.appendChild(copyBtn);
    actions.appendChild(folderBtn);

    li.appendChild(thumbWrap);
    li.appendChild(info);
    li.appendChild(actions);
    return li;
  }

  function insertItem(item, prepend) {
    if (!item || !item.id || renderedIDs.has(item.id)) return;
    renderedIDs.add(item.id);
    const node = buildItemNode(item);
    if (prepend && itemList.firstChild) {
      itemList.insertBefore(node, itemList.firstChild);
    } else {
      itemList.appendChild(node);
    }
    updateEmptyVisibility();
  }

  function connectEvents() {
    const es = new EventSource("./events");
    es.addEventListener("item", function (evt) {
      try {
        const item = JSON.parse(evt.data);
        insertItem(item, true);
      } catch (_) {
        // Ignore malformed payloads.
      }
    });
  }

  async function init() {
    openFolderBtn.addEventListener("click", async function () {
      try {
        const res = await postAction("./open-folder");
        setStatus("success", res.message || "Opened drop folder");
      } catch (err) {
        setStatus("error", err.message || "Could not open folder");
      }
    });

    try {
      const res = await fetch("./state", { cache: "no-store" });
      if (!res.ok) {
        throw new Error("Failed to load session state");
      }
      const state = await res.json();
      if (state.qrSvg) {
        qrBox.innerHTML = state.qrSvg;
      }
      lanAddr.textContent = formatHost(state.phoneURL);
      lanAddr.title = state.phoneURL || "";
      dropDirText.textContent = state.dropDir || "";
      dropDirText.title = state.dropDir || "";

      if (Array.isArray(state.items)) {
        for (const item of state.items) {
          insertItem(item, false);
        }
      }
      updateEmptyVisibility();
      connectEvents();
    } catch (err) {
      setStatus("error", err.message || "Initialization failed");
    }
  }

  init();
})();
