(function () {
  "use strict";

  const form = document.getElementById("dropForm");
  const fileInput = document.getElementById("fileInput");
  const dropZone = document.getElementById("dropZone");
  const previewGrid = document.getElementById("previewGrid");
  const fileCount = document.getElementById("fileCount");
  const clearFilesBtn = document.getElementById("clearFilesBtn");
  const noteInput = document.getElementById("noteInput");
  const clearNoteBtn = document.getElementById("clearNoteBtn");
  const sendBtn = document.getElementById("sendBtn");
  const progressWrap = document.getElementById("progressWrap");
  const progressBar = document.getElementById("progressBar");
  const progressFill = document.getElementById("progressFill");
  const progressText = document.getElementById("progressText");
  const statusBanner = document.getElementById("statusBanner");
  const connPill = document.getElementById("connPill");
  const connPillText = document.getElementById("connPillText");
  const connectionBanner = document.getElementById("connectionBanner");
  const lightbox = document.getElementById("lightbox");
  const lightboxStage = document.getElementById("lightboxStage");
  const lightboxImg = document.getElementById("lightboxImg");
  const lightboxFileCard = document.getElementById("lightboxFileCard");
  const lightboxFileIcon = document.getElementById("lightboxFileIcon");
  const lightboxFileExt = document.getElementById("lightboxFileExt");
  const lightboxFileName = document.getElementById("lightboxFileName");
  const lightboxFileMeta = document.getElementById("lightboxFileMeta");
  const lightboxCounter = document.getElementById("lightboxCounter");
  const lightboxMeta = document.getElementById("lightboxMeta");
  const lightboxPrevBtn = document.getElementById("lightboxPrevBtn");
  const lightboxNextBtn = document.getElementById("lightboxNextBtn");
  const lightboxRemoveBtn = document.getElementById("lightboxRemoveBtn");
  const lightboxCloseBtn = document.getElementById("lightboxCloseBtn");

  const RECONNECT_BACKOFF_MS = [2000, 2500, 3000];
  const STATUS_AUTO_DISMISS_MS = 3500;
  const SVG_SUCCESS_CHECK =
    '<svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>';

  const CATEGORY_ICONS = {
    image:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"></rect><circle cx="8.5" cy="10.5" r="1.5"></circle><path d="M21 15l-4.5-4.5a1.5 1.5 0 0 0-2.1 0L7 18"></path></svg>',
    video:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="15" height="14" rx="2"></rect><polygon points="22 7 17 10.5 17 13.5 22 17 22 7"></polygon></svg>',
    audio:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle></svg>',
    pdf:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="8" y1="13" x2="16" y2="13"></line><line x1="8" y1="17" x2="13" y2="17"></line></svg>',
    archive:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="21 8 21 21 3 21 3 8"></polyline><rect x="1" y="3" width="22" height="5" rx="1"></rect><line x1="10" y1="12" x2="14" y2="12"></line></svg>',
    doc:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="8" y1="13" x2="16" y2="13"></line><line x1="8" y1="17" x2="16" y2="17"></line></svg>',
    text:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="16 18 22 12 16 6"></polyline><polyline points="8 6 2 12 8 18"></polyline></svg>',
    file:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>'
  };

  const IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff", "avif"]);
  const PREVIEW_IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "webp", "bmp", "avif"]);
  const VIDEO_EXTS = new Set(["mp4", "mov", "webm", "m4v", "mkv", "avi", "3gp"]);
  const AUDIO_EXTS = new Set(["mp3", "m4a", "wav", "ogg", "aac", "flac", "opus", "weba"]);
  const ARCHIVE_EXTS = new Set(["zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz"]);
  const DOC_EXTS = new Set(["doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp", "rtf", "pages", "numbers", "key"]);
  const TEXT_EXTS = new Set([
    "txt", "md", "json", "csv", "log", "yaml", "yml", "toml", "ini", "xml",
    "js", "ts", "jsx", "tsx", "go", "py", "css", "html", "sql", "sh", "ps1", "c", "cpp", "h", "rs", "java"
  ]);

  /** @type {{ key: string, file: File, url: string, isImage: boolean, canPreviewImage: boolean }[]} */
  let selectedEntries = [];
  let isUploading = false;
  let lightboxIndex = -1;
  let touchStartX = null;
  let touchStartY = null;
  let connState = "connected"; // "connected" | "disconnected" | "revoked"
  let eventSource = null;
  let lastActivityAt = Date.now();
  let probingHealth = false;
  let reconnectTimer = null;
  let reconnectAttempt = 0;
  let statusDismissTimer = null;

  function fileKey(file) {
    return [file.name, file.size, file.lastModified].join("|");
  }

  function getFileExt(name) {
    if (!name) return "";
    const idx = name.lastIndexOf(".");
    if (idx <= 0 || idx === name.length - 1) return "";
    return name.slice(idx + 1).toLowerCase();
  }

  function isPreviewableImageFile(file) {
    const type = ((file && file.type) || "").toLowerCase();
    if (
      type === "image/jpeg" ||
      type === "image/jpg" ||
      type === "image/png" ||
      type === "image/gif" ||
      type === "image/webp" ||
      type === "image/bmp" ||
      type === "image/avif"
    ) {
      return true;
    }
    return PREVIEW_IMAGE_EXTS.has(getFileExt(file && file.name));
  }

  function isImageLike(name, contentType) {
    const type = (contentType || "").toLowerCase();
    if (type.startsWith("image/")) return true;
    return IMAGE_EXTS.has(getFileExt(name));
  }

  function getFileCategory(name, contentType) {
    const ext = getFileExt(name);
    const type = (contentType || "").toLowerCase();
    if (type.startsWith("image/") || IMAGE_EXTS.has(ext)) return "image";
    if (type.startsWith("video/") || VIDEO_EXTS.has(ext)) return "video";
    if (type.startsWith("audio/") || type === "application/ogg" || AUDIO_EXTS.has(ext)) return "audio";
    if (type === "application/pdf" || ext === "pdf") return "pdf";
    if (ARCHIVE_EXTS.has(ext) || type.includes("zip") || type.includes("compressed") || type.includes("tar")) return "archive";
    if (DOC_EXTS.has(ext) || type.includes("wordprocessingml") || type.includes("spreadsheetml") || type.includes("presentationml")) return "doc";
    if (type.startsWith("text/") || type === "application/json" || TEXT_EXTS.has(ext)) return "text";
    return "file";
  }

  function areAllEntriesImages(entries) {
    return entries.length > 0 && entries.every((entry) => entry.isImage);
  }

  function formatTileExtLabel(name, contentType) {
    const ext = getFileExt(name);
    if (ext) {
      return ext.slice(0, 6).toUpperCase();
    }
    const cat = getFileCategory(name, contentType);
    return cat === "file" ? "FILE" : cat.toUpperCase();
  }

  function buildFileTile(file) {
    const cat = getFileCategory(file.name, file.type);
    const tile = document.createElement("div");
    tile.className = "file-tile";

    const iconWrap = document.createElement("span");
    iconWrap.className = "file-tile-icon";
    iconWrap.innerHTML = CATEGORY_ICONS[cat] || CATEGORY_ICONS.file;

    const extBadge = document.createElement("span");
    extBadge.className = "file-tile-ext";
    extBadge.textContent = formatTileExtLabel(file.name, file.type);

    const nameEl = document.createElement("span");
    nameEl.className = "file-tile-name";
    nameEl.textContent = file.name || "File";

    tile.appendChild(iconWrap);
    tile.appendChild(extBadge);
    tile.appendChild(nameEl);
    return tile;
  }

  function formatBytes(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  function formatSummaryBytes(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 10 * 1024) return (bytes / 1024).toFixed(1) + " KB";
    if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + " KB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  function addFiles(fileList) {
    if (!fileList || fileList.length === 0) return;
    clearStatus();

    const existingKeys = new Set(selectedEntries.map((entry) => entry.key));
    for (const file of fileList) {
      const key = fileKey(file);
      if (existingKeys.has(key)) continue;
      existingKeys.add(key);
      const isImage = isImageLike(file.name, file.type);
      const canPreviewImage = isPreviewableImageFile(file);
      selectedEntries.push({
        key: key,
        file: file,
        url: canPreviewImage ? URL.createObjectURL(file) : "",
        isImage: isImage,
        canPreviewImage: canPreviewImage
      });
    }

    renderFiles();
    updateControls();
  }

  function removeFileAt(index) {
    if (index < 0 || index >= selectedEntries.length) return;
    const [removed] = selectedEntries.splice(index, 1);
    if (removed && removed.url) {
      URL.revokeObjectURL(removed.url);
    }
    renderFiles();
    updateControls();
    if (!lightbox.hidden) {
      if (selectedEntries.length === 0) {
        closeLightbox();
      } else {
        if (lightboxIndex >= selectedEntries.length) {
          lightboxIndex = selectedEntries.length - 1;
        }
        renderLightbox();
      }
    }
  }

  function clearFiles() {
    closeLightbox();
    for (const entry of selectedEntries) {
      if (entry.url) {
        URL.revokeObjectURL(entry.url);
      }
    }
    selectedEntries = [];
    fileInput.value = "";
    renderFiles();
    updateControls();
  }

  function renderFiles() {
    previewGrid.innerHTML = "";
    const hasFiles = selectedEntries.length > 0;
    dropZone.hidden = hasFiles;

    if (!hasFiles) {
      previewGrid.hidden = true;
      fileCount.textContent = "None selected";
      clearFilesBtn.hidden = true;
      return;
    }

    previewGrid.hidden = false;
    clearFilesBtn.hidden = isUploading;

    let totalBytes = 0;
    for (const entry of selectedEntries) {
      totalBytes += entry.file.size || 0;
    }
    const allImages = areAllEntriesImages(selectedEntries);
    const nounSingular = allImages ? "photo" : "file";
    const nounPlural = allImages ? "photos" : "files";
    const countLabel =
      selectedEntries.length === 1
        ? "1 " + nounSingular
        : selectedEntries.length + " " + nounPlural;
    fileCount.textContent = countLabel + " · " + formatSummaryBytes(totalBytes);

    selectedEntries.forEach((entry, idx) => {
      const item = document.createElement("li");
      item.className = "preview-item";

      const openBtn = document.createElement("button");
      openBtn.type = "button";
      openBtn.className = "preview-open-btn";
      openBtn.setAttribute("aria-label", "Preview " + (entry.file.name || "file"));
      openBtn.addEventListener("click", function () {
        openLightbox(idx);
      });

      if (entry.canPreviewImage && entry.url) {
        const img = document.createElement("img");
        img.className = "preview-thumb";
        img.src = entry.url;
        img.alt = entry.file.name || "Selected photo";
        img.addEventListener("error", function () {
          openBtn.innerHTML = "";
          openBtn.appendChild(buildFileTile(entry.file));
        });
        openBtn.appendChild(img);
      } else {
        openBtn.appendChild(buildFileTile(entry.file));
      }

      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "remove-btn";
      removeBtn.setAttribute("aria-label", "Remove " + (entry.file.name || "file"));
      removeBtn.disabled = isUploading;
      removeBtn.innerHTML =
        '<span class="remove-badge" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg></span>';
      removeBtn.addEventListener("click", function () {
        removeFileAt(idx);
      });

      item.appendChild(openBtn);
      item.appendChild(removeBtn);
      previewGrid.appendChild(item);
    });

    const addItem = document.createElement("li");
    addItem.className = "preview-add-item";

    const addTile = document.createElement("label");
    addTile.className = "add-tile" + (isUploading ? " is-disabled" : "");
    addTile.setAttribute("for", "fileInput");
    addTile.setAttribute("aria-label", "Add more files");
    addTile.innerHTML =
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg><span>Add</span>';

    addItem.appendChild(addTile);
    previewGrid.appendChild(addItem);
  }

  function openLightbox(index) {
    if (index < 0 || index >= selectedEntries.length) return;
    lightboxIndex = index;
    lightbox.hidden = false;
    document.body.style.overflow = "hidden";
    renderLightbox();
    lightbox.focus({ preventScroll: true });
  }

  function showLightboxFileCard(file) {
    lightboxImg.hidden = true;
    lightboxImg.onerror = null;
    lightboxImg.removeAttribute("src");
    lightboxImg.alt = "";

    const cat = getFileCategory(file.name, file.type);
    const ext = getFileExt(file.name);
    lightboxFileIcon.innerHTML = CATEGORY_ICONS[cat] || CATEGORY_ICONS.file;
    if (ext) {
      lightboxFileExt.textContent = ext.slice(0, 8).toUpperCase();
      lightboxFileExt.hidden = false;
    } else {
      lightboxFileExt.textContent = "";
      lightboxFileExt.hidden = true;
    }
    lightboxFileName.textContent = file.name || "Selected file";
    const metaParts = [formatBytes(file.size || 0)];
    if (file.type) {
      metaParts.push(file.type);
    }
    lightboxFileMeta.textContent = metaParts.join(" · ");
    lightboxFileCard.hidden = false;
  }

  function closeLightbox() {
    if (lightbox.hidden) return;
    lightbox.hidden = true;
    lightboxImg.hidden = true;
    lightboxImg.onerror = null;
    lightboxImg.removeAttribute("src");
    lightboxImg.alt = "";
    lightboxFileCard.hidden = true;
    lightboxFileName.textContent = "";
    lightboxFileMeta.textContent = "";
    lightboxIndex = -1;
    document.body.style.overflow = "";
  }

  function renderLightbox() {
    if (selectedEntries.length === 0) {
      closeLightbox();
      return;
    }
    if (lightboxIndex < 0) lightboxIndex = 0;
    if (lightboxIndex >= selectedEntries.length) lightboxIndex = selectedEntries.length - 1;

    const entry = selectedEntries[lightboxIndex];
    const total = selectedEntries.length;

    if (entry.canPreviewImage && entry.url) {
      lightboxFileCard.hidden = true;
      lightboxImg.onerror = function () {
        showLightboxFileCard(entry.file);
      };
      lightboxImg.src = entry.url;
      lightboxImg.alt = entry.file.name || "Selected photo";
      lightboxImg.hidden = false;
    } else {
      showLightboxFileCard(entry.file);
    }

    lightboxCounter.hidden = total <= 1;
    lightboxCounter.textContent = total > 1 ? lightboxIndex + 1 + " / " + total : "";

    const name = entry.file.name || "File";
    lightboxMeta.textContent = name + " · " + formatBytes(entry.file.size);
    lightboxMeta.title = name;

    const single = total <= 1;
    lightboxPrevBtn.hidden = single;
    lightboxNextBtn.hidden = single;
    lightboxRemoveBtn.disabled = isUploading;
  }

  function stepLightbox(delta) {
    if (selectedEntries.length <= 1) return;
    lightboxIndex = (lightboxIndex + delta + selectedEntries.length) % selectedEntries.length;
    renderLightbox();
  }

  function formatSendLabel(fileCountVal, allImages, hasNote) {
    const singular = allImages ? "photo" : "file";
    const plural = allImages ? "photos" : "files";
    if (fileCountVal > 0 && hasNote) {
      const fileWord = fileCountVal === 1 ? "1 " + singular : fileCountVal + " " + plural;
      return "Send " + fileWord + " and note";
    }
    if (fileCountVal > 0) {
      return fileCountVal === 1 ? "Send 1 " + singular : "Send " + fileCountVal + " " + plural;
    }
    if (hasNote) {
      return "Send note";
    }
    return "Send";
  }

  function updateControls() {
    const fileCountVal = selectedEntries.length;
    const allImages = areAllEntriesImages(selectedEntries);
    const hasNote = noteInput.value.trim().length > 0;

    clearNoteBtn.hidden = !hasNote || isUploading;
    clearFilesBtn.hidden = fileCountVal === 0 || isUploading;
    fileInput.disabled = isUploading;
    noteInput.disabled = isUploading;

    if (isUploading) {
      sendBtn.disabled = true;
      sendBtn.textContent = "Sending...";
      return;
    }

    if (connState === "revoked") {
      sendBtn.disabled = true;
      sendBtn.textContent = "Scan new QR code";
      return;
    }

    if (connState === "disconnected") {
      sendBtn.disabled = true;
      sendBtn.textContent = formatSendLabel(fileCountVal, allImages, hasNote);
      return;
    }

    sendBtn.disabled = fileCountVal === 0 && !hasNote;
    sendBtn.textContent = formatSendLabel(fileCountVal, allImages, hasNote);
  }

  function setProgress(percent) {
    const clamped = Math.max(0, Math.min(100, Math.round(percent)));
    progressFill.style.width = clamped + "%";
    progressBar.setAttribute("aria-valuenow", String(clamped));
    progressText.textContent = clamped + "%";
  }

  function clearStatusTimer() {
    if (statusDismissTimer !== null) {
      clearTimeout(statusDismissTimer);
      statusDismissTimer = null;
    }
  }

  function showStatus(type, message) {
    clearStatusTimer();
    statusBanner.className = "status-banner " + (type === "success" ? "is-success" : "is-error");
    statusBanner.innerHTML = "";
    if (type === "success") {
      statusBanner.insertAdjacentHTML("beforeend", SVG_SUCCESS_CHECK);
    }
    const label = document.createElement("span");
    label.textContent = message;
    statusBanner.appendChild(label);
    statusBanner.hidden = false;
    if (type === "success") {
      statusDismissTimer = setTimeout(clearStatus, STATUS_AUTO_DISMISS_MS);
    }
  }

  function clearStatus() {
    clearStatusTimer();
    statusBanner.hidden = true;
    statusBanner.innerHTML = "";
    statusBanner.className = "status-banner";
  }

  function summarizeSavedItems(items) {
    let files = 0;
    let imagesOnly = true;
    let notes = 0;
    for (const item of items) {
      if (item.kind === "note") {
        notes += 1;
      } else {
        files += 1;
        if (!isImageLike(item.name, item.contentType)) {
          imagesOnly = false;
        }
      }
    }
    const parts = [];
    if (files > 0) {
      const singular = imagesOnly ? "photo" : "file";
      const plural = imagesOnly ? "photos" : "files";
      parts.push(files === 1 ? "1 " + singular : files + " " + plural);
    }
    if (notes > 0) {
      parts.push(notes === 1 ? "1 note" : notes + " notes");
    }
    if (parts.length === 0) {
      return "Saved to PC.";
    }
    return "Saved " + parts.join(" and ") + " to PC.";
  }

  function clearReconnectTimer() {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function scheduleReconnect(resetBackoff) {
    if (connState !== "disconnected" || document.visibilityState !== "visible") {
      clearReconnectTimer();
      return;
    }
    if (resetBackoff) {
      reconnectAttempt = 0;
    }
    clearReconnectTimer();
    const idx = Math.min(reconnectAttempt, RECONNECT_BACKOFF_MS.length - 1);
    const delay = RECONNECT_BACKOFF_MS[idx];
    reconnectAttempt += 1;
    reconnectTimer = setTimeout(function () {
      reconnectTimer = null;
      probeHealth();
    }, delay);
  }

  function setConnectionState(nextState) {
    connState = nextState;
    form.classList.toggle("is-offline", nextState !== "connected");

    if (nextState === "connected") {
      clearReconnectTimer();
      reconnectAttempt = 0;
      connPill.classList.remove("is-disconnected", "is-reconnecting");
      connPill.classList.add("is-connected");
      connPillText.textContent = "Connected";
      connectionBanner.hidden = true;
    } else if (nextState === "revoked") {
      clearStatus();
      clearReconnectTimer();
      closeEventStream();
      connPill.classList.remove("is-connected", "is-reconnecting");
      connPill.classList.add("is-disconnected");
      connPillText.textContent = "QR reset";
      connectionBanner.innerHTML =
        "<strong>QR code was reset.</strong> Scan the new QR code on your PC to reconnect.";
      connectionBanner.hidden = false;
    } else {
      clearStatus();
      connPill.classList.remove("is-connected");
      connPill.classList.add("is-disconnected", "is-reconnecting");
      connPillText.textContent = "Offline · Reconnecting...";
      connectionBanner.hidden = true;
    }
    updateControls();
  }

  function closeEventStream() {
    if (eventSource) {
      eventSource.close();
      eventSource = null;
    }
  }

  async function probeHealth() {
    if (probingHealth || connState === "revoked") return;
    probingHealth = true;
    clearReconnectTimer();

    const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    const timeoutId = controller
      ? setTimeout(function () {
          controller.abort();
        }, 2000)
      : null;

    try {
      const res = await fetch("./health", {
        cache: "no-store",
        signal: controller ? controller.signal : undefined
      });
      if (res.ok) {
        lastActivityAt = Date.now();
        const wasDisconnected = connState !== "connected";
        setConnectionState("connected");
        if (
          wasDisconnected ||
          !eventSource ||
          (typeof EventSource !== "undefined" && eventSource.readyState === EventSource.CLOSED)
        ) {
          connectEvents();
        }
      } else if (res.status === 404 || res.status === 401 || res.status === 403) {
        closeEventStream();
        setConnectionState("revoked");
      } else {
        closeEventStream();
        setConnectionState("disconnected");
        scheduleReconnect(false);
      }
    } catch (_) {
      closeEventStream();
      setConnectionState("disconnected");
      scheduleReconnect(false);
    } finally {
      if (timeoutId !== null) {
        clearTimeout(timeoutId);
      }
      probingHealth = false;
    }
  }

  function connectEvents() {
    if (connState === "revoked" || typeof EventSource === "undefined") return;
    closeEventStream();

    const es = new EventSource("./events");
    eventSource = es;

    es.addEventListener("connected", function () {
      lastActivityAt = Date.now();
      setConnectionState("connected");
    });

    es.addEventListener("ping", function () {
      lastActivityAt = Date.now();
      if (connState !== "connected") {
        setConnectionState("connected");
      }
    });

    es.addEventListener("closing", function (evt) {
      let reason = "";
      try {
        const payload = evt && evt.data ? JSON.parse(evt.data) : null;
        reason = payload && payload.reason ? payload.reason : "";
      } catch (_) {
        reason = "";
      }

      closeEventStream();
      if (reason === "revoked") {
        setConnectionState("revoked");
      } else {
        setConnectionState("disconnected");
        scheduleReconnect(true);
      }
    });

    es.addEventListener("error", function () {
      if (connState === "revoked") return;
      closeEventStream();
      probeHealth();
    });
  }

  function handleSubmit(event) {
    event.preventDefault();
    if (isUploading || connState !== "connected") return;

    const noteText = noteInput.value.trim();
    if (selectedEntries.length === 0 && noteText.length === 0) {
      showStatus("error", "Select at least one file or enter a note.");
      return;
    }

    closeLightbox();
    clearStatus();
    isUploading = true;
    renderFiles();
    updateControls();
    progressWrap.hidden = false;
    setProgress(0);

    const formData = new FormData();
    for (const entry of selectedEntries) {
      formData.append("files", entry.file, entry.file.name);
    }
    if (noteText.length > 0) {
      formData.append("note", noteText);
    }

    const xhr = new XMLHttpRequest();
    xhr.open("POST", "./upload");

    xhr.upload.addEventListener("progress", function (e) {
      if (e.lengthComputable && e.total > 0) {
        setProgress((e.loaded / e.total) * 100);
      }
    });

    xhr.addEventListener("load", function () {
      isUploading = false;
      progressWrap.hidden = true;

      let data = null;
      try {
        data = JSON.parse(xhr.responseText);
      } catch (_) {
        data = null;
      }

      if (xhr.status >= 200 && xhr.status < 300 && data && data.ok) {
        clearFiles();
        noteInput.value = "";
        updateControls();
        showStatus("success", summarizeSavedItems(data.items || []));
      } else {
        renderFiles();
        updateControls();
        if (xhr.status === 404) {
          probeHealth();
        }
        const message =
          (data && data.error) || "Upload failed (HTTP " + xhr.status + ").";
        showStatus("error", message);
      }
    });

    function handleUploadInterruption(message) {
      isUploading = false;
      progressWrap.hidden = true;
      renderFiles();
      updateControls();
      probeHealth();
      showStatus("error", message);
    }

    xhr.addEventListener("error", function () {
      handleUploadInterruption("Network error. Check that QuickDrop is still open on your PC.");
    });

    xhr.addEventListener("abort", function () {
      handleUploadInterruption("Upload interrupted. Please try again.");
    });

    xhr.addEventListener("timeout", function () {
      handleUploadInterruption("Upload interrupted. Please try again.");
    });

    xhr.send(formData);
  }

  fileInput.addEventListener("change", function () {
    addFiles(fileInput.files);
    fileInput.value = "";
    fileInput.blur();
  });

  clearFilesBtn.addEventListener("click", function () {
    clearStatus();
    clearFiles();
  });

  noteInput.addEventListener("input", function () {
    clearStatus();
    updateControls();
  });

  clearNoteBtn.addEventListener("click", function () {
    clearStatus();
    noteInput.value = "";
    updateControls();
    noteInput.focus();
  });

  dropZone.addEventListener("dragover", function (e) {
    e.preventDefault();
    if (!isUploading) {
      dropZone.classList.add("is-dragover");
    }
  });

  dropZone.addEventListener("dragleave", function () {
    dropZone.classList.remove("is-dragover");
  });

  dropZone.addEventListener("drop", function (e) {
    e.preventDefault();
    dropZone.classList.remove("is-dragover");
    if (!isUploading && e.dataTransfer && e.dataTransfer.files) {
      addFiles(e.dataTransfer.files);
    }
  });

  previewGrid.addEventListener("dragover", function (e) {
    e.preventDefault();
    if (!isUploading) {
      previewGrid.classList.add("is-dragover");
    }
  });

  previewGrid.addEventListener("dragleave", function () {
    previewGrid.classList.remove("is-dragover");
  });

  previewGrid.addEventListener("drop", function (e) {
    e.preventDefault();
    previewGrid.classList.remove("is-dragover");
    if (!isUploading && e.dataTransfer && e.dataTransfer.files) {
      addFiles(e.dataTransfer.files);
    }
  });

  form.addEventListener("submit", handleSubmit);

  lightboxCloseBtn.addEventListener("click", closeLightbox);
  lightboxPrevBtn.addEventListener("click", function () {
    stepLightbox(-1);
  });
  lightboxNextBtn.addEventListener("click", function () {
    stepLightbox(1);
  });
  lightboxRemoveBtn.addEventListener("click", function () {
    if (!isUploading && lightboxIndex >= 0) {
      removeFileAt(lightboxIndex);
    }
  });
  lightbox.addEventListener("click", function (e) {
    if (e.target === lightbox || e.target === lightboxStage) {
      closeLightbox();
    }
  });
  lightboxStage.addEventListener(
    "touchstart",
    function (e) {
      if (e.touches && e.touches.length === 1) {
        touchStartX = e.touches[0].clientX;
        touchStartY = e.touches[0].clientY;
      } else {
        touchStartX = null;
        touchStartY = null;
      }
    },
    { passive: true }
  );
  lightboxStage.addEventListener(
    "touchend",
    function (e) {
      if (touchStartX === null || touchStartY === null || !e.changedTouches || e.changedTouches.length === 0) {
        touchStartX = null;
        touchStartY = null;
        return;
      }
      const dx = e.changedTouches[0].clientX - touchStartX;
      const dy = e.changedTouches[0].clientY - touchStartY;
      touchStartX = null;
      touchStartY = null;
      if (Math.abs(dx) >= 45 && Math.abs(dx) > Math.abs(dy) * 1.2) {
        stepLightbox(dx < 0 ? 1 : -1);
      }
    },
    { passive: true }
  );
  document.addEventListener("keydown", function (e) {
    if (lightbox.hidden) return;
    if (e.key === "Escape") {
      e.preventDefault();
      closeLightbox();
    } else if (e.key === "ArrowLeft") {
      e.preventDefault();
      stepLightbox(-1);
    } else if (e.key === "ArrowRight") {
      e.preventDefault();
      stepLightbox(1);
    }
  });

  function triggerImmediateCheck() {
    if (connState === "revoked") return;
    reconnectAttempt = 0;
    clearReconnectTimer();
    probeHealth();
  }

  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") {
      triggerImmediateCheck();
    } else {
      clearReconnectTimer();
    }
  });

  window.addEventListener("focus", function () {
    if (document.visibilityState === "visible") {
      triggerImmediateCheck();
    }
  });

  window.addEventListener("online", function () {
    if (document.visibilityState === "visible") {
      triggerImmediateCheck();
    }
  });

  setInterval(function () {
    if (
      connState === "connected" &&
      document.visibilityState === "visible" &&
      Date.now() - lastActivityAt > 18000
    ) {
      probeHealth();
    }
  }, 5000);

  updateControls();
  connectEvents();
})();
