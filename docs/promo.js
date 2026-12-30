(() => {
  'use strict';

  const LANG_KEY = 'perch-promo-lang';
  const THEME_KEY = 'perch-promo-theme';
  const THEME_COLORS = { dark: '#0F1117', light: '#F6F7FB' };
  const COPIED_TEXT = { zh: '已复制', en: 'Copied' };
  const ATTR_MAP = [
    ['data-en-aria', 'zhAria', 'enAria', 'aria-label'],
    ['data-en-alt', 'zhAlt', 'enAlt', 'alt'],
    ['data-en-title', 'zhTitle', 'enTitle', 'title'],
  ];

  const root = document.documentElement;
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const fineHover = window.matchMedia('(hover: hover) and (pointer: fine)').matches;

  const storageGet = (k) => { try { return window.localStorage.getItem(k); } catch { return null; } };
  const storageSet = (k, v) => { try { window.localStorage.setItem(k, v); } catch {} };

  /* ── 1. Bilingual i18n (zh default / en toggle) ─────────────────────── */
  const metaDesc = document.querySelector('meta[name="description"]');
  const langToggle = document.getElementById('lang-toggle');
  const origTitle = document.title;
  const origDesc = metaDesc ? metaDesc.getAttribute('content') || '' : '';
  const i18nNodes = Array.from(
    document.querySelectorAll('[data-i18n], [data-en], [data-en-aria], [data-en-alt], [data-en-title]')
  );

  for (const el of i18nNodes) {
    if (el.hasAttribute('data-en') && el.dataset.zh === undefined) el.dataset.zh = el.textContent;
    for (const [attr, zhKey, , targetAttr] of ATTR_MAP) {
      if (el.hasAttribute(attr) && el.dataset[zhKey] === undefined) {
        el.dataset[zhKey] = el.getAttribute(targetAttr) || '';
      }
    }
  }

  const getInitialLang = () => {
    const param = (new URLSearchParams(window.location.search).get('lang') || '').toLowerCase();
    if (param === 'en' || param === 'zh') return param;
    const saved = storageGet(LANG_KEY);
    return saved === 'en' || saved === 'zh' ? saved : 'zh';
  };

  let currentLang = getInitialLang();

  const applyLang = (lang, persist) => {
    currentLang = lang === 'en' ? 'en' : 'zh';
    const isEn = currentLang === 'en';
    root.lang = isEn ? 'en' : 'zh-CN';

    for (const el of i18nNodes) {
      if (el.hasAttribute('data-en')) {
        const copyBtn = el.closest('[data-copy]');
        const isCopiedLabel = copyBtn && copyBtn.classList.contains('is-copied') &&
          (el.classList.contains('copy-label') || el === copyBtn);
        el.textContent = isCopiedLabel
          ? COPIED_TEXT[currentLang]
          : (isEn ? el.dataset.en : el.dataset.zh);
      }
      for (const [attr, zhKey, enKey, targetAttr] of ATTR_MAP) {
        if (el.hasAttribute(attr)) {
          el.setAttribute(targetAttr, isEn ? el.dataset[enKey] : el.dataset[zhKey]);
        }
      }
    }

    document.title = isEn && root.dataset.titleEn ? root.dataset.titleEn : origTitle;
    if (metaDesc) {
      metaDesc.setAttribute('content', isEn && root.dataset.descEn ? root.dataset.descEn : origDesc);
    }
    const ogImage = document.querySelector('meta[property="og:image"]');
    if (ogImage) {
      if (ogImage.dataset.zh === undefined) ogImage.dataset.zh = ogImage.getAttribute('content') || '';
      ogImage.setAttribute('content', isEn ? ogImage.dataset.ogEn || ogImage.dataset.zh : ogImage.dataset.zh);
    }
    const ogTitle = document.querySelector('meta[property="og:title"]');
    const ogDesc = document.querySelector('meta[property="og:description"]');
    if (ogTitle) { if (ogTitle.dataset.zh === undefined) ogTitle.dataset.zh = ogTitle.getAttribute('content') || ''; ogTitle.setAttribute('content', isEn && root.dataset.titleEn ? root.dataset.titleEn : ogTitle.dataset.zh); }
    if (ogDesc) { if (ogDesc.dataset.zh === undefined) ogDesc.dataset.zh = ogDesc.getAttribute('content') || ''; ogDesc.setAttribute('content', isEn && root.dataset.descEn ? root.dataset.descEn : ogDesc.dataset.zh); }
    if (langToggle) {
      langToggle.setAttribute('aria-pressed', String(isEn));
      if (!langToggle.hasAttribute('data-en') && !langToggle.querySelector('[data-en]')) {
        langToggle.textContent = isEn ? '中文' : 'EN';
      }
    }
    const promoVideo = document.getElementById('promo-video');
    if (promoVideo) {
      const posterUrl = isEn ? promoVideo.dataset.enPoster : promoVideo.dataset.poster;
      if (posterUrl) promoVideo.setAttribute('poster', posterUrl);
      const stage = promoVideo.closest('[data-theater]');
      if (promoVideo.getAttribute('src') && stage) {
        let next = null;
        if (stage.classList.contains('is-playing')) {
          next = isEn ? promoVideo.dataset.enDemoSrc : promoVideo.dataset.demoSrc;
        } else if (stage.classList.contains('is-previewing')) {
          next = isEn ? promoVideo.dataset.enPreviewSrc : promoVideo.dataset.previewSrc;
        }
        if (next) { promoVideo.src = next; if (stage.classList.contains('is-playing') || stage.classList.contains('is-previewing')) promoVideo.play()?.catch(() => {}); }
      }
    }
    if (persist) {
      storageSet(LANG_KEY, currentLang);
      try {
        const url = new URL(window.location.href);
        if (isEn) url.searchParams.set('lang', 'en');
        else url.searchParams.delete('lang');
        window.history.replaceState(null, '', url.pathname + url.search + url.hash);
      } catch {}
    }
  };

  applyLang(currentLang, false);
  if (langToggle) {
    langToggle.addEventListener('click', () => applyLang(currentLang === 'en' ? 'zh' : 'en', true));
  }

  /* ── 2. Dark / Light theme toggle (dark default) ────────────────────── */
  const themeToggle = document.getElementById('theme-toggle');
  const metaThemeColor = document.getElementById('meta-theme-color');
  const savedTheme = storageGet(THEME_KEY);
  let currentTheme = savedTheme === 'light' || savedTheme === 'dark' ? savedTheme : 'dark';

  const applyTheme = (theme, persist) => {
    currentTheme = theme === 'light' ? 'light' : 'dark';
    root.dataset.theme = currentTheme;
    if (metaThemeColor) metaThemeColor.setAttribute('content', THEME_COLORS[currentTheme]);
    if (themeToggle) {
      themeToggle.setAttribute('aria-pressed', String(currentTheme === 'light'));
      themeToggle.dataset.state = currentTheme;
    }
    if (persist) storageSet(THEME_KEY, currentTheme);
  };

  applyTheme(currentTheme, false);
  if (themeToggle) {
    themeToggle.addEventListener('click', () => applyTheme(currentTheme === 'dark' ? 'light' : 'dark', true));
  }

  /* ── 3. Scroll reveal (IntersectionObserver) ────────────────────────── */
  const revealNodes = document.querySelectorAll('.reveal');
  if (revealNodes.length) {
    if (reducedMotion || !('IntersectionObserver' in window)) {
      revealNodes.forEach((el) => el.classList.add('is-visible'));
    } else {
      const observer = new IntersectionObserver((entries, obs) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            entry.target.classList.add('is-visible');
            obs.unobserve(entry.target);
          }
        }
      }, { threshold: 0.12 });
      revealNodes.forEach((el) => observer.observe(el));
    }
  }

  /* ── 4. Four HUD style tabs ─────────────────────────────────────────── */
  const styleTabs = Array.from(document.querySelectorAll('button[data-style-tab]'));
  const stylePanels = Array.from(document.querySelectorAll('[data-style-panel]'));

  const activateStyleTab = (name, shouldFocus) => {
    for (const btn of styleTabs) {
      const active = btn.dataset.styleTab === name;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', String(active));
      btn.setAttribute('tabindex', active ? '0' : '-1');
      if (active && shouldFocus) btn.focus();
    }
    for (const panel of stylePanels) {
      const active = panel.dataset.stylePanel === name;
      panel.hidden = !active;
      panel.classList.toggle('is-active', active);
    }
  };

  if (styleTabs.length) {
    const initialTab = styleTabs.find((b) => b.classList.contains('is-active')) || styleTabs[0];
    activateStyleTab(initialTab.dataset.styleTab, false);
    styleTabs.forEach((btn, idx) => {
      btn.addEventListener('click', () => activateStyleTab(btn.dataset.styleTab, false));
      btn.addEventListener('keydown', (e) => {
        let next = -1;
        if (e.key === 'ArrowRight') next = (idx + 1) % styleTabs.length;
        else if (e.key === 'ArrowLeft') next = (idx - 1 + styleTabs.length) % styleTabs.length;
        else if (e.key === 'Home') next = 0;
        else if (e.key === 'End') next = styleTabs.length - 1;
        if (next !== -1) {
          e.preventDefault();
          activateStyleTab(styleTabs[next].dataset.styleTab, true);
        }
      });
    });
  }

  /* ── 5. Install command copy with fallback ──────────────────────────── */
  const copyTimers = new WeakMap();

  const copyText = async (text) => {
    if (navigator.clipboard && window.isSecureContext) {
      try { await navigator.clipboard.writeText(text); return true; } catch {}
    }
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.cssText = 'position:fixed;top:-9999px;left:-9999px;opacity:0;';
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand('copy'); } catch {}
    document.body.removeChild(ta);
    return ok;
  };

  document.querySelectorAll('[data-copy]').forEach((btn) => {
    const labelEl = btn.querySelector('.copy-label') || btn;
    const fallbackText = labelEl.textContent;
    btn.addEventListener('click', async () => {
      const text = btn.dataset.copy;
      if (!text || !(await copyText(text))) return;
      const prevTimer = copyTimers.get(btn);
      if (prevTimer) clearTimeout(prevTimer);

      btn.classList.add('is-copied');
      labelEl.textContent = COPIED_TEXT[currentLang];
      copyTimers.set(btn, setTimeout(() => {
        btn.classList.remove('is-copied');
        labelEl.textContent = labelEl.hasAttribute('data-en')
          ? (currentLang === 'en' ? labelEl.dataset.en : labelEl.dataset.zh)
          : fallbackText;
        copyTimers.delete(btn);
      }, 2000));
    });
  });

  /* ── 6. 45s video theater lazy-loading & hover preview ──────────────── */
  const theater = document.querySelector('[data-theater]');
  const video = document.getElementById('promo-video');
  const playBtn = document.getElementById('theater-play-btn');

  if (theater && video) {
    let hoverTimer = null;
    let isPreviewing = false;
    const clearHoverTimer = () => { if (hoverTimer) { clearTimeout(hoverTimer); hoverTimer = null; } };
    const srcFor = (name) => (currentLang === 'en' && video.dataset['en' + name[0].toUpperCase() + name.slice(1) + 'Src']) || video.dataset[name + 'Src'];

    const startDemo = () => {
      clearHoverTimer();
      isPreviewing = false;
      const demoSrc = srcFor('demo');
      if (!demoSrc) return;
      if (video.getAttribute('src') !== demoSrc) video.src = demoSrc;
      video.preload = 'auto';
      video.muted = false;
      video.loop = false;
      video.controls = true;
      theater.classList.remove('is-previewing');
      theater.classList.add('is-playing');
      video.play()?.catch(() => {});
    };

    if (playBtn) playBtn.addEventListener('click', (e) => { e.stopPropagation(); startDemo(); });
    theater.addEventListener('click', () => { if (!theater.classList.contains('is-playing')) startDemo(); });

    if (fineHover && !reducedMotion && video.dataset.previewSrc) {
      theater.addEventListener('mouseenter', () => {
        if (theater.classList.contains('is-playing')) return;
        clearHoverTimer();
        hoverTimer = setTimeout(() => {
          hoverTimer = null;
          if (theater.classList.contains('is-playing')) return;
          isPreviewing = true;
          video.muted = true;
          video.loop = true;
          video.controls = false;
          video.src = srcFor('preview');
          theater.classList.add('is-previewing');
          video.play()?.catch(() => {});
        }, 220);
      });

      theater.addEventListener('mouseleave', () => {
        clearHoverTimer();
        if (theater.classList.contains('is-playing') || !isPreviewing) return;
        isPreviewing = false;
        video.pause();
        video.removeAttribute('src');
        video.load();
        theater.classList.remove('is-previewing');
      });
    }
  }
})();
