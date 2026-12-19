(() => {
  const DEFAULTS = {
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
    notchRecentreAt: 0,
    knownAccounts: [],
  };

  const HUD_STYLES = ["glass", "rings", "numbers", "tabs"];
  const BAR_COLOR_MODES = ["status", "provider"];
  const POSITION_PRESETS = ["free", "top-right", "top-left", "bottom-right", "bottom-left"];
  const ALERT_MODES = ["off", "follow", "warn", "critical"];
  const PERCENT_MODES = ["follow", "remaining", "used"];
  const ICON_MODES = ["logo", "monogram", "dot", "off"];
  const NOTCH_SHOWS = ["show", "hover", "hide"];
  const NOTCH_EDGES = ["right", "left", "top", "bottom"];
  const USER_FIELDS = [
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
    "notchRecentreAt",
  ];
  const MAX_LOGO_CHARS = 256 * 1024;
  const MAX_LOGO_TOTAL = 256 * 1024;
  const MAX_LOGO_COUNT = 32;

  const MIN_SAVE_GAP_MS = 1100; // Magpie enforces at most 1 options.set() call per second.

  const statusEl = document.getElementById("save-status");
  const opacityInput = document.getElementById("opacity");
  const opacityVal = document.getElementById("opacity-val");
  const warnInput = document.getElementById("warn-threshold");
  const warnVal = document.getElementById("warn-threshold-val");
  const portInput = document.getElementById("port");
  const intervalBtns = Array.from(document.querySelectorAll("#interval-group .seg-btn"));
  const styleOptions = Array.from(document.querySelectorAll(".style-option"));
  const accountsList = document.getElementById("accounts-list");
  const btnShowAll = document.getElementById("btn-show-all");
  const btnHideAll = document.getElementById("btn-hide-all");
  const btnReset = document.getElementById("btn-reset");
  const percentBtns = Array.from(document.querySelectorAll("#percent-group .seg-btn"));
  const presetBtns = Array.from(document.querySelectorAll("#preset-group .seg-btn"));
  const alertBtns = Array.from(document.querySelectorAll("#alert-group .seg-btn"));
  const iconBtns = Array.from(document.querySelectorAll("#icon-group .seg-btn"));
  const barColorBtns = Array.from(document.querySelectorAll("#bar-color-group .seg-btn"));
  const showHeaderInput = document.getElementById("show-header");
  const showResetInput = document.getElementById("show-reset");
  const showPlanInput = document.getElementById("show-plan");
  const showPaceInput = document.getElementById("show-pace");
  const showSparklineInput = document.getElementById("show-sparkline");
  const alwaysOnTopInput = document.getElementById("always-on-top");
  const startHiddenInput = document.getElementById("start-hidden");
  const accountsFollowInput = document.getElementById("accounts-follow");
  const notchShowBtns = Array.from(document.querySelectorAll("#notch-show-group .seg-btn"));
  const notchEdgeBtns = Array.from(document.querySelectorAll("#notch-edge-group .seg-btn"));
  const notchSlotsEl = document.getElementById("notch-slots");
  const btnNotchRecentre = document.getElementById("btn-notch-recentre");

  let state = { ...DEFAULTS };
  let rawOptions = {};
  let lastSynced = null;
  let logosDirty = false;
  let knownProvidersSig = "";
  let lastSavedAt = 0;
  let saveTimer = null;
  let saving = false;
  let pendingSave = false;
  let resetArmed = false;
  let resetTimer = null;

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
    renderStatus();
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
    let notchRecentreAt = Number(src.notchRecentreAt);
    if (!Number.isFinite(notchRecentreAt) || notchRecentreAt < 0) notchRecentreAt = 0;
    notchRecentreAt = Math.floor(notchRecentreAt);

    return {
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
      notchRecentreAt,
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
    input.style.setProperty("--fill", pct.toFixed(2) + "%");
  }

  function render() {
    for (const label of styleOptions) {
      const radio = label.querySelector('input[type="radio"]');
      const active = label.dataset.style === state.style;
      label.classList.toggle("active", active);
      if (radio) radio.checked = active;
    }

    const opPct = Math.round(state.opacity * 100);
    opacityInput.value = String(opPct);
    opacityVal.textContent = opPct + "%";
    syncSliderFill(opacityInput);

    warnInput.value = String(state.warnThresholdPct);
    warnVal.textContent = state.warnThresholdPct + "%";
    syncSliderFill(warnInput);

    for (const btn of intervalBtns) {
      btn.classList.toggle("active", Number(btn.dataset.sec) === state.refreshIntervalSec);
    }

    for (const btn of percentBtns) {
      btn.classList.toggle("active", btn.dataset.percent === state.percentMode);
    }

    for (const btn of presetBtns) {
      btn.classList.toggle("active", btn.dataset.preset === state.positionPreset);
    }

    for (const btn of alertBtns) {
      btn.classList.toggle("active", btn.dataset.alert === state.alertMode);
    }

    for (const btn of iconBtns) {
      btn.classList.toggle("active", btn.dataset.icon === state.providerIconMode);
    }

    for (const btn of barColorBtns) {
      btn.classList.toggle("active", btn.dataset.barColor === state.barColorMode);
    }

    for (const btn of notchShowBtns) {
      btn.classList.toggle("active", btn.dataset.notchShow === state.notchShow);
    }

    for (const btn of notchEdgeBtns) {
      btn.classList.toggle("active", btn.dataset.notchEdge === state.notchEdge);
    }

    showHeaderInput.checked = state.showHeader;
    showResetInput.checked = state.showResetCountdown;
    showPlanInput.checked = state.showPlanBadge;
    showPaceInput.checked = state.showPaceMarks;
    showSparklineInput.checked = state.showSparkline;
    alwaysOnTopInput.checked = state.alwaysOnTop;
    startHiddenInput.checked = state.startHidden;
    accountsFollowInput.checked = state.accountsFollow;

    portInput.value = state.port > 0 ? String(state.port) : "";

    renderAccounts();
    renderNotchSlots();
  }

  function renderNotchSlots() {
    if (!notchSlotsEl) return;
    notchSlotsEl.textContent = "";
    const list = orderedAccounts();
    if (!list.length) {
      const empty = document.createElement("div");
      empty.className = "empty-accounts";
      empty.textContent = t("No accounts synced yet. Make sure Magpie and the HUD are running, then reopen this page to see every account toggle.");
      notchSlotsEl.appendChild(empty);
      return;
    }
    const restricted = state.notchSlots.length > 0;
    const slotSet = new Set(state.notchSlots.map((v) => v.trim().toLowerCase()));
    list.forEach((acct) => {
      const pin = String(acct.pin || "").trim();
      const provider = String(acct.provider || "").trim().toLowerCase();
      if (!pin) return;
      const row = document.createElement("div");
      row.className = "account-item";
      const check = document.createElement("label");
      check.className = "account-check";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.dataset.slotPin = pin;
      cb.checked = !restricted || slotSet.has(pin.toLowerCase()) || (provider !== "" && slotSet.has(provider));
      check.appendChild(cb);
      const name = document.createElement("span");
      name.className = "account-name";
      const title = acct.name || acct.provider || pin;
      name.textContent = acct.provider && acct.name && acct.name.toLowerCase() !== String(acct.provider).toLowerCase() ? `${acct.name} · ${acct.provider}` : title;
      check.appendChild(name);
      row.appendChild(check);
      notchSlotsEl.appendChild(row);
    });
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

  function renderAccounts() {
    accountsList.textContent = "";
    const hiddenSet = new Set(state.hiddenAccounts);
    const list = orderedAccounts();
    const following = state.accountsFollow;

    accountsList.classList.toggle("following", following);
    btnShowAll.disabled = following || !list.length || list.every((a) => !hiddenSet.has(a.pin));
    btnHideAll.disabled = following || !list.length || list.every((a) => hiddenSet.has(a.pin));

    if (!list.length) {
      const empty = document.createElement("div");
      empty.className = "empty-accounts";
      empty.textContent = t(
        "No accounts synced yet. Make sure Magpie and the HUD are running, then reopen this page to see every account toggle.",
      );
      accountsList.appendChild(empty);
      return;
    }

    list.forEach((acct, idx) => {
      const row = document.createElement("div");
      row.className = "account-item";

      const check = document.createElement("label");
      check.className = "account-check";

      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = !hiddenSet.has(acct.pin);
      cb.disabled = following;
      cb.addEventListener("change", () => {
        const nextHidden = new Set(state.hiddenAccounts);
        if (cb.checked) {
          nextHidden.delete(acct.pin);
        } else {
          nextHidden.add(acct.pin);
        }
        state.hiddenAccounts = Array.from(nextHidden);
        scheduleSave();
      });

      const name = document.createElement("span");
      name.className = "account-name";
      name.textContent = acct.name || acct.provider;

      check.appendChild(cb);
      check.appendChild(name);

      if (acct.plan) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = acct.plan;
        check.appendChild(badge);
      }

      const kind = document.createElement("span");
      kind.className = "badge";
      kind.textContent = acct.kind === "balance" ? t("Balance") : acct.kind === "plan" ? t("Plan") : t("Subscription");
      check.appendChild(kind);

      const pin = document.createElement("span");
      pin.className = "account-pin";
      pin.textContent = acct.pin;

      const actions = document.createElement("div");
      actions.className = "order-actions";

      const makeOrderBtn = (label, delta, disabled) => {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "order-btn";
        b.textContent = label;
        b.disabled = following || disabled;
        b.setAttribute("aria-label", (delta < 0 ? t("Move up ") : t("Move down ")) + (acct.name || acct.provider));
        b.addEventListener("click", () => {
          const next = list.slice();
          const target = idx + delta;
          if (target < 0 || target >= next.length) return;
          const tmp = next[idx];
          next[idx] = next[target];
          next[target] = tmp;
          state.accountOrder = next.map((a) => a.pin);
          renderAccounts();
          scheduleSave();
        });
        return b;
      };

      actions.appendChild(makeOrderBtn("↑", -1, idx === 0));
      actions.appendChild(makeOrderBtn("↓", 1, idx === list.length - 1));

      row.appendChild(check);
      row.appendChild(pin);
      row.appendChild(actions);
      accountsList.appendChild(row);
    });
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
      state.port = Number.isInteger(n) && n >= 0 && n < 65536 ? n : 0;
      portInput.value = state.port > 0 ? String(state.port) : "";
      scheduleSave();
    });

    btnShowAll.addEventListener("click", () => {
      state.hiddenAccounts = [];
      renderAccounts();
      scheduleSave();
    });

    btnHideAll.addEventListener("click", () => {
      state.hiddenAccounts = state.knownAccounts.map((a) => a.pin);
      renderAccounts();
      scheduleSave();
    });

    for (const btn of percentBtns) {
      btn.addEventListener("click", () => {
        state.percentMode = PERCENT_MODES.includes(btn.dataset.percent) ? btn.dataset.percent : "follow";
        render();
        scheduleSave();
      });
    }

    for (const btn of presetBtns) {
      btn.addEventListener("click", () => {
        state.positionPreset = POSITION_PRESETS.includes(btn.dataset.preset) ? btn.dataset.preset : "free";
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

    for (const btn of notchShowBtns) {
      btn.addEventListener("click", () => {
        state.notchShow = NOTCH_SHOWS.includes(btn.dataset.notchShow) ? btn.dataset.notchShow : "hover";
        render();
        scheduleSave();
      });
    }

    for (const btn of notchEdgeBtns) {
      btn.addEventListener("click", () => {
        state.notchEdge = NOTCH_EDGES.includes(btn.dataset.notchEdge) ? btn.dataset.notchEdge : "right";
        render();
        scheduleSave();
      });
    }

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

    if (btnNotchRecentre) {
      btnNotchRecentre.addEventListener("click", () => {
        state.notchRecentreAt = Date.now();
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
    bindSwitch(startHiddenInput, "startHidden");

    const disarmReset = () => {
      resetArmed = false;
      btnReset.textContent = t("Reset to defaults");
      btnReset.classList.remove("confirm");
      if (resetTimer) {
        clearTimeout(resetTimer);
        resetTimer = null;
      }
    };

    btnReset.addEventListener("click", () => {
      if (!resetArmed) {
        resetArmed = true;
        btnReset.textContent = t("Click again to confirm reset");
        btnReset.classList.add("confirm");
        resetTimer = setTimeout(disarmReset, 3500);
        return;
      }
      disarmReset();
      state = {
        ...DEFAULTS,
        knownAccounts: state.knownAccounts,
        providerLogos: state.providerLogos,
      };
      render();
      scheduleSave();
    });
  }

  async function init() {
    translateStatic();
    bindEvents();
    if (i18n) {
      i18n.onChange(() => {
        translateStatic();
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
