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
  const previewVideo = document.getElementById("previewVideo");
  const previewAudioCard = document.getElementById("previewAudioCard");
  const previewAudioIcon = document.getElementById("previewAudioIcon");
  const previewAudioName = document.getElementById("previewAudioName");
  const previewAudioMeta = document.getElementById("previewAudioMeta");
  const previewAudio = document.getElementById("previewAudio");
  const previewFileCard = document.getElementById("previewFileCard");
  const previewFileIcon = document.getElementById("previewFileIcon");
  const previewFileExt = document.getElementById("previewFileExt");
  const previewFileName = document.getElementById("previewFileName");
  const previewFileMeta = document.getElementById("previewFileMeta");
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
  const SVG_VIDEO =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="15" height="14" rx="2"></rect><polygon points="22 7 17 10.5 17 13.5 22 17 22 7"></polygon></svg>';
  const SVG_AUDIO =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle></svg>';
  const SVG_PDF =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="8" y1="13" x2="16" y2="13"></line><line x1="8" y1="17" x2="13" y2="17"></line></svg>';
  const SVG_ARCHIVE =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="21 8 21 21 3 21 3 8"></polyline><rect x="1" y="3" width="22" height="5" rx="1"></rect><line x1="10" y1="12" x2="14" y2="12"></line></svg>';
  const SVG_CODE =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="16 18 22 12 16 6"></polyline><polyline points="8 6 2 12 8 18"></polyline></svg>';
  const SVG_FILE =
    '<svg class="item-type-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>';

  const MAX_TEXT_PREVIEW_BYTES = 512 * 1024;
  const INLINE_IMAGE_TYPES = new Set(["image/jpeg", "image/jpg", "image/png", "image/gif", "image/webp", "image/bmp"]);
  const INLINE_IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "webp", "bmp"]);
  const ALL_IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff", "avif"]);
  const INLINE_VIDEO_TYPES = new Set(["video/mp4", "video/webm"]);
  const INLINE_VIDEO_EXTS = new Set(["mp4", "webm", "m4v"]);
  const ALL_VIDEO_EXTS = new Set(["mp4", "mov", "webm", "m4v", "mkv", "avi", "3gp"]);
  const INLINE_AUDIO_TYPES = new Set(["audio/mpeg", "audio/wav", "audio/wave", "audio/ogg", "application/ogg", "audio/mp4", "audio/webm"]);
  const INLINE_AUDIO_EXTS = new Set(["mp3", "wav", "ogg", "m4a"]);
  const ALL_AUDIO_EXTS = new Set(["mp3", "m4a", "wav", "ogg", "aac", "flac", "opus", "weba"]);
  const ARCHIVE_EXTS = new Set(["zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz"]);
  const DOC_EXTS = new Set(["doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp", "rtf"]);
  const TEXT_PREVIEW_EXTS = new Set([
    "txt", "md", "json", "csv", "log", "yaml", "yml", "toml", "ini", "xml",
    "js", "ts", "jsx", "tsx", "go", "py", "css", "html", "sql", "sh", "ps1", "c", "cpp", "h", "rs", "java"
  ]);

  function getFileExt(name) {
    if (!name) return "";
    const idx = name.lastIndexOf(".");
    if (idx <= 0 || idx === name.length - 1) return "";
    return name.slice(idx + 1).toLowerCase();
  }

  function categoryIconSVG(category) {
    switch (category) {
      case "note":
        return SVG_NOTE;
      case "image":
        return SVG_IMAGE;
      case "video":
        return SVG_VIDEO;
      case "audio":
        return SVG_AUDIO;
      case "pdf":
        return SVG_PDF;
      case "archive":
        return SVG_ARCHIVE;
      case "text":
        return SVG_CODE;
      default:
        return SVG_FILE;
    }
  }

  function classifyItem(item) {
    if (!item || item.kind === "note") {
      return { category: "note", ext: "txt", inlineImage: false, inlineVideo: false, inlineAudio: false, inlineText: false };
    }
    const ext = getFileExt(item.name);
    const ct = ((item.contentType || "").split(";")[0] || "").trim().toLowerCase();

    const inlineImage = INLINE_IMAGE_TYPES.has(ct) || INLINE_IMAGE_EXTS.has(ext);
    const isImage = inlineImage || ct.startsWith("image/") || ALL_IMAGE_EXTS.has(ext);
    const inlineVideo = INLINE_VIDEO_TYPES.has(ct) || INLINE_VIDEO_EXTS.has(ext);
    const isVideo = inlineVideo || ct.startsWith("video/") || ALL_VIDEO_EXTS.has(ext);
    const inlineAudio = INLINE_AUDIO_TYPES.has(ct) || INLINE_AUDIO_EXTS.has(ext);
    const isAudio = inlineAudio || ct.startsWith("audio/") || ALL_AUDIO_EXTS.has(ext);
    const isPDF = ct === "application/pdf" || ext === "pdf";
    const isArchive = ARCHIVE_EXTS.has(ext) || ct.includes("zip") || ct.includes("compressed");
    const isDoc = DOC_EXTS.has(ext) || ct.includes("wordprocessingml") || ct.includes("spreadsheetml") || ct.includes("presentationml");
    const isText = TEXT_PREVIEW_EXTS.has(ext) || ct.startsWith("text/") || ct === "application/json";
    const inlineText = TEXT_PREVIEW_EXTS.has(ext) && (item.size || 0) <= MAX_TEXT_PREVIEW_BYTES;

    let category = "file";
    if (isImage) category = "image";
    else if (isVideo) category = "video";
    else if (isAudio) category = "audio";
    else if (isPDF) category = "pdf";
    else if (isArchive) category = "archive";
    else if (isDoc) category = "doc";
    else if (isText) category = "text";

    return {
      category: category,
      ext: ext,
      inlineImage: inlineImage,
      inlineVideo: inlineVideo,
      inlineAudio: inlineAudio,
      inlineText: inlineText
    };
  }

  function buildThumbBadge(info) {
    const wrap = document.createElement("div");
    wrap.className = "item-file-badge";
    wrap.innerHTML = categoryIconSVG(info.category);
    if (info.ext) {
      const extLabel = document.createElement("span");
      extLabel.className = "item-file-ext";
      extLabel.textContent = info.ext.slice(0, 5).toUpperCase();
      wrap.appendChild(extLabel);
    }
    return wrap;
  }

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
    const info = classifyItem(item);
    const parts = [];
    if (info.ext && info.category !== "image") {
      parts.push(info.ext.toUpperCase());
    }
    parts.push(formatBytes(item.size || 0));
    if (timeLabel) {
      parts.push(timeLabel);
    }
    return parts.join(" · ");
  }

  async function copyItemWithFeedback(item, btn, timerSetter, timerGetter) {
    btn.disabled = true;
    try {
      const res = await postAction("./items/" + encodeURIComponent(item.id) + "/copy");
      const prevTimer = timerGetter();
      if (prevTimer) clearTimeout(prevTimer);
      btn.classList.add("is-copied");
      const msgLower = (res.message || "").toLowerCase();
      const copiedLabel =
        item.kind === "note"
          ? "Copied text"
          : msgLower.includes("file")
            ? "Copied file"
            : "Copied image";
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

  function resetPreviewMedia() {
    previewImg.hidden = true;
    previewImg.onerror = null;
    previewImg.removeAttribute("src");
    previewImg.alt = "";

    previewVideo.hidden = true;
    previewVideo.onerror = null;
    try {
      previewVideo.pause();
    } catch (_) {
      // Ignore pause errors.
    }
    previewVideo.removeAttribute("src");
    previewVideo.load();

    previewAudioCard.hidden = true;
    previewAudio.onerror = null;
    try {
      previewAudio.pause();
    } catch (_) {
      // Ignore pause errors.
    }
    previewAudio.removeAttribute("src");
    previewAudio.load();

    previewFileCard.hidden = true;
    previewFileName.textContent = "";
    previewFileMeta.textContent = "";
    previewFileExt.hidden = true;
    previewFileExt.textContent = "";

    previewNoteCard.hidden = true;
    previewNoteText.classList.remove("is-code");
    previewNoteText.textContent = "";

    previewError.hidden = true;
    previewError.textContent = "";
  }

  function showPreviewFileCard(item, info) {
    resetPreviewMedia();
    previewFileIcon.innerHTML = categoryIconSVG(info.category);
    if (info.ext) {
      previewFileExt.textContent = info.ext.slice(0, 8).toUpperCase();
      previewFileExt.hidden = false;
    }
    previewFileName.textContent = item.name || "Received file";
    previewFileMeta.textContent = formatItemSubtitle(item);
    previewFileCard.hidden = false;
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
    resetPreviewMedia();

    if (lastFocusedBeforePreview && lastFocusedBeforePreview.isConnected) {
      lastFocusedBeforePreview.focus({ preventScroll: true });
    }
    lastFocusedBeforePreview = null;
  }

  async function openPreview(id) {
    const item = itemsByID.get(id);
    if (!item) return;

    const info = classifyItem(item);
    lastFocusedBeforePreview = document.activeElement;
    activePreviewID = id;
    if (previewCopiedTimer) {
      clearTimeout(previewCopiedTimer);
      previewCopiedTimer = null;
    }
    previewCopyBtn.classList.remove("is-copied");
    previewCopyBtn.innerHTML = SVG_COPY + "<span>Copy</span>";
    previewCopyBtn.title =
      item.kind === "note"
        ? "Copy note text"
        : info.inlineImage
          ? "Copy image to clipboard"
          : "Copy file to clipboard";

    resetPreviewMedia();

    previewTitle.textContent = item.kind === "note" ? "Text note" : item.name || "File";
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

    if (info.inlineImage) {
      previewImg.alt = item.name || "Received photo";
      previewImg.onerror = function () {
        if (activePreviewID !== item.id) return;
        showPreviewFileCard(item, info);
      };
      previewImg.src = fileURL;
      previewImg.hidden = false;
      return;
    }

    if (info.inlineVideo) {
      previewVideo.onerror = function () {
        if (activePreviewID !== item.id) return;
        showPreviewFileCard(item, info);
      };
      previewVideo.src = fileURL;
      previewVideo.hidden = false;
      return;
    }

    if (info.inlineAudio) {
      previewAudioIcon.innerHTML = SVG_AUDIO;
      previewAudioName.textContent = item.name || "Audio file";
      previewAudioMeta.textContent = formatItemSubtitle(item);
      previewAudio.onerror = function () {
        if (activePreviewID !== item.id) return;
        showPreviewFileCard(item, info);
      };
      previewAudio.src = fileURL;
      previewAudioCard.hidden = false;
      return;
    }

    if (info.inlineText) {
      const seq = ++previewFetchSeq;
      try {
        const res = await fetch(fileURL, { cache: "no-store" });
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        if (!res.ok) {
          throw new Error("File is no longer available on disk.");
        }
        const rawText = await res.text();
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        previewNoteText.classList.add("is-code");
        previewNoteText.textContent = rawText;
        previewNoteCard.hidden = false;
        previewNoteCard.scrollTop = 0;
      } catch (_) {
        if (seq !== previewFetchSeq || activePreviewID !== item.id) return;
        showPreviewFileCard(item, info);
      }
      return;
    }

    showPreviewFileCard(item, info);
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

    const itemInfo = classifyItem(item);
    const thumbWrap = document.createElement("div");
    thumbWrap.className = "item-thumb-wrap";
    if (item.kind === "note") {
      thumbWrap.innerHTML = SVG_NOTE;
    } else if (itemInfo.inlineImage) {
      const img = document.createElement("img");
      img.className = "item-thumb";
      img.src = "./items/" + encodeURIComponent(item.id) + "/file";
      img.alt = item.name || "Received image";
      img.addEventListener("error", function () {
        thumbWrap.innerHTML = "";
        thumbWrap.appendChild(buildThumbBadge(itemInfo));
      });
      thumbWrap.appendChild(img);
    } else {
      thumbWrap.appendChild(buildThumbBadge(itemInfo));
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
    copyBtn.title =
      item.kind === "note"
        ? "Copy note text"
        : itemInfo.inlineImage
          ? "Copy image to clipboard"
          : "Copy file to clipboard";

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
