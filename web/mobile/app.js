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

  /** @type {{ key: string, file: File, url: string }[]} */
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
      selectedEntries.push({
        key: key,
        file: file,
        url: URL.createObjectURL(file)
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
    const countLabel =
      selectedEntries.length === 1
        ? "1 photo"
        : selectedEntries.length + " photos";
    fileCount.textContent = countLabel + " · " + formatSummaryBytes(totalBytes);

    selectedEntries.forEach((entry, idx) => {
      const item = document.createElement("li");
      item.className = "preview-item";

      const openBtn = document.createElement("button");
      openBtn.type = "button";
      openBtn.className = "preview-open-btn";
      openBtn.setAttribute("aria-label", "Preview " + (entry.file.name || "photo"));
      openBtn.addEventListener("click", function () {
        openLightbox(idx);
      });

      const img = document.createElement("img");
      img.className = "preview-thumb";
      img.src = entry.url;
      img.alt = entry.file.name || "Selected photo";

      openBtn.appendChild(img);

      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "remove-btn";
      removeBtn.setAttribute("aria-label", "Remove " + (entry.file.name || "photo"));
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
    addTile.setAttribute("aria-label", "Add more photos");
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

  function closeLightbox() {
    if (lightbox.hidden) return;
    lightbox.hidden = true;
    lightboxImg.removeAttribute("src");
    lightboxImg.alt = "";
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
    lightboxImg.src = entry.url;
    lightboxImg.alt = entry.file.name || "Selected photo";

    lightboxCounter.hidden = total <= 1;
    lightboxCounter.textContent = total > 1 ? lightboxIndex + 1 + " / " + total : "";

    const name = entry.file.name || "Photo";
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

  function formatSendLabel(photoCount, hasNote) {
    if (photoCount > 0 && hasNote) {
      const photoWord = photoCount === 1 ? "1 photo" : photoCount + " photos";
      return "Send " + photoWord + " and note";
    }
    if (photoCount > 0) {
      return photoCount === 1 ? "Send 1 photo" : "Send " + photoCount + " photos";
    }
    if (hasNote) {
      return "Send note";
    }
    return "Send";
  }

  function updateControls() {
    const photoCount = selectedEntries.length;
    const hasNote = noteInput.value.trim().length > 0;

    clearNoteBtn.hidden = !hasNote || isUploading;
    clearFilesBtn.hidden = photoCount === 0 || isUploading;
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
      sendBtn.textContent = formatSendLabel(photoCount, hasNote);
      return;
    }

    sendBtn.disabled = photoCount === 0 && !hasNote;
    sendBtn.textContent = formatSendLabel(photoCount, hasNote);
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
    let notes = 0;
    for (const item of items) {
      if (item.kind === "note") {
        notes += 1;
      } else {
        files += 1;
      }
    }
    const parts = [];
    if (files > 0) {
      parts.push(files === 1 ? "1 photo" : files + " photos");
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
      showStatus("error", "Select at least one photo or enter a note.");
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
