(() => {
  const DEFAULTS = {
    style: "glass",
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
    alwaysOnTop: true,
    startHidden: false,
    positionPreset: "free",
    alertMode: "follow",
    accountsFollow: false,
    knownAccounts: [],
  };

  const POSITION_PRESETS = ["free", "top-right", "top-left", "bottom-right", "bottom-left"];
  const ALERT_MODES = ["off", "follow", "warn", "critical"];
  const PERCENT_MODES = ["follow", "remaining", "used"];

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
  const showHeaderInput = document.getElementById("show-header");
  const showResetInput = document.getElementById("show-reset");
  const showPlanInput = document.getElementById("show-plan");
  const alwaysOnTopInput = document.getElementById("always-on-top");
  const startHiddenInput = document.getElementById("start-hidden");
  const accountsFollowInput = document.getElementById("accounts-follow");

  let state = { ...DEFAULTS };
  let rawOptions = {};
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
    const style = src.style === "numbers" ? "numbers" : "glass";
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
    const alwaysOnTop = src.alwaysOnTop !== false;
    const startHidden = src.startHidden === true;
    const positionPreset = POSITION_PRESETS.includes(src.positionPreset) ? src.positionPreset : "free";
    const alertMode = ALERT_MODES.includes(src.alertMode) ? src.alertMode : "follow";
    const accountsFollow = src.accountsFollow === true;

    return {
      style,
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
      alwaysOnTop,
      startHidden,
      positionPreset,
      alertMode,
      accountsFollow,
      knownAccounts,
    };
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

    showHeaderInput.checked = state.showHeader;
    showResetInput.checked = state.showResetCountdown;
    showPlanInput.checked = state.showPlanBadge;
    alwaysOnTopInput.checked = state.alwaysOnTop;
    startHiddenInput.checked = state.startHidden;
    accountsFollowInput.checked = state.accountsFollow;

    portInput.value = state.port > 0 ? String(state.port) : "";

    renderAccounts();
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

    const payload = {
      ...rawOptions,
      style: state.style,
      opacity: state.opacity,
      refreshIntervalSec: state.refreshIntervalSec,
      warnThresholdPct: state.warnThresholdPct,
      port: state.port,
      hiddenAccounts: state.hiddenAccounts,
      accountOrder: state.accountOrder,
      percentMode: state.percentMode,
      showHeader: state.showHeader,
      showResetCountdown: state.showResetCountdown,
      showPlanBadge: state.showPlanBadge,
      alwaysOnTop: state.alwaysOnTop,
      startHidden: state.startHidden,
      positionPreset: state.positionPreset,
      alertMode: state.alertMode,
      accountsFollow: state.accountsFollow,
      knownAccounts: state.knownAccounts,
      updatedAt: Date.now(),
    };

    try {
      const saved = await bridge.options.set(payload);
      rawOptions = saved && typeof saved === "object" ? saved : payload;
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

  function bindEvents() {
    for (const label of styleOptions) {
      const radio = label.querySelector('input[type="radio"]');
      if (!radio) continue;
      radio.addEventListener("change", () => {
        if (!radio.checked) return;
        state.style = radio.value === "numbers" ? "numbers" : "glass";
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
      render();
      setStatus("Ready", "saved");
    } catch (err) {
      render();
      setStatus("Failed to read settings", "error");
      console.error("[magpie-perch] init error:", err);
    }
  }

  init();
})();
