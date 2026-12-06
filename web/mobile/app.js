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

  /** @type {{ key: string, file: File, url: string }[]} */
  let selectedEntries = [];
  let isUploading = false;

  function fileKey(file) {
    return [file.name, file.size, file.lastModified].join("|");
  }

  function formatBytes(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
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
  }

  function clearFiles() {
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
    if (selectedEntries.length === 0) {
      previewGrid.hidden = true;
      fileCount.textContent = "None selected";
      clearFilesBtn.hidden = true;
      return;
    }

    previewGrid.hidden = false;
    clearFilesBtn.hidden = isUploading;
    fileCount.textContent =
      selectedEntries.length === 1
        ? "1 photo"
        : selectedEntries.length + " photos";

    selectedEntries.forEach((entry, idx) => {
      const item = document.createElement("li");
      item.className = "preview-item";

      const img = document.createElement("img");
      img.className = "preview-thumb";
      img.src = entry.url;
      img.alt = entry.file.name || "Selected photo";

      const meta = document.createElement("div");
      meta.className = "preview-meta";
      meta.textContent = formatBytes(entry.file.size);
      meta.title = entry.file.name;

      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "remove-btn";
      removeBtn.setAttribute("aria-label", "Remove " + (entry.file.name || "photo"));
      removeBtn.disabled = isUploading;
      removeBtn.innerHTML =
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg>';
      removeBtn.addEventListener("click", function () {
        removeFileAt(idx);
      });

      item.appendChild(img);
      item.appendChild(meta);
      item.appendChild(removeBtn);
      previewGrid.appendChild(item);
    });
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

    sendBtn.disabled = photoCount === 0 && !hasNote;
    if (photoCount > 0 && hasNote) {
      const photoWord = photoCount === 1 ? "1 photo" : photoCount + " photos";
      sendBtn.textContent = "Send " + photoWord + " and note";
    } else if (photoCount > 0) {
      sendBtn.textContent =
        photoCount === 1 ? "Send 1 photo" : "Send " + photoCount + " photos";
    } else if (hasNote) {
      sendBtn.textContent = "Send note";
    } else {
      sendBtn.textContent = "Send";
    }
  }

  function setProgress(percent) {
    const clamped = Math.max(0, Math.min(100, Math.round(percent)));
    progressFill.style.width = clamped + "%";
    progressBar.setAttribute("aria-valuenow", String(clamped));
    progressText.textContent = clamped + "%";
  }

  function showStatus(type, message) {
    statusBanner.className = "status-banner " + (type === "success" ? "is-success" : "is-error");
    statusBanner.textContent = message;
    statusBanner.hidden = false;
  }

  function clearStatus() {
    statusBanner.hidden = true;
    statusBanner.textContent = "";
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

  function handleSubmit(event) {
    event.preventDefault();
    if (isUploading) return;

    const noteText = noteInput.value.trim();
    if (selectedEntries.length === 0 && noteText.length === 0) {
      showStatus("error", "Select at least one photo or enter a note.");
      return;
    }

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
        const message =
          (data && data.error) || "Upload failed (HTTP " + xhr.status + ").";
        showStatus("error", message);
      }
    });

    xhr.addEventListener("error", function () {
      isUploading = false;
      progressWrap.hidden = true;
      renderFiles();
      updateControls();
      showStatus("error", "Network error. Check that QuickDrop is still open on your PC.");
    });

    xhr.send(formData);
  }

  fileInput.addEventListener("change", function () {
    addFiles(fileInput.files);
    fileInput.value = "";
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

  form.addEventListener("submit", handleSubmit);
  updateControls();
})();
