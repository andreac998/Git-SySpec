'use strict';

(function () {
  // 1. Install command switcher + 1-click copy
  const INSTALL_COMMANDS = {
    brew: 'brew install andreac998/tap/git-syspec',
    npm: 'npm install -g git-syspec',
    pypi: 'pip install git-syspec',
    go: 'go install github.com/andreac998/Git-SySpec/cmd/git-syspec@latest'
  };

  const cmdEl = document.getElementById('install-command');
  const copyBtn = document.getElementById('copy-install-btn');
  const tabs = document.querySelectorAll('.install-tab');

  tabs.forEach(function (tab) {
    tab.addEventListener('click', function () {
      const pm = tab.getAttribute('data-pm');
      tabs.forEach(function (t) {
        t.classList.remove('active');
        t.setAttribute('aria-selected', 'false');
      });
      tab.classList.add('active');
      tab.setAttribute('aria-selected', 'true');
      if (cmdEl && INSTALL_COMMANDS[pm]) {
        cmdEl.textContent = INSTALL_COMMANDS[pm];
      }
    });
  });

  function copyText(text, btn, defaultLabel) {
    function markCopied() {
      const labelEl = btn.querySelector('.copy-label') || btn;
      btn.classList.add('copied');
      labelEl.textContent = 'Copied!';
      window.setTimeout(function () {
        btn.classList.remove('copied');
        labelEl.textContent = defaultLabel;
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
    const ta = document.createElement('textarea');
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
      copyText(cmdEl.textContent.trim(), copyBtn, 'Copy');
    });
  }

  const copyMcpBtn = document.getElementById('copy-mcp-btn');
  const mcpBlock = document.getElementById('mcp-json-block');
  if (copyMcpBtn && mcpBlock) {
    copyMcpBtn.addEventListener('click', function () {
      copyText(mcpBlock.textContent.trim(), copyMcpBtn, 'Copy .mcp.json');
    });
  }

  // 2. 12-Second Animated Terminal Demo (4 steps x 3s = 12s loop)
  const DEMO_STEPS = [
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

  const termBody = document.getElementById('terminal-body');
  const progressBar = document.getElementById('demo-progress');
  const toggleBtn = document.getElementById('demo-toggle');
  const replayBtn = document.getElementById('demo-replay');
  const stepPills = document.querySelectorAll('.step-pill');

  let currentStep = 0;
  let paused = false;
  let stepTimer = null;
  let progressTimer = null;
  const STEP_MS = 3000;

  function renderStep(idx) {
    currentStep = idx;
    stepPills.forEach(function (pill, i) {
      pill.classList.toggle('active', i === idx);
    });
    if (!termBody) return;
    const step = DEMO_STEPS[idx];
    const html = [
      '<span class="t-line"><span class="t-prompt">$</span> <span class="t-cmd">' + escapeHtml(step.cmd) + '</span><span class="t-cursor"></span></span>'
    ].concat(
      step.lines.map(function (ln) {
        return '<span class="t-line">' + (ln || '&nbsp;') + '</span>';
      })
    );
    termBody.innerHTML = html.join('');
    updateProgress();
  }

  function updateProgress() {
    if (!progressBar) return;
    const pct = ((currentStep + 1) / DEMO_STEPS.length) * 100;
    progressBar.style.width = pct + '%';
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
      const idx = parseInt(pill.getAttribute('data-step'), 10) || 0;
      renderStep(idx);
      scheduleNext();
    });
  });

  if (toggleBtn) {
    toggleBtn.addEventListener('click', function () {
      paused = !paused;
      toggleBtn.textContent = paused ? 'Play' : 'Pause';
      if (paused) clearTimeout(stepTimer);
      else scheduleNext();
    });
  }

  if (replayBtn) {
    replayBtn.addEventListener('click', function () {
      paused = false;
      if (toggleBtn) toggleBtn.textContent = 'Pause';
      renderStep(0);
      scheduleNext();
    });
  }

  renderStep(0);
  scheduleNext();

  // 3. Interactive Lifecycle Panel
  const LIFECYCLE_DATA = {
    unknown: {
      title: 'Auto-discovered specification (? UNKNOWN)',
      desc: 'Any new file matching your specRoots glob (e.g. specs/**/*.md) appears in drift immediately without manual .syspec.json editing. Non-blocking by default so roadmap specs never break CI (add --fail-on-unknown for strict 100% coverage).',
      cmd: 'git syspec drift --status UNKNOWN && git syspec show --spec specs/03-mcp.md',
      json: `{
  "specPath": "specs/03-mcp.md",
  "kind": "file",
  "status": "UNKNOWN",
  "currentSha256": "aa675041ee..."
}`
    },
    building: {
      title: 'Collaborative in-progress work (⚙ BUILDING)',
      desc: 'Claim a specification with git syspec start so teammates and AI agents see who is implementing it and on which branch. Trying to claim another teammate\'s spec returns SPEC_ALREADY_BUILDING unless --force is passed.',
      cmd: 'git syspec start --spec specs/02-billing.md --note "Stripe webhooks" --stage',
      json: `{
  "specPath": "specs/02-billing.md",
  "status": "BUILDING",
  "building": {
    "assignee": "Andrea",
    "branch": "feat/billing",
    "startedAt": "2026-12-14T22:15:00Z",
    "note": "Stripe webhooks"
  }
}`
    },
    aligned: {
      title: 'Cryptographically bound to a commit (✓ ALIGNED)',
      desc: 'Commit code changes first, then run git syspec mark --stage. git-syspec records specSha256, specCommitSha (for O(1) future diffs), touched files, and automatically clears BUILDING.',
      cmd: 'git syspec mark --spec specs/01-auth.md --commit HEAD --files-mode merge --stage',
      json: `{
  "specPath": "specs/01-auth.md",
  "status": "ALIGNED",
  "expectedSha256": "92f41bc08e...",
  "currentSha256": "92f41bc08e...",
  "commitSha": "9c4f1e28a1..."
}`
    },
    drift: {
      title: 'Upstream change detected (✗ SPEC_DRIFT)',
      desc: 'When an already-implemented specification changes upstream, drift --fail-on-drift exits with code 2, blocking PR merge until code is updated and re-marked. Inspect the exact unified diff zero-checkout with git syspec diff.',
      cmd: 'git syspec drift --fetch --fail-on-drift && git syspec diff --spec specs/01-auth.md',
      json: `{
  "specPath": "specs/01-auth.md",
  "status": "SPEC_DRIFT",
  "expectedSha256": "221f228491...",
  "currentSha256": "92f41bc08e...",
  "commitSha": "a91c4e0b12..."
}`
    }
  };

  const lifeTabs = document.querySelectorAll('.life-tab');
  const lifePanel = document.getElementById('lifecycle-panel');

  function renderLifecycle(key) {
    const item = LIFECYCLE_DATA[key];
    if (!item || !lifePanel) return;
    lifeTabs.forEach(function (t) {
      const isAct = t.getAttribute('data-state') === key;
      t.classList.toggle('active', isAct);
      t.setAttribute('aria-selected', isAct ? 'true' : 'false');
    });
    lifePanel.innerHTML =
      '<div class="life-desc">' +
        '<h3>' + escapeHtml(item.title) + '</h3>' +
        '<p>' + escapeHtml(item.desc) + '</p>' +
        '<code class="life-cmd">$ ' + escapeHtml(item.cmd) + '</code>' +
      '</div>' +
      '<pre class="life-json"><code>' + escapeHtml(item.json) + '</code></pre>';
  }

  lifeTabs.forEach(function (t) {
    t.addEventListener('click', function () {
      renderLifecycle(t.getAttribute('data-state'));
    });
  });

  renderLifecycle('unknown');
  void progressTimer;
})();
