(() => {
  const DEFAULTS = {
    style: "glass",
    opacity: 0.85,
    refreshIntervalSec: 45,
    warnThresholdPct: 80,
    port: 0,
    hiddenAccounts: [],
    accountOrder: [],
    knownAccounts: [],
  };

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

  let state = { ...DEFAULTS };
  let lastSavedAt = 0;
  let saveTimer = null;
  let saving = false;
  let pendingSave = false;
  let resetArmed = false;
  let resetTimer = null;

  const bridge = typeof magpie !== "undefined" ? magpie : null;

  function setStatus(text, kind) {
    statusEl.textContent = text;
    statusEl.className = "status-pill" + (kind ? " " + kind : "");
  }

  function normalize(raw) {
    const src = raw && typeof raw === "object" ? raw : {};
    const style = src.style === "numbers" ? "numbers" : "glass";
    let opacity = Number(src.opacity);
    if (!Number.isFinite(opacity) || opacity <= 0) opacity = DEFAULTS.opacity;
    opacity = Math.max(0.3, Math.min(1.0, Math.round(opacity * 100) / 100));

    let refreshIntervalSec = Number(src.refreshIntervalSec);
    if (!Number.isFinite(refreshIntervalSec) || refreshIntervalSec <= 0) {
      refreshIntervalSec = DEFAULTS.refreshIntervalSec;
    }
    refreshIntervalSec = Math.max(10, Math.min(300, Math.round(refreshIntervalSec)));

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

    return {
      style,
      opacity,
      refreshIntervalSec,
      warnThresholdPct,
      port,
      hiddenAccounts,
      accountOrder,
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

    portInput.value = state.port > 0 ? String(state.port) : "";

    renderAccounts();
  }

  function renderAccounts() {
    accountsList.textContent = "";
    const hiddenSet = new Set(state.hiddenAccounts);
    const list = state.knownAccounts;

    btnShowAll.disabled = !list.length || list.every((a) => !hiddenSet.has(a.pin));
    btnHideAll.disabled = !list.length || list.every((a) => hiddenSet.has(a.pin));

    if (!list.length) {
      const empty = document.createElement("div");
      empty.className = "empty-accounts";
      empty.textContent =
        "暂未同步到账号列表。请确保 Magpie 与悬浮窗正在运行，重新打开本页即可看到全部账号开关。";
      accountsList.appendChild(empty);
      return;
    }

    for (const acct of list) {
      const row = document.createElement("label");
      row.className = "account-item";

      const left = document.createElement("div");
      left.className = "account-info";

      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = !hiddenSet.has(acct.pin);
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

      left.appendChild(cb);
      left.appendChild(name);

      if (acct.plan) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = acct.plan;
        left.appendChild(badge);
      }

      const kind = document.createElement("span");
      kind.className = "badge";
      kind.textContent = acct.kind === "balance" ? "余额" : acct.kind === "plan" ? "套餐" : "订阅";
      left.appendChild(kind);

      const pin = document.createElement("span");
      pin.className = "account-pin";
      pin.textContent = acct.pin;

      row.appendChild(left);
      row.appendChild(pin);
      accountsList.appendChild(row);
    }
  }

  function scheduleSave() {
    if (!bridge || !bridge.options || typeof bridge.options.set !== "function") {
      setStatus("预览模式（未连接 Magpie）", "");
      return;
    }
    pendingSave = true;
    setStatus("正在保存…", "");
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
      style: state.style,
      opacity: state.opacity,
      refreshIntervalSec: state.refreshIntervalSec,
      warnThresholdPct: state.warnThresholdPct,
      port: state.port,
      hiddenAccounts: state.hiddenAccounts,
      accountOrder: state.accountOrder,
      knownAccounts: state.knownAccounts,
      updatedAt: Date.now(),
    };

    try {
      await bridge.options.set(payload);
      lastSavedAt = Date.now();
      setStatus("已保存并同步", "saved");
    } catch (err) {
      setStatus("保存失败，稍后重试", "error");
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
        state.refreshIntervalSec = Number(btn.dataset.sec) || 45;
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

    const disarmReset = () => {
      resetArmed = false;
      btnReset.textContent = "恢复默认设置";
      btnReset.classList.remove("confirm");
      if (resetTimer) {
        clearTimeout(resetTimer);
        resetTimer = null;
      }
    };

    btnReset.addEventListener("click", () => {
      if (!resetArmed) {
        resetArmed = true;
        btnReset.textContent = "再次点击确认恢复";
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
    bindEvents();
    if (!bridge) {
      render();
      setStatus("离线预览模式", "");
      return;
    }

    try {
      await bridge.ready;
      if (typeof bridge.onTheme === "function") {
        bridge.onTheme((t) => {
          if (t && typeof t.dark === "boolean") {
            document.documentElement.dataset.theme = t.dark ? "dark" : "light";
          }
        });
      }
      const saved = await bridge.options.get();
      state = normalize(saved);
      render();
      setStatus("已就绪", "saved");
    } catch (err) {
      render();
      setStatus("读取设置失败", "error");
      console.error("[magpie-perch] init error:", err);
    }
  }

  init();
})();
