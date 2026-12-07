(() => {
  const state = {
    items: [],
    index: 0,
    filters: { kind: "all", level: "all", only: "" },
    showPinyin: false,
    revealed: false,
    solvedPunchlines: new Map(), // memeId -> chosen option
    seenSent: new Set(),
    activeToken: null,
  };

  const els = {
    card: document.getElementById("meme-card"),
    counter: document.getElementById("rail-counter"),
    btnPrev: document.getElementById("btn-prev"),
    btnNext: document.getElementById("btn-next"),
    btnPinyin: document.getElementById("btn-pinyin"),
    btnReload: document.getElementById("btn-reload"),
    statToday: document.getElementById("stat-today"),
    statStreak: document.getElementById("stat-streak"),
    popover: document.getElementById("word-popover"),
    wpHanzi: document.getElementById("wp-hanzi"),
    wpPinyin: document.getElementById("wp-pinyin"),
    wpMeaning: document.getElementById("wp-meaning"),
    wpBadges: document.getElementById("wp-badges"),
    wpStarBtn: document.getElementById("wp-star-btn"),
    toast: document.getElementById("toast"),
  };

  let toastTimer = null;
  function showToast(msg) {
    els.toast.textContent = msg;
    els.toast.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => els.toast.classList.remove("show"), 2000);
  }

  function escapeHtml(str) {
    return String(str ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  function toneClass(tone) {
    if (tone >= 1 && tone <= 5) return `tone-${tone}`;
    return "";
  }

  function updateStatsPill(stats) {
    if (!stats) return;
    els.statToday.textContent = `${stats.today_memes ?? 0} today`;
    els.statStreak.textContent = `${stats.streak ?? 0}d 🔥`;
  }

  async function loadFeed() {
    const params = new URLSearchParams();
    if (state.filters.kind && state.filters.kind !== "all") params.set("kind", state.filters.kind);
    if (state.filters.level && state.filters.level !== "all") params.set("level", state.filters.level);
    if (state.filters.only) params.set("only", state.filters.only);

    const res = await fetch(`/api/feed?${params.toString()}`);
    if (!res.ok) {
      els.card.innerHTML = `<div class="empty-state">Could not load feed (${res.status}).</div>`;
      return;
    }
    const data = await res.json();
    state.items = data.items || [];
    state.index = 0;
    state.revealed = false;
    updateStatsPill(data.stats);
    renderCurrent();
  }

  function svgArt(name, variant) {
    switch (name) {
      case "drake":
        if (variant === "reject") {
          return `<svg viewBox="0 0 120 100" width="96" height="80" aria-hidden="true">
            <circle cx="52" cy="40" r="22" fill="#d99a6c"/>
            <path d="M38 35 q6 -5 12 0 M56 35 q6 -5 12 0" stroke="#2c1d14" stroke-width="2.5" fill="none" stroke-linecap="round"/>
            <path d="M46 50 q8 -5 16 0" stroke="#2c1d14" stroke-width="2.5" fill="none" stroke-linecap="round"/>
            <path d="M22 92 c2 -22 18 -30 32 -30 s30 8 32 30" fill="#e06d53"/>
            <path d="M74 44 l18 -8 m-18 8 l16 6" stroke="#fb7185" stroke-width="5" stroke-linecap="round"/>
            <text x="94" y="28" font-size="20">🙅</text>
          </svg>`;
        }
        return `<svg viewBox="0 0 120 100" width="96" height="80" aria-hidden="true">
          <circle cx="48" cy="40" r="22" fill="#d99a6c"/>
          <circle cx="41" cy="36" r="2.6" fill="#2c1d14"/>
          <circle cx="55" cy="36" r="2.6" fill="#2c1d14"/>
          <path d="M40 46 q8 8 16 0" stroke="#2c1d14" stroke-width="2.5" fill="none" stroke-linecap="round"/>
          <path d="M18 92 c2 -22 18 -30 32 -30 s30 8 32 30" fill="#3b9c6e"/>
          <path d="M74 52 l22 -14" stroke="#4ade80" stroke-width="5" stroke-linecap="round"/>
          <text x="90" y="34" font-size="20">👉</text>
        </svg>`;
      case "two_buttons":
        return `<svg viewBox="0 0 90 72" width="76" height="60" aria-hidden="true">
          <circle cx="45" cy="36" r="24" fill="#e6b88a"/>
          <circle cx="37" cy="33" r="3" fill="#1e2433"/>
          <circle cx="53" cy="33" r="3" fill="#1e2433"/>
          <path d="M36 48 q9 -4 18 0" stroke="#1e2433" stroke-width="2.6" fill="none" stroke-linecap="round"/>
          <path d="M68 20 c4 7 4 12 0 14 c-4 -2 -4 -7 0 -14z" fill="#60a5fa"/>
        </svg>`;
      case "brain": {
        const colors = ["#64748b", "#60a5fa", "#c084fc", "#f6c453"];
        const c = colors[Math.min(variant || 0, colors.length - 1)];
        const glow = variant >= 2 ? `<circle cx="36" cy="36" r="26" fill="${c}" opacity="0.22"/>` : "";
        return `<svg viewBox="0 0 72 72" width="60" height="60" aria-hidden="true">
          ${glow}
          <path d="M24 44 c-8 0 -12 -7 -10 -14 c1 -7 8 -12 16 -12 c4 -4 12 -4 16 0 c8 0 14 5 14 13 c0 8 -5 13 -12 13 z" fill="${c}" opacity="0.9"/>
          <path d="M36 18 v26 M26 28 q5 4 10 0 M36 33 q5 4 10 0" stroke="#0c0e13" stroke-width="2.2" fill="none" stroke-linecap="round"/>
        </svg>`;
      }
      case "panda_react":
        return `<svg viewBox="0 0 140 130" width="132" height="122" aria-hidden="true">
          <circle cx="34" cy="32" r="18" fill="#111318" stroke="#e2e8f0" stroke-width="2"/>
          <circle cx="106" cy="32" r="18" fill="#111318" stroke="#e2e8f0" stroke-width="2"/>
          <ellipse cx="70" cy="70" rx="50" ry="44" fill="#f8fafc" stroke="#111318" stroke-width="3"/>
          <ellipse cx="48" cy="64" rx="14" ry="11" transform="rotate(-14 48 64)" fill="#181b22"/>
          <ellipse cx="92" cy="64" rx="14" ry="11" transform="rotate(14 92 64)" fill="#181b22"/>
          <circle cx="50" cy="63" r="3.6" fill="#fff"/>
          <circle cx="90" cy="63" r="3.6" fill="#fff"/>
          <path d="M58 84 q12 8 24 0" stroke="#181b22" stroke-width="3" fill="none" stroke-linecap="round"/>
          <ellipse cx="36" cy="80" rx="6" ry="3.5" fill="#fb7185" opacity="0.45"/>
          <ellipse cx="104" cy="80" rx="6" ry="3.5" fill="#fb7185" opacity="0.45"/>
        </svg>`;
      case "doge":
        return `<svg viewBox="0 0 140 130" width="132" height="122" aria-hidden="true">
          <polygon points="34,46 22,12 56,30" fill="#e6b667" stroke="#8a5f26" stroke-width="2"/>
          <polygon points="106,46 118,12 84,30" fill="#e6b667" stroke="#8a5f26" stroke-width="2"/>
          <ellipse cx="70" cy="72" rx="48" ry="42" fill="#f0c87d" stroke="#8a5f26" stroke-width="2.5"/>
          <ellipse cx="70" cy="85" rx="22" ry="16" fill="#fff4df"/>
          <circle cx="52" cy="64" r="4.5" fill="#1e2433"/>
          <circle cx="88" cy="64" r="4.5" fill="#1e2433"/>
          <circle cx="54" cy="63" r="1.4" fill="#fff"/>
          <circle cx="90" cy="63" r="1.4" fill="#fff"/>
          <ellipse cx="70" cy="78" rx="6" ry="4.5" fill="#1e2433"/>
          <path d="M62 88 q8 6 16 0" stroke="#1e2433" stroke-width="2.4" fill="none" stroke-linecap="round"/>
        </svg>`;
      default:
        return "";
    }
  }

  function renderTokens(meme, panel, panelIndex, alignLeft = false) {
    const pl = meme.punchline;
    const solved = state.solvedPunchlines.has(meme.id);

    const html = panel.tokens
      .map((tok, ti) => {
        if (pl && !solved && pl.panel_index === panelIndex && pl.token_index === ti) {
          return `<span class="punchline-blank" title="Pick the punchline below">？？？</span>`;
        }
        const isPunct = !tok.pinyin && !tok.meaning;
        if (isPunct) {
          return `<span class="token-btn is-punct">${escapeHtml(tok.hanzi)}</span>`;
        }
        const markedCls = tok.is_marked ? "is-marked" : "";
        const tCls = toneClass(tok.tone);
        return `<button type="button" class="token-btn ${markedCls}" data-panel="${panelIndex}" data-token="${ti}">
          <span class="token-py ${tCls}">${escapeHtml(tok.pinyin)}</span>
          <span class="token-hz">${escapeHtml(tok.hanzi)}</span>
        </button>`;
      })
      .join("");

    return `<div class="token-line ${alignLeft ? "align-left" : ""}">${html}</div>`;
  }

  function renderVisual(meme) {
    if (meme.kind === "real") {
      const src = meme.image.startsWith("/") ? meme.image : "/" + meme.image.replace(/^\/+/, "");
      const panelsHtml = meme.panels
        .map((p, pi) => `
          <div>
            ${p.label ? `<div class="real-transcript-label">${escapeHtml(p.label)}</div>` : ""}
            ${renderTokens(meme, p, pi, true)}
          </div>
        `)
        .join("");
      return `<div class="real-meme-wrap">
        <img class="real-meme-img" src="${escapeHtml(src)}" alt="${escapeHtml(meme.translation)}" loading="eager" />
        <div class="real-transcript">${panelsHtml}</div>
      </div>`;
    }

    switch (meme.template) {
      case "drake": {
        const p0 = meme.panels[0] || { tokens: [] };
        const p1 = meme.panels[1] || { tokens: [] };
        return `<div class="tpl-drake">
          <div class="tpl-drake-row">
            <div class="tpl-drake-art reject">${svgArt("drake", "reject")}</div>
            <div class="tpl-drake-text">${renderTokens(meme, p0, 0)}</div>
          </div>
          <div class="tpl-drake-row">
            <div class="tpl-drake-art approve">${svgArt("drake", "approve")}</div>
            <div class="tpl-drake-text">${renderTokens(meme, p1, 1)}</div>
          </div>
        </div>`;
      }
      case "two_buttons": {
        const p0 = meme.panels[0] || { tokens: [] };
        const p1 = meme.panels[1] || { tokens: [] };
        const p2 = meme.panels[2];
        return `<div class="tpl-two-buttons">
          <div class="tpl-buttons-row">
            <div class="tpl-red-btn">${renderTokens(meme, p0, 0)}</div>
            <div class="tpl-red-btn">${renderTokens(meme, p1, 1)}</div>
          </div>
          <div class="tpl-sweat-stage">
            ${svgArt("two_buttons")}
            <div>${p2 ? renderTokens(meme, p2, 2) : `<span class="tpl-role-tag">😰 Hard choice</span>`}</div>
          </div>
        </div>`;
      }
      case "expanding_brain": {
        const tiers = meme.panels
          .map((p, pi) => `<div class="tpl-brain-tier">
            <div class="tpl-brain-text">${renderTokens(meme, p, pi, true)}</div>
            <div class="tpl-brain-art">${svgArt("brain", pi)}</div>
          </div>`)
          .join("");
        return `<div class="tpl-brain">${tiers}</div>`;
      }
      case "distracted": {
        const roles = ["✨ New shiny thing", "👀 Me", "😒 What I should do"];
        const cols = meme.panels
          .slice(0, 3)
          .map((p, pi) => `<div class="tpl-distracted-col">
            <span class="tpl-role-tag">${escapeHtml(p.label || roles[pi] || "")}</span>
            ${renderTokens(meme, p, pi)}
          </div>`)
          .join("");
        return `<div class="tpl-distracted">
          <div class="tpl-distracted-scene">${cols}</div>
        </div>`;
      }
      case "doge": {
        const captions = meme.panels.map((p, pi) => `<div class="tpl-caption-box">${renderTokens(meme, p, pi)}</div>`).join("");
        return `<div class="tpl-doge">
          <div class="tpl-doge-art">${svgArt("doge")}</div>
          ${captions}
        </div>`;
      }
      case "panda_react":
      default: {
        const captions = meme.panels.map((p, pi) => `<div class="tpl-caption-box">${renderTokens(meme, p, pi)}</div>`).join("");
        return `<div class="tpl-panda">
          <div class="tpl-panda-art">${svgArt("panda_react")}</div>
          ${captions}
        </div>`;
      }
    }
  }

  function renderPunchlineBar(meme) {
    const pl = meme.punchline;
    if (!pl) return "";
    const chosen = state.solvedPunchlines.get(meme.id);
    const answer = meme.panels[pl.panel_index]?.tokens[pl.token_index]?.hanzi;
    const keys = ["a", "s", "d", "f"];
    const optsHtml = pl.options
      .map((opt, idx) => {
        let cls = "";
        if (chosen) {
          if (opt === answer) cls = "correct";
          else if (opt === chosen) cls = "wrong";
        }
        return `<button type="button" class="pl-opt ${cls}" data-pl-opt="${escapeHtml(opt)}">
          <kbd>${keys[idx] || idx + 1}</kbd>
          <span>${escapeHtml(opt)}</span>
        </button>`;
      })
      .join("");
    const heading = chosen
      ? chosen === answer
        ? "✓ Nice! Punchline unlocked."
        : `Answer: ${answer}`
      : "Finish the punchline (a / s / d / f):";
    return `<div class="punchline-bar">
      <div class="punchline-title">${escapeHtml(heading)}</div>
      <div class="punchline-opts">${optsHtml}</div>
    </div>`;
  }

  function renderCurrent(direction = "") {
    closePopover();
    const total = state.items.length;
    els.counter.textContent = total > 0 ? `${state.index + 1} / ${total}` : "0 / 0";
    els.btnPrev.disabled = state.index <= 0;
    els.btnNext.disabled = state.index >= total - 1;

    if (total === 0) {
      els.card.innerHTML = `<div class="empty-state">
        No memes match this filter yet.<br/>
        Drop screenshots in <code>memes/inbox/</code> and ask Antigravity to ingest them, or switch filters above.
      </div>`;
      return;
    }

    const meme = state.items[state.index];
    const badges = [];
    if (meme.level) badges.push(`<span class="badge level">${escapeHtml(meme.level)}</span>`);
    badges.push(`<span class="badge">${meme.kind === "real" ? "Real Meme" : "Template"}</span>`);
    if (meme.marked_matches > 0) badges.push(`<span class="badge marked">★ ${meme.marked_matches} marked</span>`);
    if (meme.due_matches > 0) badges.push(`<span class="badge due">Due vocab</span>`);
    if (meme.source) badges.push(`<span class="badge">${escapeHtml(meme.source)}</span>`);

    const gotItActive = meme.reaction === "got_it" ? "active" : "";
    const confusedActive = meme.reaction === "confused" ? "active" : "";
    const revealOpen = state.revealed ? "open" : "";

    els.card.classList.remove("slide-next", "slide-prev");
    if (direction) {
      void els.card.offsetWidth;
      els.card.classList.add(direction === "next" ? "slide-next" : "slide-prev");
    }

    els.card.innerHTML = `
      <div class="card-meta">
        <div class="meta-badges">${badges.join("")}</div>
        <div class="meta-right">${meme.views > 0 ? `Seen ${meme.views}×` : "New"}</div>
      </div>

      <div class="meme-visual">
        ${renderVisual(meme)}
      </div>

      ${renderPunchlineBar(meme)}

      <div class="reveal-panel ${revealOpen}" id="reveal-panel">
        <div class="reveal-trans">${escapeHtml(meme.translation)}</div>
        ${meme.joke_note ? `<div class="reveal-note"><strong>Why it's funny:</strong> ${escapeHtml(meme.joke_note)}</div>` : ""}
      </div>

      <div class="card-actions">
        <div class="action-group">
          <button type="button" class="act-btn got-it ${gotItActive}" data-react="got_it">😂 Got it <kbd>1</kbd></button>
          <button type="button" class="act-btn confused ${confusedActive}" data-react="confused">🤔 Confused <kbd>2</kbd></button>
        </div>
        <button type="button" class="act-btn" id="btn-reveal">
          ${state.revealed ? "Hide note" : "Reveal joke"} <kbd>Space</kbd>
        </button>
      </div>
    `;

    // Bind card interactions
    els.card.querySelectorAll(".token-btn[data-panel]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const pi = Number(btn.dataset.panel);
        const ti = Number(btn.dataset.token);
        openWordPopover(meme, pi, ti, btn);
      });
    });

    els.card.querySelectorAll("[data-pl-opt]").forEach((btn) => {
      btn.addEventListener("click", () => pickPunchline(meme, btn.dataset.plOpt));
    });

    els.card.querySelectorAll("[data-react]").forEach((btn) => {
      btn.addEventListener("click", () => sendReaction(meme, btn.dataset.react));
    });

    const revealBtn = els.card.querySelector("#btn-reveal");
    if (revealBtn) {
      revealBtn.addEventListener("click", toggleReveal);
    }

    // Log a passive view once per session when scrolling onto a card
    if (!state.seenSent.has(meme.id)) {
      state.seenSent.add(meme.id);
      sendReaction(meme, "seen", true);
    }
  }

  function pickPunchline(meme, option) {
    if (!meme.punchline || state.solvedPunchlines.has(meme.id)) return;
    state.solvedPunchlines.set(meme.id, option);
    renderCurrent();
  }

  function toggleReveal() {
    state.revealed = !state.revealed;
    const panel = document.getElementById("reveal-panel");
    const btn = document.getElementById("btn-reveal");
    if (panel) panel.classList.toggle("open", state.revealed);
    if (btn) btn.innerHTML = `${state.revealed ? "Hide note" : "Reveal joke"} <kbd>Space</kbd>`;
  }

  async function sendReaction(meme, reaction, silent = false) {
    const nextReaction = !silent && meme.reaction === reaction ? "clear" : reaction;
    try {
      const res = await fetch("/api/react", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: meme.id, reaction: nextReaction }),
      });
      if (!res.ok) return;
      const data = await res.json();
      meme.views = data.views;
      meme.reaction = data.reaction;
      updateStatsPill(data.stats);
      if (!silent) {
        renderCurrent();
        if (data.reaction === "got_it") showToast("😂 Marked as Got it");
        else if (data.reaction === "confused") showToast("🤔 Saved to Confused filter");
      }
    } catch {
      // ignore transient network errors on passive view
    }
  }

  function closePopover() {
    if (typeof els.popover.hidePopover === "function") {
      try {
        if (els.popover.matches(":popover-open")) els.popover.hidePopover();
      } catch {
        // ignore
      }
    } else {
      els.popover.style.display = "none";
    }
  }

  function openWordPopover(meme, pi, ti, triggerEl) {
    const tok = meme.panels[pi]?.tokens[ti];
    if (!tok) return;
    state.activeToken = { meme, pi, ti, tok };

    els.wpHanzi.textContent = tok.hanzi;
    els.wpPinyin.textContent = tok.pinyin || "";
    els.wpPinyin.className = `wp-pinyin ${toneClass(tok.tone)}`;
    els.wpMeaning.textContent = tok.meaning || "—";

    const b = [];
    if (tok.in_decks) b.push(`<span class="badge">In your decks</span>`);
    if (tok.is_due) b.push(`<span class="badge due">Due today</span>`);
    if (tok.is_marked) b.push(`<span class="badge marked">★ Marked</span>`);
    els.wpBadges.innerHTML = b.join("");

    els.wpStarBtn.classList.toggle("starred", Boolean(tok.is_marked));
    els.wpStarBtn.textContent = tok.is_marked ? "★ Starred (click to remove)" : "★ Star to Marked Deck";

    if (typeof els.popover.showPopover === "function") {
      try {
        els.popover.showPopover({ source: triggerEl });
      } catch {
        els.popover.showPopover();
      }
    } else {
      els.popover.style.display = "block";
    }
  }

  els.wpStarBtn.addEventListener("click", async () => {
    if (!state.activeToken) return;
    const { meme, tok } = state.activeToken;
    const res = await fetch("/api/mark", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        character: tok.hanzi,
        pinyin: tok.pinyin,
        meaning: tok.meaning,
        meme_id: meme.id,
      }),
    });
    if (!res.ok) return;
    const data = await res.json();
    // Update all matching tokens across loaded feed items
    state.items.forEach((item) => {
      let markedCount = 0;
      const seen = new Set();
      item.panels.forEach((p) =>
        p.tokens.forEach((t) => {
          if (t.hanzi === tok.hanzi) {
            t.is_marked = data.marked;
            if (data.marked) t.in_decks = true;
          }
          if (t.is_marked && !seen.has(t.hanzi)) {
            seen.add(t.hanzi);
            markedCount++;
          }
        })
      );
      item.marked_matches = markedCount;
    });
    showToast(data.marked ? `★ Starred "${tok.hanzi}" to marked.yaml` : `Removed "${tok.hanzi}" from marked.yaml`);
    closePopover();
    renderCurrent();
  });

  function step(delta) {
    const next = state.index + delta;
    if (next < 0 || next >= state.items.length) return;
    state.index = next;
    state.revealed = false;
    renderCurrent(delta > 0 ? "next" : "prev");
  }

  function togglePinyin() {
    state.showPinyin = !state.showPinyin;
    document.body.classList.toggle("show-pinyin", state.showPinyin);
    els.btnPinyin.classList.toggle("active", state.showPinyin);
  }

  async function reloadFromDisk() {
    const res = await fetch("/api/reload", { method: "POST" });
    if (res.ok) {
      const data = await res.json();
      showToast(`↻ Reloaded ${data.total} memes from disk`);
      await loadFeed();
    }
  }

  // Filter chips
  document.querySelectorAll("[data-filter-kind]").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll("[data-filter-kind]").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      state.filters.kind = btn.dataset.filterKind;
      loadFeed();
    });
  });

  document.querySelectorAll("[data-filter-level]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const val = btn.dataset.filterLevel;
      const wasActive = btn.classList.contains("active");
      document.querySelectorAll("[data-filter-level]").forEach((b) => b.classList.remove("active"));
      if (wasActive) {
        state.filters.level = "all";
      } else {
        btn.classList.add("active");
        state.filters.level = val;
      }
      loadFeed();
    });
  });

  document.querySelectorAll("[data-filter-only]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const active = btn.classList.toggle("active");
      state.filters.only = active ? btn.dataset.filterOnly : "";
      loadFeed();
    });
  });

  els.btnPrev.addEventListener("click", () => step(-1));
  els.btnNext.addEventListener("click", () => step(1));
  els.btnPinyin.addEventListener("click", togglePinyin);
  els.btnReload.addEventListener("click", reloadFromDisk);

  // Keyboard-first Reels scrolling
  document.addEventListener("keydown", (e) => {
    if (e.target && ["INPUT", "TEXTAREA"].includes(e.target.tagName)) return;
    if (e.metaKey || e.ctrlKey || e.altKey) return;

    const meme = state.items[state.index];
    switch (e.key) {
      case "j":
      case "ArrowDown":
        e.preventDefault();
        step(1);
        break;
      case "k":
      case "ArrowUp":
        e.preventDefault();
        step(-1);
        break;
      case " ":
        e.preventDefault();
        toggleReveal();
        break;
      case "p":
        e.preventDefault();
        togglePinyin();
        break;
      case "r":
        e.preventDefault();
        reloadFromDisk();
        break;
      case "1":
        if (meme) sendReaction(meme, "got_it");
        break;
      case "2":
        if (meme) sendReaction(meme, "confused");
        break;
      case "a":
      case "s":
      case "d":
      case "f": {
        if (meme && meme.punchline && !state.solvedPunchlines.has(meme.id)) {
          const idx = ["a", "s", "d", "f"].indexOf(e.key);
          const opt = meme.punchline.options[idx];
          if (opt) {
            e.preventDefault();
            pickPunchline(meme, opt);
          }
        }
        break;
      }
    }
  });

  // Mouse wheel vertical snap (debounced so one flick = one meme)
  let wheelLock = false;
  window.addEventListener(
    "wheel",
    (e) => {
      if (wheelLock || Math.abs(e.deltaY) < 28) return;
      wheelLock = true;
      step(e.deltaY > 0 ? 1 : -1);
      setTimeout(() => {
        wheelLock = false;
      }, 320);
    },
    { passive: true }
  );

  loadFeed();
})();
