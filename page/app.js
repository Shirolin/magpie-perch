(() => {
  const DEFAULTS = {
    theme: "follow",
    style: "glass",
    barColorMode: "status",
    opacity: 0.85,
    refreshIntervalSec: 0,
    warnThresholdPct: 80,
    port: 0,
    hiddenAccounts: [],
    accountOrder: [],
    percentMode: "follow",
    showHeader: true,
    showResetCountdown: true,
    showPlanBadge: true,
    showPaceMarks: true,
    showSparkline: true,
    alwaysOnTop: true,
    startHidden: false,
    positionPreset: "free",
    alertMode: "follow",
    accountsFollow: false,
    providerIconMode: "logo",
    providerLogos: {},
    notchShow: "hover",
    notchSlots: [],
    notchEdge: "right",
    surface: "hud",
    taskbarMode: "off",
    notchRecentreAt: 0,
    notchScale: 1,
    notchBorderWidth: 2.5,
    notchBorderOpacity: 0.15,
    notchBorderColor: "#ffffff",
    notchWeeklyRing: "outside",
    notchWeeklyRingDashed: false,
    notchAdaptiveOff: false,
    notchAA: "ssaa",
    notchColorTransition: "hard_step",
    notchWatchPct: 0,
    notchCriticalPct: 100,
    notchResetAlerts: true,
    notchResetSound: true,
    knownAccounts: [],
  };

  const THEME_MODES = ["follow", "light", "dark"];
  const HUD_STYLES = ["glass", "rings", "numbers", "tabs"];
  const BAR_COLOR_MODES = ["status", "provider"];
  const POSITION_PRESETS = ["free", "top-right", "top-left", "bottom-right", "bottom-left"];
  const ALERT_MODES = ["off", "follow", "warn", "critical"];
  const PERCENT_MODES = ["follow", "remaining", "used"];
  const ICON_MODES = ["logo", "monogram", "dot", "off"];
  const NOTCH_SHOWS = ["show", "hover", "hide"];
  const NOTCH_EDGES = ["right", "left", "top", "bottom"];
  const DISPLAY_SURFACES = ["hud", "notch", "taskbar"];
  const IS_WINDOWS = /Win/i.test(navigator.platform || "") || /Windows/i.test(navigator.userAgent || "");
  const TASKBAR_MODES = ["off", "left", "right"];
  const NOTCH_WEEKLY = ["off", "inside", "outside"];
  const NOTCH_AAS = ["off", "subpixel", "vector", "ssaa", "ssaa8x", "ultra"];
  const NOTCH_TRANSITIONS = ["hard_step", "ramp"];
  const HEX_COLOR_RE = /^#[0-9a-f]{6}$/;
  const USER_FIELDS = [
    "theme",
    "style",
    "barColorMode",
    "opacity",
    "refreshIntervalSec",
    "warnThresholdPct",
    "port",
    "hiddenAccounts",
    "accountOrder",
    "percentMode",
    "showHeader",
    "showResetCountdown",
    "showPlanBadge",
    "showPaceMarks",
    "showSparkline",
    "alwaysOnTop",
    "startHidden",
    "positionPreset",
    "alertMode",
    "accountsFollow",
    "providerIconMode",
    "notchShow",
    "notchSlots",
    "notchEdge",
    "surface",
    "taskbarMode",
    "notchRecentreAt",
    "notchScale",
    "notchBorderWidth",
    "notchBorderOpacity",
    "notchBorderColor",
    "notchWeeklyRing",
    "notchWeeklyRingDashed",
    "notchAdaptiveOff",
    "notchAA",
    "notchColorTransition",
    "notchWatchPct",
    "notchCriticalPct",
    "notchResetAlerts",
    "notchResetSound",
  ];
  const MAX_LOGO_CHARS = 256 * 1024;
  const MAX_LOGO_TOTAL = 256 * 1024;
  const MAX_LOGO_COUNT = 32;

  const MIN_SAVE_GAP_MS = 1100; // Magpie enforces at most 1 options.set() call per second.

  const statusEl = document.getElementById("save-status");
  const actionStatusEl = document.getElementById("action-status");
  const confirmDialog = document.getElementById("confirm-dialog");
  const confirmTitleEl = document.getElementById("confirm-title");
  const confirmMessageEl = document.getElementById("confirm-message");
  const confirmCancelBtn = document.getElementById("confirm-cancel");
  const confirmOkBtn = document.getElementById("confirm-ok");
  const helperErrorBanner = document.getElementById("helper-error-banner");
  const helperErrorText = document.getElementById("helper-error-text");
  const opacityInput = document.getElementById("opacity");
  const opacityVal = document.getElementById("opacity-val");
  const warnInput = document.getElementById("warn-threshold");
  const warnVal = document.getElementById("warn-threshold-val");
  const portInput = document.getElementById("port");
  const intervalBtns = Array.from(document.querySelectorAll("#interval-group .seg-btn"));
  const styleOptions = Array.from(document.querySelectorAll(".style-option"));
  const styleCard = document.getElementById("style-card");
  const styleInactiveNote = document.getElementById("style-inactive-note");
  const surfaceBtns = Array.from(document.querySelectorAll("#surface-group .surface-option"));
  const accountsList = document.getElementById("accounts-list");
  const btnShowAll = document.getElementById("btn-show-all");
  const btnHideAll = document.getElementById("btn-hide-all");
  const btnReset = document.getElementById("btn-reset");
  const themeBtns = Array.from(document.querySelectorAll("#theme-group .seg-btn"));
  const percentBtns = Array.from(document.querySelectorAll("#percent-group .seg-btn"));
  const alertBtns = Array.from(document.querySelectorAll("#alert-group .seg-btn"));
  const iconBtns = Array.from(document.querySelectorAll("#icon-group .seg-btn"));
  const barColorBtns = Array.from(document.querySelectorAll("#bar-color-group .seg-btn"));
  const showHeaderInput = document.getElementById("show-header");
  const showResetInput = document.getElementById("show-reset");
  const showPlanInput = document.getElementById("show-plan");
  const showPaceInput = document.getElementById("show-pace");
  const showSparklineInput = document.getElementById("show-sparkline");
  const alwaysOnTopInput = document.getElementById("always-on-top");
  const accountsFollowInput = document.getElementById("accounts-follow");
  const taskbarModeBtns = Array.from(document.querySelectorAll("#taskbar-mode-group .seg-btn"));
  const taskbarBlock = document.getElementById("taskbar-block");
  const notchScaleInput = document.getElementById("notch-scale");
  const notchScaleVal = document.getElementById("notch-scale-val");
  const notchWeeklyBtns = Array.from(document.querySelectorAll("#notch-weekly-group .seg-btn"));
  const notchSlotsEl = document.getElementById("notch-slots");
  const notchBorderWidthInput = document.getElementById("notch-border-width");
  const notchBorderWidthVal = document.getElementById("notch-border-width-val");
  const notchBorderOpacityInput = document.getElementById("notch-border-opacity");
  const notchBorderOpacityVal = document.getElementById("notch-border-opacity-val");
  const searchInput = document.getElementById("settings-search");
  const searchEmpty = document.getElementById("search-empty");
  const advancedCard = document.getElementById("advanced-card");
  const styleRadios = styleOptions.map((label) => label.querySelector('input[type="radio"]'));
  const settingBlocks = Array.from(document.querySelectorAll(".setting-block[data-setting]"));
  const styleScopeBlocks = Array.from(document.querySelectorAll("[data-style-scope]"));
  const borderDependRows = Array.from(document.querySelectorAll('[data-depends-on="notchBorderWidth"]'));
  const searchableBlocks = Array.from(document.querySelectorAll(".searchable"));
  const styleSections = Array.from(document.querySelectorAll("section.card, details.card")).filter(
    (section) => section !== advancedCard,
  );
  const advancedGroups = advancedCard ? Array.from(advancedCard.querySelectorAll(".advanced-group")) : [];

  let state = { ...DEFAULTS };
  let rawOptions = {};
  let lastSynced = null;
  let logosDirty = false;
  let knownProvidersSig = "";
  let lastSavedAt = 0;
  let saveTimer = null;
  let saving = false;
  let pendingSave = false;
  let pendingConfirm = null;
  let searchIndex = null;
  let scopeStyleCache = null;
  let borderOffCache = null;
  let accountsSig = null;
  let notchSlotsSig = null;

  function sameValue(a, b) {
    if (Object.is(a, b)) return true;
    if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
    if (Array.isArray(a) !== Array.isArray(b)) return false;
    if (Array.isArray(a)) {
      if (a.length !== b.length) return false;
      for (let i = 0; i < a.length; i++) {
        if (!sameValue(a[i], b[i])) return false;
      }
      return true;
    }
    const keysA = Object.keys(a);
    const keysB = Object.keys(b);
    if (keysA.length !== keysB.length) return false;
    for (const key of keysA) {
      if (!Object.prototype.hasOwnProperty.call(b, key)) return false;
      if (!sameValue(a[key], b[key])) return false;
    }
    return true;
  }

  function sameSig(prev, next) {
    if (!prev || prev.length !== next.length) return false;
    for (let i = 0; i < next.length; i++) {
      if (!sameValue(prev[i], next[i])) return false;
    }
    return true;
  }

  const bridge = typeof magpie !== "undefined" ? magpie : null;
  const i18n = globalThis.PerchI18n;
  const t = (text) => (i18n ? i18n.t(text) : text);

  let status = ["Reading settings…", ""];

  function setStatus(text, kind) {
    status = [text, kind || ""];
    renderStatus();
  }

  function renderStatus() {
    statusEl.textContent = t(status[0]);
    statusEl.className = "status-pill" + (status[1] ? " " + status[1] : "");
  }

  function announceAction(text) {
    if (!actionStatusEl) return;
    actionStatusEl.textContent = text;
  }

  function renderConfirmDialogText() {
    if (!pendingConfirm || !confirmDialog) return;
    const copy = pendingConfirm.getText();
    setText(confirmTitleEl, copy.title);
    setText(confirmMessageEl, copy.message);
    setText(confirmOkBtn, copy.confirmLabel);
    setText(confirmCancelBtn, t("Cancel"));
  }

  function restoreConfirmFocus(target, fallback) {
    if (target && target.isConnected && !target.disabled) {
      target.focus();
      return;
    }
    if (fallback && fallback.isConnected && !fallback.disabled) {
      fallback.focus();
    }
  }

  function openConfirmDialog({ getText, triggerEl, fallbackFocusEl, onConfirm }) {
    if (!confirmDialog || confirmDialog.open) return;
    pendingConfirm = { getText, triggerEl, fallbackFocusEl, onConfirm };
    announceAction("");
    renderConfirmDialogText();
    if (typeof confirmDialog.showModal === "function") {
      confirmDialog.showModal();
    } else {
      confirmDialog.setAttribute("open", "");
    }
    if (confirmCancelBtn) confirmCancelBtn.focus();
  }

  function translateStatic() {
    for (const node of document.querySelectorAll("[data-i18n]")) {
      node.textContent = t(node.getAttribute("data-i18n"));
    }
    for (const node of document.querySelectorAll("[data-i18n-placeholder]")) {
      node.placeholder = t(node.getAttribute("data-i18n-placeholder"));
    }
    for (const node of document.querySelectorAll("[data-i18n-aria-label]")) {
      node.setAttribute("aria-label", t(node.getAttribute("data-i18n-aria-label")));
    }
    searchIndex = null;
    renderStatus();
    renderConfirmDialogText();
  }

  function normalize(raw) {
    const src = raw && typeof raw === "object" ? raw : {};
    const style = HUD_STYLES.includes(src.style) ? src.style : src.style === "minimal" ? "numbers" : src.style === "tab" || src.style === "codex" ? "tabs" : "glass";
    const barColorMode = BAR_COLOR_MODES.includes(src.barColorMode) ? src.barColorMode : src.barColorMode === "brand" ? "provider" : "status";
    let opacity = Number(src.opacity);
    if (!Number.isFinite(opacity) || opacity <= 0) opacity = DEFAULTS.opacity;
    opacity = Math.max(0.3, Math.min(1.0, Math.round(opacity * 100) / 100));

    let refreshIntervalSec = Number(src.refreshIntervalSec);
    if (!Number.isFinite(refreshIntervalSec) || refreshIntervalSec <= 0) {
      refreshIntervalSec = 0;
    } else {
      refreshIntervalSec = Math.max(10, Math.min(300, Math.round(refreshIntervalSec)));
    }

    let warnThresholdPct = Number(src.warnThresholdPct);
    if (!Number.isFinite(warnThresholdPct) || warnThresholdPct <= 0) {
      warnThresholdPct = DEFAULTS.warnThresholdPct;
    }
    warnThresholdPct = Math.max(50, Math.min(95, Math.round(warnThresholdPct)));

    let port = Number(src.port);
    if (!Number.isInteger(port) || port < 0 || port >= 65536) port = 0;

    const hiddenAccounts = Array.isArray(src.hiddenAccounts)
      ? src.hiddenAccounts.filter((v) => typeof v === "string" && v.trim().length > 0)
      : [];

    const accountOrder = Array.isArray(src.accountOrder)
      ? src.accountOrder.filter((v) => typeof v === "string" && v.trim().length > 0)
      : [];

    const knownAccounts = Array.isArray(src.knownAccounts)
      ? src.knownAccounts.filter((a) => a && typeof a.pin === "string" && a.pin.trim().length > 0)
      : [];

    const rawTheme = typeof src.theme === "string" ? src.theme.trim().toLowerCase() : "";
    const theme = THEME_MODES.includes(rawTheme) ? rawTheme : "follow";
    const percentMode = PERCENT_MODES.includes(src.percentMode) ? src.percentMode : "follow";
    const showHeader = src.showHeader !== false;
    const showResetCountdown = src.showResetCountdown !== false;
    const showPlanBadge = src.showPlanBadge !== false;
    const showPaceMarks = src.showPaceMarks !== false;
    const showSparkline = src.showSparkline !== false;
    const alwaysOnTop = src.alwaysOnTop !== false;
    const startHidden = src.startHidden === true;
    const positionPreset = POSITION_PRESETS.includes(src.positionPreset) ? src.positionPreset : "free";
    const alertMode = ALERT_MODES.includes(src.alertMode) ? src.alertMode : "follow";
    const accountsFollow = src.accountsFollow === true;
    const providerIconMode = ICON_MODES.includes(src.providerIconMode) ? src.providerIconMode : "logo";
    const providerLogos = normalizeProviderLogos(src.providerLogos);
    const notchShowRaw = typeof src.notchShow === "string" ? src.notchShow.trim().toLowerCase() : "";
    const notchShow = notchShowRaw === "show" || notchShowRaw === "always" ? "show" : notchShowRaw === "hide" || notchShowRaw === "hidden" ? "hide" : "hover";
    const notchSlots = Array.isArray(src.notchSlots)
      ? Array.from(new Set(src.notchSlots.filter((v) => typeof v === "string").map((v) => v.trim()).filter((v) => v.length > 0)))
      : [];
    const notchEdge = NOTCH_EDGES.includes(src.notchEdge) ? src.notchEdge : "right";
    const rawTaskbarMode = typeof src.taskbarMode === "string" ? src.taskbarMode.trim().toLowerCase() : "";
    const parsedTaskbarMode = TASKBAR_MODES.includes(rawTaskbarMode) ? rawTaskbarMode : "off";
    const rawSurface = typeof src.surface === "string" ? src.surface.trim().toLowerCase() : "";
    let surface = DISPLAY_SURFACES.includes(rawSurface) ? rawSurface : parsedTaskbarMode !== "off" ? "taskbar" : "hud";
    if (!IS_WINDOWS && surface === "taskbar") surface = "hud";
    const taskbarMode = surface === "taskbar" && parsedTaskbarMode === "off" ? "left" : parsedTaskbarMode;
    let notchRecentreAt = Number(src.notchRecentreAt);
    if (!Number.isFinite(notchRecentreAt) || notchRecentreAt < 0) notchRecentreAt = 0;
    notchRecentreAt = Math.floor(notchRecentreAt);

    let notchScale = Number(src.notchScale);
    if (!Number.isFinite(notchScale) || notchScale <= 0) notchScale = 1;
    notchScale = Math.round(Math.max(0.5, Math.min(1.25, notchScale)) * 20) / 20;

    let notchBorderWidth = Number(src.notchBorderWidth);
    if (!Number.isFinite(notchBorderWidth)) notchBorderWidth = DEFAULTS.notchBorderWidth;
    notchBorderWidth = Math.round(Math.max(0, Math.min(3, notchBorderWidth)) * 100) / 100;

    let notchBorderOpacity = Number(src.notchBorderOpacity);
    if (!Number.isFinite(notchBorderOpacity)) notchBorderOpacity = DEFAULTS.notchBorderOpacity;
    notchBorderOpacity = Math.round(Math.max(0, Math.min(1, notchBorderOpacity)) * 100) / 100;

    const rawBorderColor = typeof src.notchBorderColor === "string" ? src.notchBorderColor.trim().toLowerCase() : "";
    const notchBorderColor = HEX_COLOR_RE.test(rawBorderColor) ? rawBorderColor : DEFAULTS.notchBorderColor;

    const rawWeekly = typeof src.notchWeeklyRing === "string" ? src.notchWeeklyRing.trim().toLowerCase() : "";
    const notchWeeklyRing = NOTCH_WEEKLY.includes(rawWeekly) ? rawWeekly : "outside";
    const notchWeeklyRingDashed = src.notchWeeklyRingDashed === true;
    const notchAdaptiveOff = src.notchAdaptiveOff === true;
    const rawAA = typeof src.notchAA === "string" ? src.notchAA.trim().toLowerCase() : "";
    const notchAA = NOTCH_AAS.includes(rawAA) ? rawAA : "ssaa";
    const rawTransition = typeof src.notchColorTransition === "string" ? src.notchColorTransition.trim().toLowerCase() : "";
    const notchColorTransition = NOTCH_TRANSITIONS.includes(rawTransition) ? rawTransition : "hard_step";

    let notchWatchPct = Number(src.notchWatchPct);
    if (!Number.isFinite(notchWatchPct)) notchWatchPct = 0;
    notchWatchPct = Math.max(0, Math.min(95, Math.round(notchWatchPct)));

    let notchCriticalPct = Number(src.notchCriticalPct);
    if (!Number.isFinite(notchCriticalPct) || notchCriticalPct <= 0) notchCriticalPct = 100;
    notchCriticalPct = Math.max(50, Math.min(100, Math.round(notchCriticalPct)));

    const notchResetAlerts = src.notchResetAlerts !== false;
    const notchResetSound = src.notchResetSound !== false;

    return {
      theme,
      style,
      barColorMode,
      opacity,
      refreshIntervalSec,
      warnThresholdPct,
      port,
      hiddenAccounts,
      accountOrder,
      percentMode,
      showHeader,
      showResetCountdown,
      showPlanBadge,
      showPaceMarks,
      showSparkline,
      alwaysOnTop,
      startHidden,
      positionPreset,
      alertMode,
      accountsFollow,
      providerIconMode,
      providerLogos,
      notchShow,
      notchSlots,
      notchEdge,
      surface,
      taskbarMode,
      notchRecentreAt,
      notchScale,
      notchBorderWidth,
      notchBorderOpacity,
      notchBorderColor,
      notchWeeklyRing,
      notchWeeklyRingDashed,
      notchAdaptiveOff,
      notchAA,
      notchColorTransition,
      notchWatchPct,
      notchCriticalPct,
      notchResetAlerts,
      notchResetSound,
      knownAccounts,
    };
  }

  function normalizeProviderLogos(raw) {
    const out = {};
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return out;
    const keys = Object.keys(raw).sort();
    let total = 0;
    for (const rawKey of keys) {
      if (Object.keys(out).length >= MAX_LOGO_COUNT) break;
      const key = rawKey.trim().toLowerCase();
      if (!/^[a-z0-9._-]+$/.test(key)) continue;
      const val = raw[rawKey];
      if (!val || typeof val !== "object" || typeof val.src !== "string") continue;
      if (!/^data:image\/(svg\+xml|png|jpeg|gif|x-icon|vnd\.microsoft\.icon);base64,/.test(val.src)) continue;
      if (val.src.length > MAX_LOGO_CHARS || total + val.src.length > MAX_LOGO_TOTAL) continue;
      out[key] = val.mono === true ? { src: val.src, mono: true } : { src: val.src };
      total += val.src.length;
    }
    return out;
  }

  function clone(value) {
    return JSON.parse(JSON.stringify(value));
  }

  function syncSliderFill(input) {
    const min = Number(input.min);
    const max = Number(input.max);
    const val = Number(input.value);
    const pct = max > min ? ((val - min) / (max - min)) * 100 : 0;
    const fill = pct.toFixed(2) + "%";
    if (input._fill === fill) return;
    input._fill = fill;
    input.style.setProperty("--fill", fill);
  }

  function setText(el, value) {
    if (el && el.textContent !== value) el.textContent = value;
  }

  function setValue(el, value) {
    if (el && el.value !== value) el.value = value;
  }

  function setChecked(el, value) {
    if (el && el.checked !== value) el.checked = value;
  }

  function setHidden(el, value) {
    if (el && el.hidden !== value) el.hidden = value;
  }

  function syncSegmentedGroup(buttons, isActive) {
    for (const btn of buttons) {
      const active = Boolean(isActive(btn));
      btn.classList.toggle("active", active);
      const pressed = active ? "true" : "false";
      if (btn.getAttribute("aria-pressed") !== pressed) {
        btn.setAttribute("aria-pressed", pressed);
      }
    }
  }

  function render() {
    for (let i = 0; i < styleOptions.length; i++) {
      const label = styleOptions[i];
      const radio = styleRadios[i];
      const active = label.dataset.style === state.style;
      label.classList.toggle("active", active);
      if (radio) setChecked(radio, active);
    }

    const opPct = Math.round(state.opacity * 100);
    setValue(opacityInput, String(opPct));
    setText(opacityVal, opPct + "%");
    syncSliderFill(opacityInput);

    setValue(warnInput, String(state.warnThresholdPct));
    setText(warnVal, state.warnThresholdPct + "%");
    syncSliderFill(warnInput);

    syncSegmentedGroup(intervalBtns, (btn) => Number(btn.dataset.sec) === state.refreshIntervalSec);
    syncSegmentedGroup(themeBtns, (btn) => btn.dataset.theme === state.theme);
    syncSegmentedGroup(percentBtns, (btn) => btn.dataset.percent === state.percentMode);
    syncSegmentedGroup(alertBtns, (btn) => btn.dataset.alert === state.alertMode);
    syncSegmentedGroup(iconBtns, (btn) => btn.dataset.icon === state.providerIconMode);
    syncSegmentedGroup(barColorBtns, (btn) => btn.dataset.barColor === state.barColorMode);

    for (const btn of surfaceBtns) {
      const active = btn.dataset.surface === state.surface;
      btn.classList.toggle("active", active);
      const aria = active ? "true" : "false";
      if (btn.getAttribute("aria-checked") !== aria) btn.setAttribute("aria-checked", aria);
    }
    if (styleCard) styleCard.classList.toggle("surface-inactive", state.surface !== "hud");
    setHidden(styleInactiveNote, state.surface === "hud");
    const helperErr = rawOptions && typeof rawOptions.helperError === "string" ? rawOptions.helperError.trim() : "";
    setHidden(helperErrorBanner, !helperErr);
    setText(helperErrorText, helperErr);
    setHidden(taskbarBlock, !IS_WINDOWS || state.surface !== "taskbar");
    for (const btn of surfaceBtns) {
      if (btn.dataset.windowsOnly === "true") setHidden(btn, !IS_WINDOWS);
    }

    syncSegmentedGroup(taskbarModeBtns, (btn) => btn.dataset.taskbarMode === state.taskbarMode);

    if (notchScaleInput) {
      const scalePct = Math.round(state.notchScale * 100);
      setValue(notchScaleInput, String(scalePct));
      setText(notchScaleVal, scalePct + "%");
      syncSliderFill(notchScaleInput);
    }

    syncSegmentedGroup(notchWeeklyBtns, (btn) => btn.dataset.notchWeekly === state.notchWeeklyRing);

    setValue(notchBorderWidthInput, String(state.notchBorderWidth));
    setText(notchBorderWidthVal, state.notchBorderWidth + "px");
    syncSliderFill(notchBorderWidthInput);

    setValue(notchBorderOpacityInput, String(Math.round(state.notchBorderOpacity * 100)));
    setText(notchBorderOpacityVal, Math.round(state.notchBorderOpacity * 100) + "%");
    syncSliderFill(notchBorderOpacityInput);

    applyBorderDependency();

    setChecked(showHeaderInput, state.showHeader);
    setChecked(showResetInput, state.showResetCountdown);
    setChecked(showPlanInput, state.showPlanBadge);
    setChecked(showPaceInput, state.showPaceMarks);
    setChecked(showSparklineInput, state.showSparkline);
    setChecked(alwaysOnTopInput, state.alwaysOnTop);
    setChecked(accountsFollowInput, state.accountsFollow);

    setValue(portInput, state.port > 0 ? String(state.port) : "");
    portInput.classList.remove("invalid");
    if (portInput.hasAttribute("aria-invalid")) portInput.removeAttribute("aria-invalid");

    renderAccounts();
    renderNotchSlots();
    applyScopeVisibility();
    applySearch();
  }

  function applyScopeVisibility() {
    if (scopeStyleCache === state.style) return;
    scopeStyleCache = state.style;
    for (const block of styleScopeBlocks) {
      const scopes = String(block.dataset.styleScope || "").split(/\s+/).filter(Boolean);
      block.hidden = !scopes.includes(state.style);
    }
  }

  function applyBorderDependency() {
    const borderOff = state.notchBorderWidth <= 0;
    if (borderOffCache === borderOff) return;
    borderOffCache = borderOff;
    notchBorderOpacityInput.disabled = borderOff;
    for (const row of borderDependRows) {
      row.classList.toggle("is-disabled", borderOff);
    }
  }

  function enhanceRows() {
    for (const block of settingBlocks) {
      const label = block.querySelector(".control-label");
      const key = block.dataset.setting;
      if (!label || !key || label.querySelector(".row-meta")) continue;
      const meta = document.createElement("div");
      meta.className = "row-meta";
      const note = document.createElement("span");
      note.className = "default-note";
      meta.appendChild(note);
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "item-reset";
      btn.textContent = "↺";
      btn.addEventListener("click", () => {
        if (!(key in DEFAULTS)) return;
        state[key] = clone(DEFAULTS[key]);
        render();
        scheduleSave();
      });
      meta.appendChild(btn);
      label.appendChild(meta);
    }
    renderRowMeta();
  }

  function renderRowMeta() {
    for (const block of settingBlocks) {
      const key = block.dataset.setting;
      const note = block.querySelector(".default-note");
      const btn = block.querySelector(".item-reset");
      if (note) note.textContent = t("Default") + ": " + t(block.dataset.default || "");
      if (btn) {
        const label = t("Reset this setting") + (key ? " (" + key + ")" : "");
        btn.title = t("Reset this setting");
        btn.setAttribute("aria-label", label);
      }
    }
  }

  function buildSearchIndex() {
    const sectionByEl = new Map(
      styleSections.map((el) => [
        el,
        { el, hidden: el.classList.contains("search-hidden"), visible: false },
      ]),
    );
    const groupByEl = new Map(
      advancedGroups.map((el) => [
        el,
        { el, hidden: el.classList.contains("search-hidden"), visible: false },
      ]),
    );
    const adv = advancedCard
      ? { el: advancedCard, hidden: advancedCard.classList.contains("search-hidden"), visible: false }
      : null;
    const entries = searchableBlocks.map((block) => {
      const scope = block.closest(".advanced-group") || block.closest("details, section");
      const heading = scope ? (scope.querySelector("summary, h2, h3")?.textContent || "") : "";
      return {
        block,
        haystack: ((block.dataset.search || "") + " " + heading + " " + block.textContent).toLowerCase(),
        hidden: block.classList.contains("search-hidden"),
        section: sectionByEl.get(block.closest("section.card, details.card")) || null,
        group: groupByEl.get(block.closest(".advanced-group")) || null,
        inAdvanced: !!(adv && adv.el.contains(block)),
      };
    });
    searchIndex = {
      entries,
      sections: Array.from(sectionByEl.values()),
      advanced: adv ? { ...adv, groups: Array.from(groupByEl.values()) } : null,
    };
  }

  function clearSearchFilter() {
    for (const entry of searchIndex.entries) {
      if (!entry.hidden) continue;
      entry.hidden = false;
      entry.block.classList.toggle("search-hidden", false);
    }
    for (const section of searchIndex.sections) {
      if (!section.hidden) continue;
      section.hidden = false;
      section.el.classList.toggle("search-hidden", false);
    }
    const adv = searchIndex.advanced;
    if (adv) {
      if (adv.hidden) {
        adv.hidden = false;
        adv.el.classList.toggle("search-hidden", false);
      }
      for (const group of adv.groups) {
        if (!group.hidden) continue;
        group.hidden = false;
        group.el.classList.toggle("search-hidden", false);
      }
    }
  }

  function applySearch() {
    if (!searchIndex) buildSearchIndex();
    const query = searchInput ? searchInput.value.trim().toLowerCase() : "";
    const tokens = query ? query.split(/\s+/) : [];
    if (tokens.length === 0) {
      clearSearchFilter();
      if (searchEmpty) setHidden(searchEmpty, true);
      return;
    }
    for (const section of searchIndex.sections) section.visible = false;
    const adv = searchIndex.advanced;
    if (adv) {
      adv.visible = false;
      for (const group of adv.groups) group.visible = false;
    }
    let visibleCount = 0;
    for (const entry of searchIndex.entries) {
      const haystack = entry.haystack;
      let hide = false;
      for (const token of tokens) {
        if (!haystack.includes(token)) {
          hide = true;
          break;
        }
      }
      if (entry.hidden !== hide) {
        entry.hidden = hide;
        entry.block.classList.toggle("search-hidden", hide);
      }
      if (hide || entry.block.hidden) continue;
      visibleCount++;
      if (entry.section) entry.section.visible = true;
      if (entry.group) entry.group.visible = true;
      if (entry.inAdvanced && adv) adv.visible = true;
    }
    for (const section of searchIndex.sections) {
      const hide = !section.visible;
      if (section.hidden === hide) continue;
      section.hidden = hide;
      section.el.classList.toggle("search-hidden", hide);
    }
    if (adv) {
      const hide = !adv.visible;
      if (adv.hidden !== hide) {
        adv.hidden = hide;
        adv.el.classList.toggle("search-hidden", hide);
      }
      if (adv.visible && !adv.el.open) adv.el.open = true;
      for (const group of adv.groups) {
        const ghide = !group.visible;
        if (group.hidden === ghide) continue;
        group.hidden = ghide;
        group.el.classList.toggle("search-hidden", ghide);
      }
    }
    if (searchEmpty) setHidden(searchEmpty, visibleCount !== 0);
  }

  function createNotchSlotRow(pin) {
    const row = document.createElement("div");
    row.className = "account-item";
    row.dataset.pin = pin;
    const check = document.createElement("label");
    check.className = "account-check";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.dataset.slotPin = pin;
    check.appendChild(cb);
    const name = document.createElement("span");
    name.className = "account-name";
    check.appendChild(name);
    row.appendChild(check);
    return row;
  }

  function renderNotchSlots() {
    if (!notchSlotsEl) return;
    const sig = [
      state.notchSlots,
      state.accountOrder,
      state.knownAccounts,
      i18n ? i18n.lang : "",
    ];
    if (sameSig(notchSlotsSig, sig)) return;
    notchSlotsSig = clone(sig);

    const activeEl = document.activeElement;
    const focusedPin =
      activeEl && notchSlotsEl.contains(activeEl) && activeEl.matches("input[data-slot-pin]")
        ? activeEl.dataset.slotPin
        : null;

    const list = orderedAccounts();
    if (!list.length) {
      let empty = notchSlotsEl.querySelector(":scope > .empty-accounts");
      if (!empty) {
        notchSlotsEl.textContent = "";
        empty = document.createElement("div");
        empty.className = "empty-accounts";
        notchSlotsEl.appendChild(empty);
      } else {
        for (const child of Array.from(notchSlotsEl.children)) {
          if (child !== empty) child.remove();
        }
      }
      setText(
        empty,
        t("No accounts synced yet. Make sure Magpie and the HUD are running, then reopen this page to see every account toggle."),
      );
      return;
    }

    const existingRows = new Map();
    for (const child of Array.from(notchSlotsEl.children)) {
      if (child.classList.contains("account-item") && child.dataset.pin) {
        existingRows.set(child.dataset.pin, child);
      } else {
        child.remove();
      }
    }

    const restricted = state.notchSlots.length > 0;
    const slotSet = new Set(state.notchSlots.map((v) => v.trim().toLowerCase()));
    const nextRows = new Map();
    let rowIndex = 0;

    list.forEach((acct) => {
      const pin = String(acct.pin || "").trim();
      const provider = String(acct.provider || "").trim().toLowerCase();
      if (!pin || nextRows.has(pin)) return;

      const row = existingRows.get(pin) || createNotchSlotRow(pin);
      existingRows.delete(pin);
      nextRows.set(pin, row);

      const cb = row.querySelector("input[data-slot-pin]");
      const name = row.querySelector(".account-name");
      const checked = !restricted || slotSet.has(pin.toLowerCase()) || (provider !== "" && slotSet.has(provider));
      setChecked(cb, checked);
      const title = acct.name || acct.provider || pin;
      const labelText =
        acct.provider && acct.name && acct.name.toLowerCase() !== String(acct.provider).toLowerCase()
          ? `${acct.name} · ${acct.provider}`
          : title;
      setText(name, labelText);

      if (notchSlotsEl.children[rowIndex] !== row) {
        notchSlotsEl.insertBefore(row, notchSlotsEl.children[rowIndex] || null);
      }
      rowIndex++;
    });

    for (const stale of existingRows.values()) {
      stale.remove();
    }

    if (focusedPin) {
      const targetRow = nextRows.get(focusedPin);
      const targetCb = targetRow ? targetRow.querySelector("input[data-slot-pin]") : null;
      if (targetCb && !targetCb.disabled && document.activeElement !== targetCb) {
        targetCb.focus({ preventScroll: true });
      }
    }
  }

  function orderedAccounts() {
    const rank = new Map();
    state.accountOrder.forEach((pin, i) => rank.set(pin, i));
    return state.knownAccounts.slice().sort((a, b) => {
      const ra = rank.has(a.pin) ? rank.get(a.pin) : Infinity;
      const rb = rank.has(b.pin) ? rank.get(b.pin) : Infinity;
      if (ra === rb) return 0;
      return ra - rb;
    });
  }

  function createAccountRow(pin) {
    const row = document.createElement("div");
    row.className = "account-item";
    row.dataset.pin = pin;

    const check = document.createElement("label");
    check.className = "account-check";

    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.addEventListener("change", () => {
      const nextHidden = new Set(state.hiddenAccounts);
      if (cb.checked) {
        nextHidden.delete(pin);
      } else {
        nextHidden.add(pin);
      }
      state.hiddenAccounts = Array.from(nextHidden);
      scheduleSave();
    });

    const name = document.createElement("span");
    name.className = "account-name";

    const kind = document.createElement("span");
    kind.className = "badge";
    kind.dataset.badge = "kind";

    check.appendChild(cb);
    check.appendChild(name);
    check.appendChild(kind);

    const pinEl = document.createElement("span");
    pinEl.className = "account-pin";
    pinEl.textContent = pin;

    const actions = document.createElement("div");
    actions.className = "order-actions";

    const makeOrderBtn = (label, delta, dir) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "order-btn";
      b.dataset.orderDir = dir;
      b.textContent = label;
      b.addEventListener("click", () => {
        const current = orderedAccounts();
        const idx = current.findIndex((a) => a.pin === pin);
        if (idx < 0) return;
        const target = idx + delta;
        if (target < 0 || target >= current.length) return;
        const next = current.slice();
        const tmp = next[idx];
        next[idx] = next[target];
        next[target] = tmp;
        state.accountOrder = next.map((a) => a.pin);
        renderAccounts();
        scheduleSave();
      });
      return b;
    };

    actions.appendChild(makeOrderBtn("↑", -1, "up"));
    actions.appendChild(makeOrderBtn("↓", 1, "down"));

    row.appendChild(check);
    row.appendChild(pinEl);
    row.appendChild(actions);
    return row;
  }

  function renderAccounts() {
    const sig = [
      state.accountsFollow,
      state.hiddenAccounts,
      state.accountOrder,
      state.knownAccounts,
      i18n ? i18n.lang : "",
    ];
    if (sameSig(accountsSig, sig)) return;
    accountsSig = clone(sig);

    let focusContext = null;
    const activeEl = document.activeElement;
    if (activeEl && accountsList.contains(activeEl)) {
      const activeRow = activeEl.closest(".account-item");
      if (activeRow && activeRow.dataset.pin) {
        if (activeEl.matches('input[type="checkbox"]')) {
          focusContext = { pin: activeRow.dataset.pin, control: "checkbox" };
        } else if (activeEl.dataset.orderDir === "up" || activeEl.dataset.orderDir === "down") {
          focusContext = { pin: activeRow.dataset.pin, control: activeEl.dataset.orderDir };
        }
      }
    }

    const hiddenSet = new Set(state.hiddenAccounts);
    const list = orderedAccounts();
    const following = state.accountsFollow;

    accountsList.classList.toggle("following", following);
    btnShowAll.disabled = following || !list.length || list.every((a) => !hiddenSet.has(a.pin));
    btnHideAll.disabled = following || !list.length || list.every((a) => hiddenSet.has(a.pin));

    if (!list.length) {
      let empty = accountsList.querySelector(":scope > .empty-accounts");
      if (!empty) {
        accountsList.textContent = "";
        empty = document.createElement("div");
        empty.className = "empty-accounts";
        accountsList.appendChild(empty);
      } else {
        for (const child of Array.from(accountsList.children)) {
          if (child !== empty) child.remove();
        }
      }
      setText(
        empty,
        t("No accounts synced yet. Make sure Magpie and the HUD are running, then reopen this page to see every account toggle."),
      );
      return;
    }

    const existingRows = new Map();
    for (const child of Array.from(accountsList.children)) {
      if (child.classList.contains("account-item") && child.dataset.pin) {
        existingRows.set(child.dataset.pin, child);
      } else {
        child.remove();
      }
    }

    const nextRows = new Map();
    let rowIndex = 0;

    list.forEach((acct, idx) => {
      if (nextRows.has(acct.pin)) return;
      const row = existingRows.get(acct.pin) || createAccountRow(acct.pin);
      existingRows.delete(acct.pin);
      nextRows.set(acct.pin, row);

      const check = row.querySelector(".account-check");
      const cb = check.querySelector('input[type="checkbox"]');
      const name = check.querySelector(".account-name");
      const kind = check.querySelector('[data-badge="kind"]');
      let planBadge = check.querySelector('[data-badge="plan"]');
      const pinEl = row.querySelector(".account-pin");
      const upBtn = row.querySelector('.order-btn[data-order-dir="up"]');
      const downBtn = row.querySelector('.order-btn[data-order-dir="down"]');

      setChecked(cb, !hiddenSet.has(acct.pin));
      cb.disabled = following;
      const displayName = acct.name || acct.provider;
      setText(name, displayName);

      if (acct.plan) {
        if (!planBadge) {
          planBadge = document.createElement("span");
          planBadge.className = "badge";
          planBadge.dataset.badge = "plan";
          check.insertBefore(planBadge, kind);
        }
        setText(planBadge, acct.plan);
      } else if (planBadge) {
        planBadge.remove();
      }

      setText(kind, acct.kind === "balance" ? t("Balance") : acct.kind === "plan" ? t("Plan") : t("Subscription"));
      setText(pinEl, acct.pin);

      upBtn.disabled = following || idx === 0;
      const upLabel = t("Move up ") + displayName;
      if (upBtn.getAttribute("aria-label") !== upLabel) upBtn.setAttribute("aria-label", upLabel);

      downBtn.disabled = following || idx === list.length - 1;
      const downLabel = t("Move down ") + displayName;
      if (downBtn.getAttribute("aria-label") !== downLabel) downBtn.setAttribute("aria-label", downLabel);

      if (accountsList.children[rowIndex] !== row) {
        accountsList.insertBefore(row, accountsList.children[rowIndex] || null);
      }
      rowIndex++;
    });

    for (const stale of existingRows.values()) {
      stale.remove();
    }

    if (focusContext) {
      const targetRow = nextRows.get(focusContext.pin);
      if (targetRow) {
        const cb = targetRow.querySelector('input[type="checkbox"]');
        const upBtn = targetRow.querySelector('.order-btn[data-order-dir="up"]');
        const downBtn = targetRow.querySelector('.order-btn[data-order-dir="down"]');
        let targetEl = null;
        if (focusContext.control === "checkbox") {
          if (cb && !cb.disabled) targetEl = cb;
        } else if (focusContext.control === "up") {
          if (upBtn && !upBtn.disabled) targetEl = upBtn;
          else if (downBtn && !downBtn.disabled) targetEl = downBtn;
          else if (cb && !cb.disabled) targetEl = cb;
        } else if (focusContext.control === "down") {
          if (downBtn && !downBtn.disabled) targetEl = downBtn;
          else if (upBtn && !upBtn.disabled) targetEl = upBtn;
          else if (cb && !cb.disabled) targetEl = cb;
        }
        if (targetEl && document.activeElement !== targetEl) {
          targetEl.focus({ preventScroll: true });
        }
      }
    }
  }

  function scheduleSave() {
    if (!bridge || !bridge.options || typeof bridge.options.set !== "function") {
      setStatus("Preview mode (Magpie not connected)", "");
      return;
    }
    pendingSave = true;
    setStatus("Saving…", "");
    if (saveTimer || saving) return;

    const waitMs = Math.max(0, MIN_SAVE_GAP_MS - (Date.now() - lastSavedAt));
    saveTimer = setTimeout(flushSave, waitMs);
  }

  async function flushSave() {
    saveTimer = null;
    if (!pendingSave || saving) return;
    pendingSave = false;
    saving = true;
    const before = clone(state);

    let latest = rawOptions;
    if (typeof bridge.options.get === "function") {
      try {
        const got = await bridge.options.get();
        if (got && typeof got === "object") latest = got;
      } catch {
        /* fall back to last known options */
      }
    }
    const base = lastSynced || normalize(latest);
    const payload = { ...latest };
    for (const key of USER_FIELDS) {
      if (JSON.stringify(state[key]) !== JSON.stringify(base[key])) {
        payload[key] = state[key];
      }
    }
    if (logosDirty || JSON.stringify(state.providerLogos) !== JSON.stringify(base.providerLogos || {})) {
      payload.providerLogos = state.providerLogos;
    }
    if (!("knownAccounts" in latest)) payload.knownAccounts = state.knownAccounts;
    payload.updatedAt = Date.now();

    try {
      const saved = await bridge.options.set(payload);
      rawOptions = saved && typeof saved === "object" ? saved : payload;
      const next = normalize(rawOptions);
      lastSynced = clone(next);
      const merged = clone(next);
      for (const key of USER_FIELDS) {
        if (JSON.stringify(state[key]) !== JSON.stringify(before[key])) {
          merged[key] = state[key];
        }
      }
      if (logosDirty && JSON.stringify(merged.providerLogos) !== JSON.stringify(state.providerLogos)) {
        merged.providerLogos = state.providerLogos;
      } else {
        logosDirty = false;
      }
      state = merged;
      render();
      lastSavedAt = Date.now();
      setStatus("Saved and synced", "saved");
    } catch (err) {
      setStatus("Save failed, retrying later", "error");
      console.error("[magpie-perch] options.set failed:", err);
    } finally {
      saving = false;
      if (pendingSave) {
        saveTimer = setTimeout(flushSave, MIN_SAVE_GAP_MS);
      }
    }
  }

  // Pulls options changed elsewhere (e.g. quick actions from the HUD/tray) while
  // preserving any unsaved fields the user is editing on this page.
  async function refreshFromHost() {
    if (!bridge || !bridge.options || typeof bridge.options.get !== "function") return;
    let latest;
    try {
      latest = await bridge.options.get();
    } catch {
      return;
    }
    if (!latest || typeof latest !== "object") return;
    const serverState = normalize(latest);
    const base = lastSynced || serverState;
    const cur = clone(state);
    const next = clone(serverState);
    for (const key of USER_FIELDS) {
      if (JSON.stringify(cur[key]) !== JSON.stringify(base[key])) {
        next[key] = cur[key];
      }
    }
    if (logosDirty) next.providerLogos = cur.providerLogos;
    state = next;
    rawOptions = latest;
    lastSynced = clone(serverState);
    render();
  }

  async function refreshProviderLogos() {
    if (!bridge || typeof bridge.read !== "function") return;
    let list;
    try {
      list = await bridge.read("providers:list", {});
    } catch {
      return; // keep cached logos on older Magpie or denied read
    }
    if (!Array.isArray(list)) return;
    const wanted = new Set(
      state.knownAccounts.map((a) => String(a.provider || "").trim().toLowerCase()).filter(Boolean),
    );
    const entries = [];
    for (const p of list) {
      if (!p || typeof p.id !== "string" || !p.icon || typeof p.icon.src !== "string") continue;
      const id = p.id.trim().toLowerCase();
      if (wanted.size && !wanted.has(id)) continue;
      entries.push({ id, src: p.icon.src, mono: p.icon.mono === true });
    }
    entries.sort((a, b) => a.id.localeCompare(b.id));
    const next = {};
    let total = 0;
    let count = 0;
    for (const e of entries) {
      if (count >= MAX_LOGO_COUNT) break;
      if (!/^data:image\/(svg\+xml|png|jpeg|gif|x-icon|vnd\.microsoft\.icon);base64,/.test(e.src)) continue;
      if (e.src.length > MAX_LOGO_CHARS || total + e.src.length > MAX_LOGO_TOTAL) continue;
      next[e.id] = e.mono ? { src: e.src, mono: true } : { src: e.src };
      total += e.src.length;
      count++;
    }
    if (JSON.stringify(next) === JSON.stringify(state.providerLogos)) return;
    state.providerLogos = next;
    logosDirty = true;
    render();
    scheduleSave();
  }

  function maybeRefreshLogos() {
    const sig = state.knownAccounts
      .map((a) => String(a.provider || "").trim().toLowerCase())
      .filter(Boolean)
      .sort()
      .join(",");
    if (sig === knownProvidersSig && Object.keys(state.providerLogos).length > 0) return;
    knownProvidersSig = sig;
    refreshProviderLogos();
  }

  function bindEvents() {
    for (const label of styleOptions) {
      const radio = label.querySelector('input[type="radio"]');
      if (!radio) continue;
      radio.addEventListener("change", () => {
        if (!radio.checked) return;
        state.style = HUD_STYLES.includes(radio.value) ? radio.value : "glass";
        render();
        scheduleSave();
      });
    }

    opacityInput.addEventListener("input", () => {
      const pct = Number(opacityInput.value);
      state.opacity = Math.max(0.3, Math.min(1.0, pct / 100));
      opacityVal.textContent = pct + "%";
      syncSliderFill(opacityInput);
      scheduleSave();
    });

    warnInput.addEventListener("input", () => {
      const pct = Number(warnInput.value);
      state.warnThresholdPct = Math.max(50, Math.min(95, pct));
      warnVal.textContent = pct + "%";
      syncSliderFill(warnInput);
      scheduleSave();
    });

    for (const btn of intervalBtns) {
      btn.addEventListener("click", () => {
        const sec = Number(btn.dataset.sec);
        state.refreshIntervalSec = sec > 0 ? Math.max(10, Math.min(300, sec)) : 0;
        render();
        scheduleSave();
      });
    }

    portInput.addEventListener("change", () => {
      const raw = portInput.value.trim();
      const n = raw === "" ? 0 : Number(raw);
      if (!Number.isInteger(n) || n < 0 || n >= 65536) {
        portInput.classList.add("invalid");
        portInput.setAttribute("aria-invalid", "true");
        setStatus("Port must be between 0 and 65535", "error");
        return;
      }
      portInput.classList.remove("invalid");
      portInput.removeAttribute("aria-invalid");
      state.port = n;
      portInput.value = state.port > 0 ? String(state.port) : "";
      scheduleSave();
    });

    if (searchInput) {
      searchInput.addEventListener("input", applySearch);
    }

    if (confirmDialog) {
      confirmCancelBtn.addEventListener("click", () => {
        confirmDialog.close("cancel");
      });

      confirmOkBtn.addEventListener("click", () => {
        confirmDialog.close("confirm");
      });

      confirmDialog.addEventListener("click", (event) => {
        if (event.target === confirmDialog) {
          confirmDialog.close("cancel");
        }
      });

      confirmDialog.addEventListener("close", () => {
        const current = pendingConfirm;
        pendingConfirm = null;
        if (!current) return;
        const confirmed = confirmDialog.returnValue === "confirm";
        confirmDialog.returnValue = "";
        if (confirmed) {
          current.onConfirm();
        } else {
          announceAction(t("Action canceled"));
        }
        restoreConfirmFocus(current.triggerEl, current.fallbackFocusEl);
      });
    }

    btnShowAll.addEventListener("click", () => {
      state.hiddenAccounts = [];
      renderAccounts();
      scheduleSave();
    });

    btnHideAll.addEventListener("click", () => {
      openConfirmDialog({
        getText: () => ({
          title: t("Hide all accounts?"),
          message: t("This will hide every account from the floating HUD. You can show them again anytime."),
          confirmLabel: t("Hide all"),
        }),
        triggerEl: btnHideAll,
        fallbackFocusEl: btnShowAll,
        onConfirm: () => {
          state.hiddenAccounts = state.knownAccounts.map((a) => a.pin);
          renderAccounts();
          scheduleSave();
          announceAction(t("All accounts hidden"));
        },
      });
    });

    for (const btn of themeBtns) {
      btn.addEventListener("click", () => {
        state.theme = THEME_MODES.includes(btn.dataset.theme) ? btn.dataset.theme : "follow";
        render();
        scheduleSave();
      });
    }

    for (const btn of percentBtns) {
      btn.addEventListener("click", () => {
        state.percentMode = PERCENT_MODES.includes(btn.dataset.percent) ? btn.dataset.percent : "follow";
        render();
        scheduleSave();
      });
    }

    for (const btn of alertBtns) {
      btn.addEventListener("click", () => {
        state.alertMode = ALERT_MODES.includes(btn.dataset.alert) ? btn.dataset.alert : "follow";
        render();
        scheduleSave();
      });
    }

    for (const btn of iconBtns) {
      btn.addEventListener("click", () => {
        state.providerIconMode = ICON_MODES.includes(btn.dataset.icon) ? btn.dataset.icon : "logo";
        render();
        scheduleSave();
      });
    }

    for (const btn of barColorBtns) {
      btn.addEventListener("click", () => {
        state.barColorMode = BAR_COLOR_MODES.includes(btn.dataset.barColor) ? btn.dataset.barColor : "status";
        render();
        scheduleSave();
      });
    }

    for (const btn of surfaceBtns) {
      btn.addEventListener("click", () => {
        const next = DISPLAY_SURFACES.includes(btn.dataset.surface) ? btn.dataset.surface : "hud";
        state.surface = next;
        if (next === "taskbar" && state.taskbarMode === "off") state.taskbarMode = "left";
        render();
        scheduleSave();
      });
    }

    for (const btn of taskbarModeBtns) {
      btn.addEventListener("click", () => {
        const mode = TASKBAR_MODES.includes(btn.dataset.taskbarMode) ? btn.dataset.taskbarMode : "left";
        state.taskbarMode = mode === "off" ? "left" : mode;
        state.surface = "taskbar";
        render();
        scheduleSave();
      });
    }

    if (notchScaleInput) {
      notchScaleInput.addEventListener("input", () => {
        const pct = Math.max(50, Math.min(125, Math.round(Number(notchScaleInput.value) || 100)));
        state.notchScale = pct / 100;
        if (notchScaleVal) notchScaleVal.textContent = pct + "%";
        syncSliderFill(notchScaleInput);
        scheduleSave();
      });
    }

    for (const btn of notchWeeklyBtns) {
      btn.addEventListener("click", () => {
        state.notchWeeklyRing = NOTCH_WEEKLY.includes(btn.dataset.notchWeekly) ? btn.dataset.notchWeekly : "outside";
        render();
        scheduleSave();
      });
    }

    notchBorderWidthInput.addEventListener("input", () => {
      const v = Number(notchBorderWidthInput.value);
      state.notchBorderWidth = Number.isFinite(v) ? Math.round(Math.max(0, Math.min(3, v)) * 100) / 100 : 2.5;
      notchBorderWidthVal.textContent = state.notchBorderWidth + "px";
      syncSliderFill(notchBorderWidthInput);
      applyBorderDependency();
      scheduleSave();
    });

    notchBorderOpacityInput.addEventListener("input", () => {
      const pct = Math.max(0, Math.min(100, Math.round(Number(notchBorderOpacityInput.value) || 0)));
      state.notchBorderOpacity = pct / 100;
      notchBorderOpacityVal.textContent = pct + "%";
      syncSliderFill(notchBorderOpacityInput);
      scheduleSave();
    });

    if (notchSlotsEl) {
      notchSlotsEl.addEventListener("change", () => {
        const boxes = Array.from(notchSlotsEl.querySelectorAll('input[data-slot-pin]'));
        const checked = boxes.filter((b) => b.checked).map((b) => b.dataset.slotPin);
        // An empty array means "show every account" (including future ones), so all-checked
        // collapses back to the default while a partial selection becomes an explicit list.
        if (boxes.length > 0 && checked.length === 0) {
          state.notchSlots = [];
          render(); // reflect the "all accounts" fallback back into the checkboxes
        } else {
          state.notchSlots = boxes.length > 0 && checked.length === boxes.length ? [] : checked;
        }
        scheduleSave();
      });
    }

    accountsFollowInput.addEventListener("change", () => {
      state.accountsFollow = accountsFollowInput.checked;
      renderAccounts();
      scheduleSave();
    });

    const bindSwitch = (input, key) => {
      input.addEventListener("change", () => {
        state[key] = input.checked;
        scheduleSave();
      });
    };
    bindSwitch(showHeaderInput, "showHeader");
    bindSwitch(showResetInput, "showResetCountdown");
    bindSwitch(showPlanInput, "showPlanBadge");
    bindSwitch(showPaceInput, "showPaceMarks");
    bindSwitch(showSparklineInput, "showSparkline");
    bindSwitch(alwaysOnTopInput, "alwaysOnTop");

    btnReset.addEventListener("click", () => {
      openConfirmDialog({
        getText: () => ({
          title: t("Reset all settings to defaults?"),
          message: t("This will reset appearance, layout, notifications, account visibility, and advanced options. Cached provider logos will be kept."),
          confirmLabel: t("Reset to defaults"),
        }),
        triggerEl: btnReset,
        onConfirm: () => {
          state = {
            ...DEFAULTS,
            knownAccounts: state.knownAccounts,
            providerLogos: state.providerLogos,
          };
          render();
          scheduleSave();
          announceAction(t("Settings reset to defaults"));
        },
      });
    });
  }

  async function init() {
    translateStatic();
    enhanceRows();
    bindEvents();
    if (i18n) {
      i18n.onChange(() => {
        translateStatic();
        renderRowMeta();
        render();
      });
    }
    if (!bridge) {
      render();
      setStatus("Offline preview mode", "");
      return;
    }

    try {
      await bridge.ready;
      if (typeof bridge.onTheme === "function") {
        bridge.onTheme((theme) => {
          if (theme && typeof theme.dark === "boolean") {
            document.documentElement.dataset.theme = theme.dark ? "dark" : "light";
          }
        });
      }
      const saved = await bridge.options.get();
      rawOptions = saved && typeof saved === "object" ? saved : {};
      state = normalize(saved);
      lastSynced = clone(state);
      render();
      setStatus("Ready", "saved");
      maybeRefreshLogos();
      if (typeof bridge.onVisibility === "function") {
        bridge.onVisibility((visible) => {
          if (!visible) return;
          refreshFromHost().then(() => {
            knownProvidersSig = "";
            maybeRefreshLogos();
          });
        });
      }
    } catch (err) {
      render();
      setStatus("Failed to read settings", "error");
      console.error("[magpie-perch] init error:", err);
    }
  }

  init();
})();
