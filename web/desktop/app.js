(function () {
  "use strict";

  const qrBox = document.getElementById("qrBox");
  const lanAddr = document.getElementById("lanAddr");
  const lanAddrText = document.getElementById("lanAddrText");
  const lanAddrIcon = document.getElementById("lanAddrIcon");
  const resetQrBtn = document.getElementById("resetQrBtn");
  const itemCount = document.getElementById("itemCount");
  const clearListBtn = document.getElementById("clearListBtn");
  const openFolderBtn = document.getElementById("openFolderBtn");
  const feedBody = document.getElementById("feedBody");
  const feedFadeBottom = document.getElementById("feedFadeBottom");
  const emptyState = document.getElementById("emptyState");
  const itemList = document.getElementById("itemList");
  const dropDirText = document.getElementById("dropDirText");
  const statusText = document.getElementById("statusText");
  const previewModal = document.getElementById("previewModal");
  const previewStage = document.getElementById("previewStage");
  const previewTitle = document.getElementById("previewTitle");
  const previewMeta = document.getElementById("previewMeta");
  const previewCopyBtn = document.getElementById("previewCopyBtn");
  const previewRevealBtn = document.getElementById("previewRevealBtn");
  const previewCloseBtn = document.getElementById("previewCloseBtn");
  const previewImg = document.getElementById("previewImg");
  const previewNoteCard = document.getElementById("previewNoteCard");
  const previewNoteText = document.getElementById("previewNoteText");
  const previewError = document.getElementById("previewError");

  const itemsByID = new Map();
  let statusTimer = null;
  let lanCopiedTimer = null;
  let previewCopiedTimer = null;
  let currentPhoneURL = "";
  let autoCopyEnabled = false;
  let activePreviewID = null;
  let previewFetchSeq = 0;
  let lastFocusedBeforePreview = null;

  const SVG_COPY =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>';
  const SVG_CHECK =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>';
  const SVG_COPY_SM =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>';
  const SVG_CHECK_SM =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"></polyline></svg>';
  const SVG_REVEAL =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"></path><polyline points="15 3 21 3 21 9"></polyline><line x1="10" y1="14" x2="21" y2="3"></line></svg>';
  const SVG_REMOVE =
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg>';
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

  function updateScrollFade() {
    if (!feedBody || !feedFadeBottom) return;
    const hasMoreBelow =
      itemsByID.size > 0 &&
      feedBody.scrollHeight - feedBody.scrollTop - feedBody.clientHeight > 4;
    feedFadeBottom.classList.toggle("is-visible", hasMoreBelow);
  }

  function updateEmptyVisibility() {
    const count = itemsByID.size;
    itemCount.textContent = String(count);
    clearListBtn.hidden = count === 0;
    emptyState.hidden = count > 0;
    itemList.hidden = count === 0;
    requestAnimationFrame(updateScrollFade);
  }

  function formatItemSubtitle(item) {
    const timeLabel = formatTime(item.savedAt);
    if (item.kind === "note") {
      return timeLabel ? "Text note · " + timeLabel : "Text note";
    }
    const sizeLabel = formatBytes(item.size || 0);
    return timeLabel ? sizeLabel + " · " + timeLabel : sizeLabel;
  }

  async function copyItemWithFeedback(item, btn, timerSetter, timerGetter) {
    btn.disabled = true;
    try {
      const res = await postAction("./items/" + encodeURIComponent(item.id) + "/copy");
      const prevTimer = timerGetter();
      if (prevTimer) clearTimeout(prevTimer);
      btn.classList.add("is-copied");
      const copiedLabel = item.kind === "note" ? "Copied text" : "Copied image";
      btn.innerHTML = SVG_CHECK + "<span>" + copiedLabel + "</span>";
      setStatus("success", res.message || copiedLabel);
      timerSetter(
        setTimeout(function () {
          timerSetter(null);
          btn.classList.remove("is-copied");
          btn.innerHTML = SVG_COPY + "<span>Copy</span>";
        }, 1600)
      );
    } catch (err) {
      setStatus("error", err.message || "Copy failed");
    } finally {
      btn.disabled = false;
    }
  }

  function closePreview() {
    if (previewModal.hidden) return;
    previewFetchSeq += 1;
    activePreviewID = null;
    if (previewCopiedTimer) {
      clearTimeout(previewCopiedTimer);
      previewCopiedTimer = null;
    }
    previewModal.hidden = true;
    previewImg.hidden = true;
    previewImg.onerror = null;
    previewImg.removeAttribute("src");
    previewImg.alt = "";
    previewNoteCard.hidden = true;
    previewNoteText.textContent = "";
    previewError.hidden = true;
    previewError.textContent = "";

    if (lastFocusedBeforePreview && lastFocusedBeforePreview.isConnected) {
      lastFocusedBeforePreview.focus({ preventScroll: true });
    }
    lastFocusedBeforePreview = null;
  }

  async function openPreview(id) {
    const item = itemsByID.get(id);
    if (!item) return;

    lastFocusedBeforePreview = document.activeElement;
    activePreviewID = id;
    if (previewCopiedTimer) {
      clearTimeout(previewCopiedTimer);
      previewCopiedTimer = null;
    }
    previewCopyBtn.classList.remove("is-copied");
    previewCopyBtn.innerHTML = SVG_COPY + "<span>Copy</span>";
    previewCopyBtn.title = item.kind === "note" ? "Copy note text" : "Copy image to clipboard";

    previewImg.hidden = true;
    previewImg.onerror = null;
    previewImg.removeAttribute("src");
    previewNoteCard.hidden = true;
    previewNoteText.textContent = "";
    previewError.hidden = true;
    previewError.textContent = "";

    previewTitle.textContent = item.kind === "note" ? "Text note" : item.name || "Photo";
    previewMeta.textContent =
      item.kind === "note"
        ? formatTime(item.savedAt)
        : formatItemSubtitle(item);

    previewModal.hidden = false;
    previewCloseBtn.focus({ preventScroll: true });

    const fileURL = "./items/" + encodeURIComponent(item.id) + "/file";

    if (item.kind === "note") {
      const seq = ++previewFetchSeq;
      previewNoteText.textContent = item.preview || "";
      previewNoteCard.hidden = false;
      previewNoteCard.scrollTop = 0;

      try {
        const res = await fetch(fileURL, { cache: "no-store" });
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        if (!res.ok) {
          throw new Error("Note file is no longer available on disk.");
        }
        const rawText = await res.text();
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        previewNoteText.textContent = rawText.replace(/\r?\n$/, "");
      } catch (err) {
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        previewNoteCard.hidden = true;
        previewError.textContent = err.message || "Could not load note.";
        previewError.hidden = false;
      }
      return;
    }

    previewImg.alt = item.name || "Received photo";
    previewImg.onerror = function () {
      if (activePreviewID !== item.id) return;
      previewImg.hidden = true;
      previewError.textContent = "Image file is no longer available on disk.";
      previewError.hidden = false;
    };
    previewImg.src = fileURL;
    previewImg.hidden = false;
  }

  function buildItemNode(item) {
    const li = document.createElement("li");
    li.className = "item-card";
    li.dataset.id = item.id;

    const mainBtn = document.createElement("button");
    mainBtn.type = "button";
    mainBtn.className = "item-main";
    mainBtn.setAttribute(
      "aria-label",
      "Preview " + (item.kind === "note" ? "text note" : item.name || "photo")
    );
    mainBtn.addEventListener("click", function () {
      openPreview(item.id);
    });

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
    secondary.textContent = formatItemSubtitle(item);

    info.appendChild(primary);
    info.appendChild(secondary);

    mainBtn.appendChild(thumbWrap);
    mainBtn.appendChild(info);

    const actions = document.createElement("div");
    actions.className = "item-actions";

    const copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "action-btn";
    copyBtn.innerHTML = SVG_COPY + "<span>Copy</span>";
    copyBtn.title = item.kind === "note" ? "Copy note text" : "Copy image to clipboard";

    let copiedTimer = null;
    copyBtn.addEventListener("click", function () {
      copyItemWithFeedback(
        item,
        copyBtn,
        function (t) {
          copiedTimer = t;
        },
        function () {
          return copiedTimer;
        }
      );
    });

    const folderBtn = document.createElement("button");
    folderBtn.type = "button";
    folderBtn.className = "icon-btn";
    folderBtn.innerHTML = SVG_REVEAL;
    folderBtn.title = "Show in File Explorer";
    folderBtn.setAttribute("aria-label", "Show " + (item.name || "item") + " in File Explorer");
    folderBtn.addEventListener("click", async function () {
      try {
        const res = await postAction("./items/" + encodeURIComponent(item.id) + "/open-folder");
        setStatus("success", res.message || "Opened in Explorer");
      } catch (err) {
        setStatus("error", err.message || "Could not open folder");
      }
    });

    const removeBtn = document.createElement("button");
    removeBtn.type = "button";
    removeBtn.className = "icon-btn remove-row-btn";
    removeBtn.innerHTML = SVG_REMOVE;
    removeBtn.title = "Remove from list (keeps file on disk)";
    removeBtn.setAttribute(
      "aria-label",
      "Remove " + (item.kind === "note" ? "note" : item.name || "item") + " from list"
    );
    removeBtn.addEventListener("click", async function () {
      removeBtn.disabled = true;
      try {
        await postAction("./items/" + encodeURIComponent(item.id) + "/dismiss");
        itemsByID.delete(item.id);
        li.remove();
        if (activePreviewID === item.id) {
          closePreview();
        }
        updateEmptyVisibility();
      } catch (err) {
        removeBtn.disabled = false;
        setStatus("error", err.message || "Could not remove item");
      }
    });

    actions.appendChild(copyBtn);
    actions.appendChild(folderBtn);
    actions.appendChild(removeBtn);

    li.appendChild(mainBtn);
    li.appendChild(actions);
    return li;
  }

  function insertItem(item, prepend) {
    if (!item || !item.id || itemsByID.has(item.id)) return;
    itemsByID.set(item.id, item);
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

  function applyPairInfo(phoneURL, qrSvg) {
    if (qrSvg) {
      qrBox.innerHTML = qrSvg;
    }
    currentPhoneURL = phoneURL || "";
    if (lanCopiedTimer) {
      clearTimeout(lanCopiedTimer);
      lanCopiedTimer = null;
    }
    lanAddr.classList.remove("is-copied");
    lanAddrText.textContent = formatHost(currentPhoneURL);
    lanAddrIcon.innerHTML = SVG_COPY_SM;
    lanAddr.title = currentPhoneURL ? "Click to copy pairing URL (" + currentPhoneURL + ")" : "";
  }

  async function init() {
    lanAddr.addEventListener("click", async function () {
      if (!currentPhoneURL) return;
      lanAddr.disabled = true;
      try {
        let msg = "Copied pairing URL";
        try {
          const res = await postAction("./copy-url");
          msg = res.message || msg;
        } catch (err) {
          if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
            await navigator.clipboard.writeText(currentPhoneURL);
          } else {
            throw err;
          }
        }
        if (lanCopiedTimer) {
          clearTimeout(lanCopiedTimer);
        }
        lanAddr.classList.add("is-copied");
        lanAddrText.textContent = "Copied URL";
        lanAddrIcon.innerHTML = SVG_CHECK_SM;
        setStatus("success", msg);
        lanCopiedTimer = setTimeout(function () {
          lanCopiedTimer = null;
          lanAddr.classList.remove("is-copied");
          lanAddrText.textContent = formatHost(currentPhoneURL);
          lanAddrIcon.innerHTML = SVG_COPY_SM;
        }, 1600);
      } catch (err) {
        setStatus("error", err.message || "Could not copy pairing URL");
      } finally {
        lanAddr.disabled = false;
      }
    });

    clearListBtn.addEventListener("click", async function () {
      if (itemsByID.size === 0) return;
      clearListBtn.disabled = true;
      try {
        await postAction("./clear");
        itemsByID.clear();
        itemList.innerHTML = "";
        closePreview();
        updateEmptyVisibility();
        setStatus("success", "Cleared list (files kept on disk)");
      } catch (err) {
        setStatus("error", err.message || "Could not clear list");
      } finally {
        clearListBtn.disabled = false;
      }
    });

    openFolderBtn.addEventListener("click", async function () {
      try {
        const res = await postAction("./open-folder");
        setStatus("success", res.message || "Opened drop folder");
      } catch (err) {
        setStatus("error", err.message || "Could not open folder");
      }
    });

    previewCopyBtn.addEventListener("click", function () {
      if (!activePreviewID) return;
      const item = itemsByID.get(activePreviewID);
      if (!item) return;
      copyItemWithFeedback(
        item,
        previewCopyBtn,
        function (t) {
          previewCopiedTimer = t;
        },
        function () {
          return previewCopiedTimer;
        }
      );
    });

    previewRevealBtn.addEventListener("click", async function () {
      if (!activePreviewID) return;
      try {
        const res = await postAction("./items/" + encodeURIComponent(activePreviewID) + "/open-folder");
        setStatus("success", res.message || "Opened in Explorer");
      } catch (err) {
        setStatus("error", err.message || "Could not open folder");
      }
    });

    previewCloseBtn.addEventListener("click", closePreview);
    previewModal.addEventListener("click", function (e) {
      if (e.target === previewModal || e.target === previewStage) {
        closePreview();
      }
    });
    document.addEventListener("keydown", function (e) {
      if (previewModal.hidden) return;
      if (e.key === "Escape") {
        e.preventDefault();
        closePreview();
      }
    });

    feedBody.addEventListener("scroll", updateScrollFade, { passive: true });
    window.addEventListener("resize", updateScrollFade);

    resetQrBtn.addEventListener("click", async function () {
      resetQrBtn.disabled = true;
      try {
        const res = await postAction("./reset-qr");
        applyPairInfo(res.phoneURL, res.qrSvg);
        setStatus("success", res.message || "QR code reset");
      } catch (err) {
        setStatus("error", err.message || "Could not reset QR code");
      } finally {
        resetQrBtn.disabled = false;
      }
    });

    try {
      connectEvents();
      const res = await fetch("./state", { cache: "no-store" });
      if (!res.ok) {
        throw new Error("Failed to load session state");
      }
      const state = await res.json();
      applyPairInfo(state.phoneURL, state.qrSvg);
      dropDirText.textContent = state.dropDir || "";
      dropDirText.title = state.dropDir || "";
      autoCopyEnabled = Boolean(state.autoCopy);
      if (autoCopyEnabled) {
        setStatus("info", "Auto-copy on");
      }

      if (Array.isArray(state.items)) {
        for (const item of state.items) {
          insertItem(item, false);
        }
      }
      updateEmptyVisibility();
    } catch (err) {
      setStatus("error", err.message || "Initialization failed");
    }
  }

  init();
})();
