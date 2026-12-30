import { Call, Events } from "/wails/runtime.js";

(() => {
  const SERVICE_FQN = "github.com/jackofallops/poe2-trade/internal/overlay.Service";

  const callGo = (method, ...args) => Call.ByName(`${SERVICE_FQN}.${method}`, ...args);

  const svc = () => ({
    GetStatus: () => callGo("GetStatus"),
    SaveConfig: (cfg) => callGo("SaveConfig", cfg),
    SetAlwaysOnTop: (enabled) => callGo("SetAlwaysOnTop", enabled),
    SyncMetadata: () => callGo("SyncMetadata"),
    GetRates: (league, limit) => callGo("GetRates", league, limit),
    ParseItemText: (raw) => callGo("ParseItemText", raw),
    SearchItem: (req) => callGo("SearchItem", req),
    CopyText: (text) => callGo("CopyText", text),
    OpenURL: (rawURL) => callGo("OpenURL", rawURL),
    TravelToHideout: (token, fallbackURL) => callGo("TravelToHideout", token, fallbackURL),
    HideOverlay: () => callGo("HideOverlay"),
    QuitApp: () => callGo("QuitApp"),
  });

  const onEvent = (name, handler) => {
    Events.On(name, (ev) => handler(ev && ev.data !== undefined ? ev.data : ev));
  };

  const state = {
    config: null,
    leagues: [],
    currentView: null,
    lastDebug: null,
    tradeURL: "",
    rates: [],
    divineRate: 0,
    chaosRate: 0,
    ratesUpdatedAt: "",
    unreadLogs: 0,
    activeTab: "check",
  };

  const $ = (id) => document.getElementById(id);

  function setStatus(msg) {
    $("status-text").textContent = msg;
  }

  function switchTab(name) {
    hideTooltip();
    state.activeTab = name;
    document.querySelectorAll(".tab").forEach((el) => {
      el.classList.toggle("active", el.dataset.tab === name);
    });
    document.querySelectorAll(".panel").forEach((el) => {
      el.classList.toggle("active", el.id === `tab-${name}`);
    });
    if (name === "rates" && state.rates.length === 0) {
      loadRates();
    }
    if (name === "log") {
      state.unreadLogs = 0;
      $("log-badge").classList.add("hidden");
    }
  }

  function applyStatus(st) {
    if (!st) return;
    state.config = st.config;
    state.leagues = st.leagues || [];

    const sel = $("league-select");
    sel.innerHTML = "";
    const leagues = state.leagues.length > 0 ? state.leagues : [{ id: st.config.league || "Standard" }];
    leagues.forEach((l) => {
      const opt = document.createElement("option");
      opt.value = l.id;
      opt.textContent = l.id;
      if (l.id === st.config.league) opt.selected = true;
      sel.appendChild(opt);
    });

    state.divineRate = st.divine_rate || 0;
    state.chaosRate = st.chaos_rate || 0;
    state.ratesUpdatedAt = st.rates_updated_at || "";

    const ageLabel = formatRatesAge(state.ratesUpdatedAt);
    if (state.divineRate > 0) {
      $("divine-pill").textContent = `1 Div = ${Math.round(state.divineRate)} ex`;
      $("divine-pill").title = `Updated ${ageLabel} (auto-refreshes every 15m)`;
      $("divine-pill").classList.remove("muted");
    }
    if (state.chaosRate > 0) {
      $("chaos-pill").textContent = `1 Chaos = ${Math.round(state.chaosRate)} ex`;
      $("chaos-pill").title = `Updated ${ageLabel} (auto-refreshes every 15m)`;
      $("chaos-pill").classList.remove("muted", "hidden");
    }
    if ($("rates-freshness")) {
      $("rates-freshness").textContent = state.ratesUpdatedAt ? `Updated ${ageLabel} (≤ 15m)` : "Live ≤ 15m";
    }
    updateConverter();

    $("pin-toggle").checked = !!st.config.always_on_top;
    const verSuffix = st.version ? ` · v${st.version}` : "";
    $("stats-count").textContent = st.stat_count
      ? `${st.stat_count.toLocaleString()} stats cached${verSuffix}`
      : `Loading stats...${verSuffix}`;
    const hk = st.hotkey_label || "Cmd+E";
    $("hotkey-kbd").textContent = hk;
    if (st.needs_accessibility) {
      $("clip-status").textContent = `Grant Accessibility permission to bin/poe2-overlay in System Settings for ${hk} auto-copy (Ctrl+C works immediately).`;
    } else if (st.hotkey_active) {
      $("clip-status").textContent = `Global hotkey ${hk} active (Ctrl+C also works).`;
    } else if (st.clip_active) {
      $("clip-status").textContent = `Clipboard watcher active — press Ctrl+C on any item in-game (${hk} unavailable).`;
    } else {
      $("clip-status").textContent = "Clipboard watcher unavailable — use Manual Item Paste below.";
    }
    $("log-status").textContent = st.log_active ? `Watching ${st.config.log_path}` : "Client.txt not configured";

    // Populate settings form
    $("cfg-status").value = st.config.status || "available";
    $("cfg-tolerance").value = st.config.roll_tolerance ?? 0.85;
    $("cfg-limit").value = st.config.result_limit || 10;
    $("cfg-logpath").value = st.config.log_path || "";
    $("cfg-sessid").value = st.config.session_id || "";
    $("cfg-pseudo").checked = !!st.config.prefer_pseudo;
    $("cfg-autosearch").checked = !!st.config.auto_search_on_copy;
    $("cfg-autohide").checked = !!st.config.auto_hide_on_blur;
    $("cfg-ontop").checked = !!st.config.always_on_top;
    $("cfg-debug").checked = !!st.config.debug_mode;

    setStatus("Ready");
  }

  function renderParsedItem(view, autoSearch) {
    state.currentView = view;
    state.tradeURL = "";
    $("empty-state").classList.add("hidden");
    $("item-workspace").classList.remove("hidden");
    $("open-trade-btn").classList.add("hidden");

    const it = view.item;
    const hdr = $("item-header");
    hdr.className = `card item-header rarity-${it.rarity}`;
    $("item-title").textContent = it.name ? `${it.name} — ${it.base_type}` : it.base_type;

    const parts = [it.rarity, it.item_class];
    if (it.item_level) parts.push(`iLvl ${it.item_level}`);
    $("item-subtitle").textContent = parts.filter(Boolean).join(" · ");

    // Badges: Sockets, Quality, Corrupted, Unidentified, Mirrored, Granted Skills
    const badgesEl = $("item-badges");
    badgesEl.innerHTML = "";
    const addBadge = (text, cls = "") => {
      const sp = document.createElement("span");
      sp.className = `item-badge${cls ? " " + cls : ""}`;
      sp.textContent = text;
      badgesEl.appendChild(sp);
    };
    if (it.sockets > 0) addBadge(`Sockets: ${it.sockets}`);
    if (it.quality > 0) addBadge(`Quality: +${it.quality}%`);
    if (it.corrupted) addBadge("Corrupted", "corrupted");
    if (it.unidentified) addBadge("Unidentified", "corrupted");
    if (it.mirrored) addBadge("Mirrored");
    (it.granted_skills || []).forEach((sk) => addBadge(`Skill: ${sk}`, "skill"));

    // Flavour text (Unique lore)
    const flavEl = $("item-flavour");
    if (it.flavour_text && it.flavour_text.length > 0) {
      flavEl.textContent = it.flavour_text.join(" ");
      flavEl.classList.remove("hidden");
    } else {
      flavEl.textContent = "";
      flavEl.classList.add("hidden");
    }

    const isNormalBase = it.rarity === "Normal";
    $("ilvl-toggle").checked = isNormalBase && it.item_level > 0;

    // Filter controls for Sockets, Quality, Corrupted
    const sockWrap = $("sockets-wrap");
    if (it.sockets > 0) {
      $("sockets-label").textContent = `Sockets ≥ ${it.sockets}`;
      $("sockets-toggle").checked = false;
      sockWrap.classList.remove("hidden");
    } else {
      $("sockets-toggle").checked = false;
      sockWrap.classList.add("hidden");
    }

    const qualWrap = $("quality-wrap");
    if (it.quality > 0) {
      $("quality-label").textContent = `Quality ≥ ${it.quality}%`;
      $("quality-toggle").checked = isNormalBase && it.quality > 20;
      qualWrap.classList.remove("hidden");
    } else {
      $("quality-toggle").checked = false;
      qualWrap.classList.add("hidden");
    }

    const dpsWrap = $("dps-wrap");
    if (view.total_dps > 0) {
      const tol = state.config && state.config.roll_tolerance > 0 ? state.config.roll_tolerance : 0.85;
      const minDps = Math.floor(view.total_dps * tol);
      $("dps-label").textContent = `DPS ≥ ${minDps}`;
      $("dps-toggle").dataset.minDps = String(minDps);
      $("dps-toggle").checked = false;
      dpsWrap.classList.remove("hidden");
    } else {
      $("dps-toggle").checked = false;
      $("dps-toggle").dataset.minDps = "0";
      dpsWrap.classList.add("hidden");
    }

    if (it.corrupted) {
      $("corrupted-select").value = "true";
    } else if (isNormalBase) {
      $("corrupted-select").value = "false";
    } else {
      $("corrupted-select").value = "any";
    }

    const metrics = [];
    if (view.total_dps > 0) {
      metrics.push(`DPS: ${view.total_dps.toFixed(1)} (${view.pdps.toFixed(0)}p / ${view.edps.toFixed(0)}e)`);
    }
    if (it.waystone && it.waystone.tier) {
      metrics.push(`Tier ${it.waystone.tier} · Qty +${it.waystone.item_quantity}%`);
    }
    if (it.defence) {
      const d = it.defence;
      if (d.block_chance) metrics.push(`Block ${d.block_chance}%`);
      if (d.armour) metrics.push(`AR ${d.armour}`);
      if (d.evasion) metrics.push(`EV ${d.evasion}`);
      if (d.energy_shield) metrics.push(`ES ${d.energy_shield}`);
      if (d.spirit) metrics.push(`Spirit ${d.spirit}`);
    }
    $("item-metrics").textContent = metrics.join(" | ");

    const list = $("mod-list");
    list.innerHTML = "";
    (view.mods || []).forEach((m, idx) => {
      const row = document.createElement("div");
      row.className = `mod-row${m.matched ? "" : " unmatched"}`;

      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = !!m.enabled;
      cb.disabled = !m.matched;
      cb.dataset.index = idx;

      const kind = document.createElement("span");
      kind.className = `mod-kind ${m.kind}`;
      kind.textContent = m.kind;

      const txt = document.createElement("span");
      txt.className = "mod-text";
      txt.textContent = m.text;
      txt.title = m.stat_id || "Unmatched stat";

      const minInput = document.createElement("input");
      minInput.type = "number";
      minInput.className = "min-input";
      minInput.placeholder = "min";
      minInput.dataset.index = idx;
      if (m.min !== undefined && m.min !== null) {
        minInput.value = m.min;
      }
      if (!m.matched) minInput.disabled = true;

      row.append(cb, kind, txt, minInput);
      list.appendChild(row);
    });

    if (autoSearch) {
      runSearch();
    }
  }

  async function runSearch() {
    if (!state.currentView || !svc()) return;
    $("results-card").classList.remove("hidden");
    $("results-error").classList.add("hidden");
    $("price-banner").classList.add("hidden");
    $("listings-body").innerHTML = `<tr><td colspan="5" class="muted">Searching PoE 2 trade...</td></tr>`;
    setStatus("Querying GGG trade2 API...");

    const filters = [];
    const mods = state.currentView.mods || [];
    document.querySelectorAll("#mod-list .mod-row").forEach((row, idx) => {
      const m = mods[idx];
      if (!m || !m.matched) return;
      const cb = row.querySelector('input[type="checkbox"]');
      const minEl = row.querySelector(".min-input");
      const minVal = minEl.value !== "" ? parseFloat(minEl.value) : null;
      filters.push({
        stat_id: m.stat_id,
        min: Number.isFinite(minVal) ? minVal : null,
        enabled: cb.checked,
      });
    });

    try {
      const it = state.currentView.item;
      const minDps = $("dps-toggle").checked ? parseFloat($("dps-toggle").dataset.minDps || "0") : 0;
      const res = await svc().SearchItem({
        raw_text: state.currentView.raw_text,
        league: $("league-select").value,
        status: state.config ? state.config.status : "available",
        include_item_level: $("ilvl-toggle").checked,
        include_quality: $("quality-toggle").checked,
        min_sockets: $("sockets-toggle").checked && it && it.sockets > 0 ? it.sockets : 0,
        min_dps: Number.isFinite(minDps) && minDps > 0 ? minDps : 0,
        corrupted_mode: $("corrupted-select").value,
        filters,
      });

      state.tradeURL = res.trade_url || "";
      $("open-trade-btn").classList.toggle("hidden", !state.tradeURL);
      $("results-total").textContent = `${res.total.toLocaleString()} total`;

      if (res.summary && res.summary.Count > 0) {
        const s = res.summary;
        const divRate = s.DivineRate || state.divineRate || 0;
        const chaosRate = res.chaos_rate || state.chaosRate || 0;
        const fmtEquiv = (ex) => {
          const parts = [];
          if (divRate > 0) parts.push(`${(ex / divRate).toFixed(2)} div`);
          if (chaosRate > 0) parts.push(`${(ex / chaosRate).toFixed(1)} chaos`);
          return parts.join(" · ");
        };
        const updatedLabel = formatRatesAge(res.rates_updated_at || state.ratesUpdatedAt);
        const rateSummary = [
          divRate > 0 ? `1 Div = ${Math.round(divRate)} ex` : "",
          chaosRate > 0 ? `1 Chaos = ${Math.round(chaosRate)} ex` : "",
        ].filter(Boolean).join(" · ");

        $("price-banner").innerHTML = `
          <div class="equiv-grid">
            <div class="equiv-cell">
              <span class="equiv-label">Median (n=${s.Count})</span>
              <span class="equiv-primary">${s.Median.toFixed(1)} ex</span>
              <span class="equiv-secondary">${fmtEquiv(s.Median)}</span>
            </div>
            <div class="equiv-cell">
              <span class="equiv-label">Lowest</span>
              <span class="equiv-primary">${s.Min.toFixed(1)} ex</span>
              <span class="equiv-secondary">${fmtEquiv(s.Min)}</span>
            </div>
            <div class="equiv-cell">
              <span class="equiv-label">Average</span>
              <span class="equiv-primary">${s.Mean.toFixed(1)} ex</span>
              <span class="equiv-secondary">${fmtEquiv(s.Mean)}</span>
            </div>
          </div>
          <div class="equiv-meta">
            <span>${rateSummary}</span>
            <span>Rates updated ${updatedLabel}</span>
          </div>
        `;
        $("price-banner").classList.remove("hidden");
      }

      const tbody = $("listings-body");
      tbody.innerHTML = "";
      if (!res.listings || res.listings.length === 0) {
        tbody.innerHTML = `<tr><td colspan="5" class="muted">No matching listings found. Try disabling a mod or lowering min values.</td></tr>`;
      } else {
        res.listings.forEach((l) => {
          const tr = document.createElement("tr");
          const normStr = l.norm_exalt > 0 && !l.price_text.includes("exalted")
            ? ` <span class="muted">(~${Math.round(l.norm_exalt)} ex)</span>` : "";
          let priceCls = "";
          if (l.price_text.includes("divine")) priceCls = "price-divine";
          else if (l.price_text.includes("exalted")) priceCls = "price-exalted";
          else if (l.price_text.includes("chaos")) priceCls = "price-chaos";
          const feeStr = l.fee > 0
            ? ` <span class="fee-tag" title="Instant Buyout Gold Fee">${l.fee.toLocaleString()}g</span>` : "";
          tr.innerHTML = `
            <td><strong class="${priceCls}">${escapeHTML(l.price_text)}</strong>${normStr}${feeStr}</td>
            <td>${escapeHTML(l.item_name)}</td>
            <td class="muted">${escapeHTML(l.seller)}</td>
            <td class="muted">${escapeHTML(l.age)}</td>
            <td class="action-cell"></td>
          `;
          const actionCell = tr.lastElementChild;
          if (l.instant_buyout) {
            const btn = document.createElement("button");
            btn.className = "btn btn-sm btn-travel";
            btn.textContent = "Travel to Hideout";
            btn.title = l.hideout_token
              ? "Travel directly to seller's hideout in-game"
              : "Opens on trade site (set POESESSID in Settings for 1-click travel)";
            btn.onclick = async () => {
              btn.disabled = true;
              setStatus("Requesting Travel to Hideout...");
              try {
                const msg = await svc().TravelToHideout(l.hideout_token || "", state.tradeURL);
                setStatus(msg);
              } catch (err) {
                setStatus(`Travel failed: ${err}`);
              } finally {
                btn.disabled = false;
              }
            };
            actionCell.appendChild(btn);
          } else if (l.whisper) {
            const btn = document.createElement("button");
            btn.className = "btn btn-sm";
            btn.textContent = "Whisper";
            btn.onclick = () => {
              svc().CopyText(l.whisper);
              setStatus(`Copied whisper for ${l.seller}`);
            };
            actionCell.appendChild(btn);
          }
          if (l.tooltip) {
            tr.addEventListener("mouseenter", (ev) => showTooltip(l.tooltip, ev));
            tr.addEventListener("mousemove", (ev) => positionTooltip(ev));
            tr.addEventListener("mouseleave", hideTooltip);
          }
          tbody.appendChild(tr);
        });
      }
      setStatus(`Found ${res.total.toLocaleString()} listings`);

      state.lastDebug = res.debug || null;
      if (res.debug) {
        $("debug-sent").textContent = JSON.stringify({
          league: res.debug.league,
          parsed_item: res.debug.parsed_item,
          request_payload: res.debug.request_payload,
        }, null, 2);
        $("debug-recv").textContent = JSON.stringify({
          search_response: res.debug.search_response,
          fetched_raw: res.debug.fetched_raw,
        }, null, 2);
        $("debug-card").classList.remove("hidden");
      } else {
        $("debug-card").classList.add("hidden");
      }
    } catch (err) {
      $("listings-body").innerHTML = "";
      $("results-error").textContent = String(err);
      $("results-error").classList.remove("hidden");
      setStatus("Search failed");
    }
  }

  async function loadRates() {
    if (!svc()) return;
    setStatus("Loading Currency Exchange rates...");
    try {
      const league = $("league-select").value;
      state.rates = await svc().GetRates(league, 60);
      renderRates();
      setStatus(`Loaded ${state.rates.length} currency pairs`);
    } catch (err) {
      setStatus(`Rates error: ${err}`);
    }
  }

  function renderRates() {
    const q = $("rates-filter").value.trim().toLowerCase();
    const tbody = $("rates-body");
    const frag = document.createDocumentFragment();
    const filtered = state.rates.filter(
      (r) => !q || r.base.toLowerCase().includes(q) || r.quote.toLowerCase().includes(q)
    );
    filtered.forEach((r) => {
      const tr = document.createElement("tr");
      tr.innerHTML = `
        <td><strong>${escapeHTML(r.base)}</strong></td>
        <td>${r.ratio.toFixed(2)}</td>
        <td>${escapeHTML(r.quote)}</td>
        <td class="muted">${r.volume_base.toLocaleString()} / ${r.volume_quote.toLocaleString()}</td>
      `;
      frag.appendChild(tr);
    });
    tbody.replaceChildren(frag);
  }

  function appendLogEvent(ev) {
    const feed = $("log-feed");
    if (feed.firstElementChild && feed.firstElementChild.classList.contains("muted")) {
      feed.innerHTML = "";
    }
    const row = document.createElement("div");
    row.className = "log-entry";
    const ts = new Date(ev.timestamp).toLocaleTimeString();

    if (ev.trade) {
      const dir = ev.kind === "trade_whisper_in" ? "BUYER" : "OFFER";
      row.innerHTML = `
        <div>
          <strong>[${dir}] ${escapeHTML(ev.player)}</strong> — ${escapeHTML(ev.trade.item_name)}
          <span class="muted">(${ev.trade.price} ${escapeHTML(ev.trade.currency)}${ev.trade.stash_tab ? ` · tab "${escapeHTML(ev.trade.stash_tab)}" ${ev.trade.left},${ev.trade.top}` : ""})</span>
        </div>
        <span class="muted">${ts}</span>
      `;
    } else if (ev.area) {
      row.innerHTML = `<div><span class="muted">[AREA]</span> ${escapeHTML(ev.area)}</div><span class="muted">${ts}</span>`;
    } else {
      row.innerHTML = `<div><strong>${escapeHTML(ev.player || ev.kind)}</strong>: ${escapeHTML(ev.message || "")}</div><span class="muted">${ts}</span>`;
    }

    feed.prepend(row);
    if (state.activeTab !== "log") {
      state.unreadLogs++;
      $("log-badge").textContent = state.unreadLogs;
      $("log-badge").classList.remove("hidden");
    }
  }

  function formatRatesAge(iso) {
    if (!iso) return "just now";
    const diffSec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
    if (diffSec < 60) return "<1m ago";
    return `${Math.floor(diffSec / 60)}m ago`;
  }

  function updateConverter() {
    const out = $("conv-output");
    if (!out) return;
    const amt = parseFloat($("conv-amount").value);
    const cur = $("conv-currency").value;
    if (!Number.isFinite(amt) || amt < 0 || state.divineRate <= 0) {
      out.textContent = "Waiting for live exchange rates...";
      return;
    }
    let ex = amt;
    if (cur === "divine") ex = amt * state.divineRate;
    else if (cur === "chaos" && state.chaosRate > 0) ex = amt * state.chaosRate;

    const parts = [];
    if (cur !== "exalted") parts.push(`${ex.toFixed(1)} Exalted`);
    if (cur !== "divine") parts.push(`${(ex / state.divineRate).toFixed(2)} Divine`);
    if (cur !== "chaos" && state.chaosRate > 0) parts.push(`${(ex / state.chaosRate).toFixed(1)} Chaos`);
    out.textContent = parts.join("  |  ");
  }

  function showTooltip(tt, ev) {
    const el = $("item-tooltip");
    if (!el || !tt) return;

    const rarity = tt.rarity || "Normal";
    el.className = `poe-tooltip tt-${rarity}`;

    const sections = [];

    // Properties section
    const propLines = [];
    (tt.properties || []).forEach((p) => {
      if (p.value) {
        propLines.push(`<div class="tt-prop">${escapeHTML(p.name)}: <span class="tt-val${p.augmented ? " aug" : ""}">${escapeHTML(p.value)}</span></div>`);
      } else {
        propLines.push(`<div class="tt-prop">${escapeHTML(p.name)}</div>`);
      }
    });
    if (propLines.length > 0) sections.push(propLines.join(""));

    // Requirements, Sockets, iLvl
    const metaLines = [];
    if (tt.requirements && tt.requirements.length > 0) {
      metaLines.push(`<div class="tt-meta">Requires <span>${escapeHTML(tt.requirements.join(", "))}</span></div>`);
    }
    if (tt.sockets > 0) {
      metaLines.push(`<div class="tt-meta">Sockets: <span>${"● ".repeat(tt.sockets).trim()}</span></div>`);
    }
    if (tt.ilvl > 0) {
      metaLines.push(`<div class="tt-meta">Item Level: <span>${tt.ilvl}</span></div>`);
    }
    if (metaLines.length > 0) sections.push(metaLines.join(""));

    // Enchants / Runes
    const augMods = [];
    (tt.enchant_mods || []).forEach((m) => augMods.push(`<div class="tt-mod enchant">${escapeHTML(m)}</div>`));
    (tt.rune_mods || []).forEach((m) => augMods.push(`<div class="tt-mod rune">${escapeHTML(m)}</div>`));
    if (augMods.length > 0) sections.push(augMods.join(""));

    // Implicits
    if (tt.implicit_mods && tt.implicit_mods.length > 0) {
      sections.push(tt.implicit_mods.map((m) => `<div class="tt-mod">${escapeHTML(m)}</div>`).join(""));
    }

    // Explicits / Fractured / Desecrated
    const expMods = [];
    (tt.fractured_mods || []).forEach((m) => expMods.push(`<div class="tt-mod fractured">${escapeHTML(m)}</div>`));
    (tt.explicit_mods || []).forEach((m) => expMods.push(`<div class="tt-mod">${escapeHTML(m)}</div>`));
    (tt.desecrated_mods || []).forEach((m) => expMods.push(`<div class="tt-mod desecrated">${escapeHTML(m)}</div>`));
    if (expMods.length > 0) sections.push(expMods.join(""));

    // Unidentified / Corrupted
    const flags = [];
    if (tt.unidentified) flags.push(`<div class="tt-corrupted">Unidentified</div>`);
    if (tt.corrupted) flags.push(`<div class="tt-corrupted">Corrupted</div>`);
    if (flags.length > 0) sections.push(flags.join(""));

    // Flavour text
    if (tt.flavour_text && tt.flavour_text.length > 0) {
      sections.push(`<div class="tt-flavour">${tt.flavour_text.map(escapeHTML).join("<br>")}</div>`);
    }

    const titleHTML = tt.name
      ? `<div class="tt-name">${escapeHTML(tt.name)}</div><div class="tt-type">${escapeHTML(tt.type_line)}</div>`
      : `<div class="tt-name">${escapeHTML(tt.type_line)}</div>`;

    el.innerHTML = `
      <div class="tt-header">${titleHTML}</div>
      <div class="tt-body">${sections.join('<div class="tt-sep"></div>')}</div>
    `;
    el.classList.remove("hidden");
    positionTooltip(ev);
  }

  function positionTooltip(ev) {
    const el = $("item-tooltip");
    if (!el || el.classList.contains("hidden")) return;
    const pad = 14;
    const rect = el.getBoundingClientRect();
    let left = ev.clientX + 16;
    let top = ev.clientY - 12;

    if (left + rect.width + pad > window.innerWidth) {
      left = Math.max(pad, ev.clientX - rect.width - 16);
    }
    if (top + rect.height + pad > window.innerHeight) {
      top = Math.max(pad, window.innerHeight - rect.height - pad);
    }
    if (top < pad) top = pad;

    el.style.left = `${left}px`;
    el.style.top = `${top}px`;
  }

  function hideTooltip() {
    const el = $("item-tooltip");
    if (el) el.classList.add("hidden");
  }

  function escapeHTML(str) {
    return String(str || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  // Event bindings
  document.querySelectorAll(".tab").forEach((el) => {
    el.addEventListener("click", () => switchTab(el.dataset.tab));
  });

  $("search-btn").addEventListener("click", runSearch);
  $("open-trade-btn").addEventListener("click", () => {
    if (state.tradeURL && svc()) svc().OpenURL(state.tradeURL);
  });

  $("copy-debug-btn").addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (state.lastDebug && svc()) {
      svc().CopyText(JSON.stringify(state.lastDebug, null, 2));
      setStatus("Copied full Debug JSON to clipboard");
    }
  });

  $("parse-paste-btn").addEventListener("click", async () => {
    const raw = $("paste-input").value.trim();
    if (!raw || !svc()) return;
    try {
      const view = await svc().ParseItemText(raw);
      renderParsedItem(view, true);
    } catch (err) {
      setStatus(`Parse error: ${err}`);
    }
  });

  $("pin-toggle").addEventListener("change", (e) => {
    if (svc()) svc().SetAlwaysOnTop(e.target.checked);
  });

  $("hide-btn").addEventListener("click", () => {
    if (svc()) svc().HideOverlay();
  });

  $("notice-quit-btn").addEventListener("click", () => {
    if (svc()) svc().QuitApp();
  });

  $("notice-dismiss-btn").addEventListener("click", () => {
    $("app-notice").classList.add("hidden");
  });

  window.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && svc()) {
      svc().HideOverlay();
    }
  });

  window.addEventListener("blur", () => {
    if (state.config && state.config.auto_hide_on_blur && svc()) {
      svc().HideOverlay();
    }
  });

  $("league-select").addEventListener("change", async (e) => {
    if (!state.config || !svc()) return;
    state.config.league = e.target.value;
    await svc().SaveConfig(state.config);
    state.rates = [];
    if (state.activeTab === "rates") loadRates();
  });

  $("sync-btn").addEventListener("click", async () => {
    if (!svc()) return;
    setStatus("Syncing GGG trade2 metadata...");
    try {
      const msg = await svc().SyncMetadata();
      setStatus(msg);
    } catch (err) {
      setStatus(`Sync failed: ${err}`);
    }
  });

  $("refresh-rates-btn").addEventListener("click", loadRates);
  $("rates-filter").addEventListener("input", renderRates);
  $("conv-amount").addEventListener("input", updateConverter);
  $("conv-currency").addEventListener("change", updateConverter);

  $("settings-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!svc()) return;
    const cfg = {
      league: $("league-select").value,
      status: $("cfg-status").value,
      roll_tolerance: parseFloat($("cfg-tolerance").value) || 0.85,
      result_limit: parseInt($("cfg-limit").value, 10) || 10,
      log_path: $("cfg-logpath").value.trim(),
      session_id: $("cfg-sessid").value.trim(),
      prefer_pseudo: $("cfg-pseudo").checked,
      auto_search_on_copy: $("cfg-autosearch").checked,
      auto_hide_on_blur: $("cfg-autohide").checked,
      always_on_top: $("cfg-ontop").checked,
      debug_mode: $("cfg-debug").checked,
    };
    try {
      await svc().SaveConfig(cfg);
      $("settings-msg").textContent = "Saved!";
      setTimeout(() => ($("settings-msg").textContent = ""), 2000);
    } catch (err) {
      $("settings-msg").textContent = `Error: ${err}`;
    }
  });

  // Boot Wails v3 listeners (ES modules are deferred, so DOM is already parsed)
  const boot = async () => {
    onEvent("status:ready", applyStatus);
    onEvent("clipboard:item", (view) => {
      switchTab("check");
      renderParsedItem(view, state.config ? state.config.auto_search_on_copy : true);
    });
    onEvent("trade:event", appendLogEvent);
    onEvent("app:notice", (msg) => {
      $("app-notice-text").textContent = String(msg || "");
      $("app-notice").classList.remove("hidden");
    });
    try {
      const st = await svc().GetStatus();
      applyStatus(st);
    } catch (err) {
      setStatus(`Init error: ${err}`);
    }
  };
  if (document.readyState === "loading") {
    window.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
