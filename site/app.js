'use strict';

(function () {
  var DICT = window.SYSPEC_I18N || {};
  var SUPPORTED_LANGS = ['en', 'it', 'fr', 'de', 'es', 'ru', 'zh', 'ja'];
  var currentLang = 'en';
  var activeLifecycleKey = 'unknown';

  function getStrings() {
    return DICT[currentLang] || DICT.en || {};
  }

  function resolveInitialLang() {
    try {
      var params = new URLSearchParams(window.location.search);
      var q = (params.get('lang') || '').toLowerCase().trim();
      if (SUPPORTED_LANGS.indexOf(q) >= 0) return q;
    } catch (e) { /* ignore */ }
    try {
      var saved = (window.localStorage.getItem('syspec_lang') || '').toLowerCase().trim();
      if (SUPPORTED_LANGS.indexOf(saved) >= 0) return saved;
    } catch (e) { /* ignore */ }
    return 'en';
  }

  function applyLanguage(lang, persist) {
    if (SUPPORTED_LANGS.indexOf(lang) < 0) lang = 'en';
    currentLang = lang;
    var t = getStrings();

    document.documentElement.lang = lang;
    if (t.metaTitle) document.title = t.metaTitle;
    var metaDesc = document.querySelector('meta[name="description"]');
    if (metaDesc && t.metaDesc) metaDesc.setAttribute('content', t.metaDesc);

    var codeEl = document.getElementById('lang-current-code');
    if (codeEl) codeEl.textContent = lang.toUpperCase();
    document.querySelectorAll('.lang-option').forEach(function (opt) {
      var isAct = opt.getAttribute('data-lang') === lang;
      opt.classList.toggle('active', isAct);
      opt.setAttribute('aria-checked', isAct ? 'true' : 'false');
    });

    document.querySelectorAll('[data-i18n]').forEach(function (el) {
      var key = el.getAttribute('data-i18n');
      if (t[key] !== undefined) el.textContent = t[key];
    });

    document.querySelectorAll('[data-i18n-html]').forEach(function (el) {
      var key = el.getAttribute('data-i18n-html');
      if (t[key] !== undefined) el.innerHTML = t[key];
    });

    document.querySelectorAll('[data-i18n-list]').forEach(function (ul) {
      var key = ul.getAttribute('data-i18n-list');
      var arr = t[key];
      if (!Array.isArray(arr)) return;
      ul.innerHTML = arr.map(function (itemHtml) {
        return '<li>' + itemHtml + '</li>';
      }).join('');
    });

    if (toggleBtn) {
      toggleBtn.textContent = paused ? (t.demoPlay || 'Play') : (t.demoPause || 'Pause');
    }

    renderLifecycle(activeLifecycleKey);

    if (persist) {
      try { window.localStorage.setItem('syspec_lang', lang); } catch (e) { /* ignore */ }
      try {
        var url = new URL(window.location.href);
        if (lang === 'en') url.searchParams.delete('lang');
        else url.searchParams.set('lang', lang);
        window.history.replaceState({}, '', url.toString());
      } catch (e) { /* ignore */ }
    }
  }

  // 1. Install command switcher + 1-click copy
  var INSTALL_COMMANDS = {
    brew: 'brew install andreac998/tap/git-syspec',
    npm: 'npm install -g git-syspec',
    pypi: 'pip install git-syspec',
    go: 'go install github.com/andreac998/Git-SySpec/cmd/git-syspec@latest'
  };

  var cmdEl = document.getElementById('install-command');
  var copyBtn = document.getElementById('copy-install-btn');
  var tabs = document.querySelectorAll('.install-tab');

  tabs.forEach(function (tab) {
    tab.addEventListener('click', function () {
      var pm = tab.getAttribute('data-pm');
      tabs.forEach(function (tb) {
        tb.classList.remove('active');
        tb.setAttribute('aria-selected', 'false');
      });
      tab.classList.add('active');
      tab.setAttribute('aria-selected', 'true');
      if (cmdEl && INSTALL_COMMANDS[pm]) {
        cmdEl.textContent = INSTALL_COMMANDS[pm];
      }
    });
  });

  function copyText(text, btn, defaultKey) {
    function markCopied() {
      var t = getStrings();
      var labelEl = btn.querySelector('.copy-label') || btn;
      btn.classList.add('copied');
      labelEl.textContent = t.copied || 'Copied!';
      window.setTimeout(function () {
        var curT = getStrings();
        btn.classList.remove('copied');
        labelEl.textContent = curT[defaultKey] || 'Copy';
      }, 1600);
    }

    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(markCopied, function () {
        fallbackCopy(text);
        markCopied();
      });
    } else {
      fallbackCopy(text);
      markCopied();
    }
  }

  function fallbackCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } catch (e) { /* ignore */ }
    document.body.removeChild(ta);
  }

  if (copyBtn && cmdEl) {
    copyBtn.addEventListener('click', function () {
      copyText(cmdEl.textContent.trim(), copyBtn, 'copy');
    });
  }

  var copyMcpBtn = document.getElementById('copy-mcp-btn');
  var mcpBlock = document.getElementById('mcp-json-block');
  if (copyMcpBtn && mcpBlock) {
    copyMcpBtn.addEventListener('click', function () {
      copyText(mcpBlock.textContent.trim(), copyMcpBtn, 'copyMcp');
    });
  }

  // 2. 12-Second Animated Terminal Demo (4 steps x 3s = 12s loop)
  var DEMO_STEPS = [
    {
      cmd: 'git syspec drift --fetch',
      lines: [
        '<span class="t-dim">git-syspec drift  mode=remote  ref=main  commit=dd665e68f6</span>',
        '',
        '<span class="t-dim">SPEC PATH            STATUS        COMMIT      SIGNALS / DETAILS</span>',
        'specs/01-auth.md     <span class="t-red">✗ SPEC_DRIFT</span>  a91c4e0b12  -',
        'specs/02-billing.md  <span class="t-amber">⚙ BUILDING</span>    -           by Andrea, branch feat/billing',
        'specs/03-mcp.md      <span class="t-cyan">? UNKNOWN</span>     -           -',
        'specs/00-core.md     <span class="t-green">✓ ALIGNED</span>     7f2b910d44  -',
        '',
        '<span class="t-red">exit 2</span> <span class="t-dim">(blocking drift on specs/01-auth.md)</span>'
      ]
    },
    {
      cmd: 'git syspec diff --spec specs/01-auth.md',
      lines: [
        '<span class="t-dim">git-syspec diff: specs/01-auth.md [</span><span class="t-red">✗ SPEC_DRIFT</span><span class="t-dim">] (346b22c5 -> dd665e68)</span>',
        '<span class="t-dim">--- a/specs/01-auth.md</span>',
        '<span class="t-dim">+++ b/specs/01-auth.md</span>',
        '<span class="t-cyan">@@ -12,4 +12,5 @@</span>',
        ' ## OAuth2 Login Flow',
        '<span class="t-red">-PKCE is recommended for public clients.</span>',
        '<span class="t-green">+PKCE (S256) is REQUIRED for all OAuth2 clients.</span>',
        '<span class="t-green">+Reject authorization requests missing code_challenge with HTTP 400.</span>'
      ]
    },
    {
      cmd: 'git commit -m "feat(auth): enforce PKCE S256" && git syspec mark --spec specs/01-auth.md --commit HEAD --files-mode merge --stage',
      lines: [
        '<span class="t-dim">[main 9c4f1e2] feat(auth): enforce PKCE S256</span>',
        '<span class="t-dim"> 2 files changed, 48 insertions(+), 4 deletions(-)</span>',
        '',
        '<span class="t-green">✓ marked</span> specs/01-auth.md -> 9c4f1e28a1',
        '<span class="t-dim">  specSha256:  92f41bc08e</span>',
        '<span class="t-dim">  staged:      true  (configDirty=true)</span>',
        '',
        '<span class="t-prompt">$</span> <span class="t-cmd">git commit -m "chore(syspec): align specs/01-auth.md"</span>',
        '<span class="t-dim">[main 3e8a701] chore(syspec): align specs/01-auth.md</span>'
      ]
    },
    {
      cmd: 'git syspec drift --fail-on-drift',
      lines: [
        '<span class="t-dim">git-syspec drift  mode=remote  ref=main  commit=dd665e68f6</span>',
        '<span class="t-dim">  code repo: clean</span>',
        '',
        '<span class="t-dim">SPEC PATH            STATUS        COMMIT      SIGNALS / DETAILS</span>',
        'specs/01-auth.md     <span class="t-green">✓ ALIGNED</span>     9c4f1e28a1  -',
        'specs/02-billing.md  <span class="t-amber">⚙ BUILDING</span>    -           by Andrea, branch feat/billing',
        'specs/03-mcp.md      <span class="t-cyan">? UNKNOWN</span>     -           -',
        'specs/00-core.md     <span class="t-green">✓ ALIGNED</span>     7f2b910d44  -',
        '',
        '<span class="t-green">exit 0</span> <span class="t-dim">(all implemented specifications aligned)</span>'
      ]
    }
  ];

  var termBody = document.getElementById('terminal-body');
  var progressBar = document.getElementById('demo-progress');
  var toggleBtn = document.getElementById('demo-toggle');
  var replayBtn = document.getElementById('demo-replay');
  var stepPills = document.querySelectorAll('.step-pill');

  var currentStep = 0;
  var paused = false;
  var stepTimer = null;
  var STEP_MS = 3000;

  function renderStep(idx) {
    currentStep = idx;
    stepPills.forEach(function (pill, i) {
      pill.classList.toggle('active', i === idx);
    });
    if (!termBody) return;
    var step = DEMO_STEPS[idx];
    var html = [
      '<span class="t-line"><span class="t-prompt">$</span> <span class="t-cmd">' + escapeHtml(step.cmd) + '</span><span class="t-cursor"></span></span>'
    ].concat(
      step.lines.map(function (ln) {
        return '<span class="t-line">' + (ln || '&nbsp;') + '</span>';
      })
    );
    termBody.innerHTML = html.join('');
    if (progressBar) {
      progressBar.style.width = (((currentStep + 1) / DEMO_STEPS.length) * 100) + '%';
    }
  }

  function scheduleNext() {
    clearTimeout(stepTimer);
    if (paused) return;
    stepTimer = window.setTimeout(function () {
      renderStep((currentStep + 1) % DEMO_STEPS.length);
      scheduleNext();
    }, STEP_MS);
  }

  function escapeHtml(s) {
    return String(s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
  }

  stepPills.forEach(function (pill) {
    pill.addEventListener('click', function () {
      var idx = parseInt(pill.getAttribute('data-step'), 10) || 0;
      renderStep(idx);
      scheduleNext();
    });
  });

  if (toggleBtn) {
    toggleBtn.addEventListener('click', function () {
      var t = getStrings();
      paused = !paused;
      toggleBtn.textContent = paused ? (t.demoPlay || 'Play') : (t.demoPause || 'Pause');
      if (paused) clearTimeout(stepTimer);
      else scheduleNext();
    });
  }

  if (replayBtn) {
    replayBtn.addEventListener('click', function () {
      var t = getStrings();
      paused = false;
      if (toggleBtn) toggleBtn.textContent = t.demoPause || 'Pause';
      renderStep(0);
      scheduleNext();
    });
  }

  // 3. Interactive Lifecycle Panel (Commands + JSON stay canonical, prose localized)
  var LIFECYCLE_META = {
    unknown: {
      cmd: 'git syspec drift --status UNKNOWN && git syspec show --spec specs/03-mcp.md',
      json: '{\n  "specPath": "specs/03-mcp.md",\n  "kind": "file",\n  "status": "UNKNOWN",\n  "currentSha256": "aa675041ee..."\n}'
    },
    building: {
      cmd: 'git syspec start --spec specs/02-billing.md --note "Stripe webhooks" --stage',
      json: '{\n  "specPath": "specs/02-billing.md",\n  "status": "BUILDING",\n  "building": {\n    "assignee": "Andrea",\n    "branch": "feat/billing",\n    "startedAt": "2026-12-14T22:15:00Z",\n    "note": "Stripe webhooks"\n  }\n}'
    },
    aligned: {
      cmd: 'git syspec mark --spec specs/01-auth.md --commit HEAD --files-mode merge --stage',
      json: '{\n  "specPath": "specs/01-auth.md",\n  "status": "ALIGNED",\n  "expectedSha256": "92f41bc08e...",\n  "currentSha256": "92f41bc08e...",\n  "commitSha": "9c4f1e28a1..."\n}'
    },
    drift: {
      cmd: 'git syspec drift --fetch --fail-on-drift && git syspec diff --spec specs/01-auth.md',
      json: '{\n  "specPath": "specs/01-auth.md",\n  "status": "SPEC_DRIFT",\n  "expectedSha256": "221f228491...",\n  "currentSha256": "92f41bc08e...",\n  "commitSha": "a91c4e0b12..."\n}'
    }
  };

  var lifeTabs = document.querySelectorAll('.life-tab');
  var lifePanel = document.getElementById('lifecycle-panel');

  function renderLifecycle(key) {
    activeLifecycleKey = key;
    var meta = LIFECYCLE_META[key];
    var t = getStrings();
    var copy = (t.lifeData && t.lifeData[key]) || (DICT.en && DICT.en.lifeData && DICT.en.lifeData[key]);
    if (!meta || !copy || !lifePanel) return;
    lifeTabs.forEach(function (tb) {
      var isAct = tb.getAttribute('data-state') === key;
      tb.classList.toggle('active', isAct);
      tb.setAttribute('aria-selected', isAct ? 'true' : 'false');
    });
    lifePanel.innerHTML =
      '<div class="life-desc">' +
        '<h3>' + escapeHtml(copy.title) + '</h3>' +
        '<p>' + escapeHtml(copy.desc) + '</p>' +
        '<code class="life-cmd">$ ' + escapeHtml(meta.cmd) + '</code>' +
      '</div>' +
      '<pre class="life-json"><code>' + escapeHtml(meta.json) + '</code></pre>';
  }

  lifeTabs.forEach(function (tb) {
    tb.addEventListener('click', function () {
      renderLifecycle(tb.getAttribute('data-state'));
    });
  });

  var langDropdown = document.getElementById('lang-dropdown');
  var langTrigger = document.getElementById('lang-trigger');
  var langOptions = document.querySelectorAll('.lang-option');

  function setLangMenuOpen(open) {
    if (!langDropdown || !langTrigger) return;
    langDropdown.classList.toggle('open', open);
    langTrigger.setAttribute('aria-expanded', open ? 'true' : 'false');
  }

  if (langTrigger) {
    langTrigger.addEventListener('click', function (ev) {
      ev.stopPropagation();
      var isOpen = langDropdown && langDropdown.classList.contains('open');
      setLangMenuOpen(!isOpen);
    });
  }

  langOptions.forEach(function (opt) {
    opt.addEventListener('click', function () {
      var chosen = opt.getAttribute('data-lang');
      applyLanguage(chosen, true);
      setLangMenuOpen(false);
    });
  });

  document.addEventListener('click', function (ev) {
    if (langDropdown && !langDropdown.contains(ev.target)) {
      setLangMenuOpen(false);
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') {
      setLangMenuOpen(false);
    }
  });

  renderStep(0);
  scheduleNext();
  applyLanguage(resolveInitialLang(), false);
})();
