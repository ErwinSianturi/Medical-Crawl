/**
 * Medical Article Crawler — Control Center Frontend Application
 * Clean Modular Architecture
 */

// Application State
const state = {
  activeTab: 'dashboard',
  allArticles: [],
  allRunsList: [],
  activeSourcesList: [],
  runDaysList: [],
  todayRunData: null,
  schedulerStatus: null,
  crawlerStatus: null,
  isCrawling: false,
  pollInterval: null,
  
  // Catalog filters
  catalog: {
    search: '',
    category: 'all',
    source: 'all',
    day: '',
    runId: 'all',
    sort: 'newest',
    filteredArticles: []
  },

  // History filters
  history: {
    selectedDay: '',
    selectedSource: 'all'
  },

  // Modals & Pending Actions
  currentDetailArticle: null,
  articlePendingDelete: null,
  runPendingDelete: null,
  currentSchedulerHour: 1,
  currentSchedulerMinute: 0,

  // Live Telemetry Log Feed
  telemetryLogs: []
};

// ==========================================
// Initialization
// ==========================================
document.addEventListener('DOMContentLoaded', async () => {
  // Check hash or path on load
  const validTabs = ['dashboard', 'articles', 'history', 'sources', 'settings'];
  const pathPart = window.location.pathname.replace(/^\/+/, '').split('/')[0];
  const initialHash = window.location.hash.replace('#', '') || (validTabs.includes(pathPart) ? pathPart : '') || 'dashboard';
  switchTab(initialHash, {}, false);

  // Initialize icons
  lucide.createIcons();

  // Setup modal listeners
  setupModalListeners();

  // Load initial data concurrently
  await Promise.all([
    fetchStatus(),
    loadTodayRun(),
    loadRunsHistory(),
    loadSchedulerStatus(),
    loadSources(),
    loadArticles(),
    loadSystemSettings()
  ]);

  // Handle hash changes (back/forward navigation)
  window.addEventListener('hashchange', () => {
    const hash = window.location.hash.replace('#', '') || 'dashboard';
    if (hash !== state.activeTab) {
      switchTab(hash, {}, false);
    }
  });
});

// ==========================================
// Tab Router & Navigation
// ==========================================
function switchTab(tabName, options = {}, updateHash = true) {
  const validTabs = ['dashboard', 'articles', 'history', 'sources', 'settings'];
  if (!validTabs.includes(tabName)) {
    tabName = 'dashboard';
  }

  state.activeTab = tabName;

  // Update URL hash
  if (updateHash) {
    window.location.hash = tabName;
  }

  // Toggle view containers
  const tabContainers = {
    dashboard: document.getElementById('tab-dashboard'),
    articles: document.getElementById('tab-articles'),
    history: document.getElementById('tab-history'),
    sources: document.getElementById('tab-sources'),
    settings: document.getElementById('tab-settings')
  };

  Object.entries(tabContainers).forEach(([name, el]) => {
    if (!el) return;
    if (name === tabName) {
      el.classList.remove('hidden');
    } else {
      el.classList.add('hidden');
    }
  });

  // Update navigation button active styles (Desktop & Mobile)
  document.querySelectorAll('.nav-tab-btn').forEach(btn => {
    const target = btn.dataset.tab;
    if (target === tabName) {
      btn.classList.add('active', 'text-emerald-700', 'bg-emerald-50', 'border-emerald-200');
      btn.classList.remove('text-slate-600', 'hover:text-slate-900', 'hover:bg-slate-100', 'border-transparent');
    } else {
      btn.classList.remove('active', 'text-emerald-700', 'bg-emerald-50', 'border-emerald-200');
      btn.classList.add('text-slate-600', 'hover:text-slate-900', 'hover:bg-slate-100', 'border-transparent');
    }
  });

  // Handle tab-specific filter presets
  if (tabName === 'articles') {
    if (options.source) {
      state.catalog.source = options.source;
    }
    if (options.runId) {
      state.catalog.runId = options.runId;
    }
    if (options.day) {
      state.catalog.day = options.day;
    }
    if (options.category) {
      state.catalog.category = options.category;
    }
    syncCatalogFilterUI();
    applyCatalogFilters();
  } else if (tabName === 'history') {
    if (options.day) {
      state.history.selectedDay = options.day;
      const select = document.getElementById('export-day-select');
      if (select) select.value = options.day;
    }
    renderRunsTimeline();
  } else if (tabName === 'settings') {
    loadSystemSettings();
  }

  window.scrollTo({ top: 0, behavior: 'smooth' });
  lucide.createIcons();
}

// ==========================================
// API Communications & Data Loaders
// ==========================================

async function safeFetchJSON(url, options = {}) {
  try {
    const res = await fetch(url, options);
    const text = await res.text();
    let data = null;
    if (text && text.trim() !== '') {
      try {
        data = JSON.parse(text);
      } catch (err) {
        data = { error: text.trim(), raw: text };
      }
    }
    return { res, ok: res.ok, status: res.status, data: data || {} };
  } catch (netErr) {
    return { res: null, ok: false, status: 0, data: { error: netErr.message || 'Network error' } };
  }
}

async function fetchStatus() {
  try {
    const { ok, data } = await safeFetchJSON('/api/crawl/status');
    if (!ok || !data) return;
    state.crawlerStatus = data;
    updateUIWithStatus(data);
  } catch (err) {
    console.warn('Status poll error:', err);
  }
}

async function loadTodayRun() {
  try {
    const { ok, data } = await safeFetchJSON('/api/runs/today');
    if (!ok || !data) return;
    state.todayRunData = data;
    renderTodayRunSummary(data);
  } catch (err) {
    console.warn('Failed to load today run:', err);
  }
}

async function loadRunsHistory() {
  try {
    const { ok, data } = await safeFetchJSON('/api/runs');
    if (!ok || !data) return;
    state.allRunsList = Array.isArray(data) ? data : [];
    renderRunsTimeline();
    updateRunOptionsInCatalog();
    await loadRunDays();
  } catch (err) {
    console.warn('Failed to load runs history:', err);
  }
}

async function loadRunDays() {
  try {
    const { ok, data } = await safeFetchJSON('/api/runs/days');
    if (!ok || !data) return;
    state.runDaysList = Array.isArray(data) ? data : [];
    
    // Update Day dropdown in History tab
    const historyDaySelect = document.getElementById('export-day-select');
    if (historyDaySelect) {
      const currentVal = state.history.selectedDay || historyDaySelect.value || '';
      historyDaySelect.innerHTML = '<option value="">Semua Tanggal (All Days)</option>' + state.runDaysList.map(d => {
        const isSel = d.date === currentVal ? 'selected' : '';
        return `<option value="${escapeHTML(d.date)}" ${isSel}>${escapeHTML(d.display)} (${d.runs_count} run, ${d.total_items} art)</option>`;
      }).join('');
    }

    // Update Day dropdown in Catalog tab
    const catalogDaySelect = document.getElementById('catalog-day-filter');
    if (catalogDaySelect) {
      const currentVal = state.catalog.day || catalogDaySelect.value || '';
      catalogDaySelect.innerHTML = '<option value="">Semua Tanggal</option>' + state.runDaysList.map(d => {
        const isSel = d.date === currentVal ? 'selected' : '';
        return `<option value="${escapeHTML(d.date)}" ${isSel}>${escapeHTML(d.display)} (${d.total_items} art)</option>`;
      }).join('');
    }
  } catch (e) {
    console.warn('Failed to load run days:', e);
  }
}

async function loadSchedulerStatus() {
  try {
    const { ok, data } = await safeFetchJSON('/api/scheduler/status');
    if (!ok || !data) return;
    state.schedulerStatus = data;
    renderSchedulerInfo(data);
  } catch (err) {
    console.warn('Failed to load scheduler status:', err);
  }
}

async function loadSources() {
  try {
    const { ok, data } = await safeFetchJSON('/api/sources');
    if (!ok || !data) return;
    state.activeSourcesList = Array.isArray(data) ? data : [];
    
    renderSourcesList(state.activeSourcesList);
    updateSourceDropdowns(state.activeSourcesList);

    // Update Header active sources badge
    const headerCount = document.getElementById('header-sources-count');
    if (headerCount) {
      headerCount.innerHTML = `<i data-lucide="shield-check" class="w-3.5 h-3.5 mr-1 text-emerald-600"></i> ${state.activeSourcesList.length} Active Sources`;
    }
    lucide.createIcons();
  } catch (err) {
    console.warn('Failed to load sources:', err);
  }
}

async function loadArticles() {
  try {
    const { ok, data } = await safeFetchJSON('/api/articles');
    if (!ok || !data) return;
    if (Array.isArray(data)) {
      state.allArticles = data;
      
      // Update badge counts
      const catalogCountBadge = document.getElementById('catalog-total-badge');
      if (catalogCountBadge) {
        catalogCountBadge.textContent = `${data.length} Articles`;
      }

      // Re-populate categories filter
      populateCategoryFilters(data);

      // Re-render
      applyCatalogFilters();
      renderSourcesList(state.activeSourcesList);
      lucide.createIcons();
    }
  } catch (err) {
    console.warn('loadArticles error:', err);
  }
}

// ==========================================
// Dashboard & Live Crawl Logic
// ==========================================

async function handleStartCrawl(event) {
  if (event) event.preventDefault();

  const topic = 'All Topics';
  const source = document.getElementById('source-select')?.value || 'all';
  const limit = parseInt(document.getElementById('limit-input')?.value, 10) || 20;

  setCrawlingState(true);
  updateStatusBadge('Running');
  
  const errorBanner = document.getElementById('error-banner');
  if (errorBanner) errorBanner.classList.add('hidden');
  
  const activityDetail = document.getElementById('activity-detail');
  if (activityDetail) {
    activityDetail.textContent = `Memulai crawling (Target: ${limit} artikel)...`;
  }

  addTelemetryLog(`[START] Inisialisasi crawling untuk sumber: ${source === 'all' ? 'Semua Sumber' : source}`);

  try {
    const { ok, data } = await safeFetchJSON('/api/crawl', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ topic, source, limit })
    });

    if (!ok) {
      throw new Error(data.error || data.message || 'Gagal memulai crawling');
    }

    updateUIWithStatus(data);

    if (state.pollInterval) clearInterval(state.pollInterval);
    state.pollInterval = setInterval(pollCrawlProgress, 800);
  } catch (err) {
    showError(err.message);
    setCrawlingState(false);
    updateStatusBadge('Failed');
    addTelemetryLog(`[ERROR] ${err.message}`, 'error');
  }
}

async function pollCrawlProgress() {
  try {
    const { ok, data } = await safeFetchJSON('/api/crawl/status');
    if (!ok || !data) return;
    state.crawlerStatus = data;
    updateUIWithStatus(data);

    // If crawl ended
    if (data.status === 'Completed' || data.status === 'Failed' || data.status === 'Stopped') {
      clearInterval(state.pollInterval);
      state.pollInterval = null;
      setCrawlingState(false);
      
      await Promise.all([
        loadArticles(),
        loadTodayRun(),
        loadRunsHistory()
      ]);

      if (data.status === 'Completed') {
        showToast(`Crawling selesai! ${data.total_new || data.collected || 0} artikel baru berhasil dikumpulkan.`, 'success');
        addTelemetryLog(`[COMPLETED] Crawl selesai. Total artikel: ${data.collected} (${data.total_new} baru, ${data.total_duplicate} duplikat).`, 'success');
      } else if (data.status === 'Failed' && data.error_message) {
        showError(data.error_message);
        addTelemetryLog(`[FAILED] ${data.error_message}`, 'error');
      }
    }
  } catch (err) {
    console.warn('Polling error:', err);
  }
}

async function handleStopCrawl() {
  try {
    await fetch('/api/crawl/stop', { method: 'POST' });
    setCrawlingState(false);
    updateStatusBadge('Waiting');
    const act = document.getElementById('activity-detail');
    if (act) act.textContent = 'Crawling dihentikan oleh pengguna.';
    showToast('Proses crawling telah dihentikan.', 'info');
    addTelemetryLog('[STOP] Crawling dihentikan oleh pengguna.');
  } catch (err) {
    console.error('Failed to stop crawl:', err);
  }
}

function setCrawlingState(crawling) {
  state.isCrawling = crawling;
  const btnStart = document.getElementById('btn-start');
  const btnStartLabel = document.getElementById('btn-start-label');
  const btnStop = document.getElementById('btn-stop');

  if (crawling) {
    if (btnStart) {
      btnStart.disabled = true;
      btnStart.classList.add('opacity-75', 'cursor-not-allowed');
    }
    if (btnStartLabel) btnStartLabel.textContent = 'Crawling...';
    if (btnStop) {
      btnStop.classList.remove('hidden');
      btnStop.classList.add('inline-flex');
    }
  } else {
    if (btnStart) {
      btnStart.disabled = false;
      btnStart.classList.remove('opacity-75', 'cursor-not-allowed');
    }
    if (btnStartLabel) btnStartLabel.textContent = 'Start Crawl';
    if (btnStop) {
      btnStop.classList.add('hidden');
      btnStop.classList.remove('inline-flex');
    }
  }
}

function updateStatusBadge(status) {
  const badge = document.getElementById('status-badge');
  if (!badge) return;

  let colorClass = 'bg-slate-100 text-slate-700';
  let dotColor = 'bg-slate-400';

  if (status === 'Running') {
    colorClass = 'bg-blue-100 text-blue-800 animate-pulse';
    dotColor = 'bg-blue-500';
  } else if (status === 'Completed') {
    colorClass = 'bg-emerald-100 text-emerald-800';
    dotColor = 'bg-emerald-500';
  } else if (status === 'Failed') {
    colorClass = 'bg-rose-100 text-rose-800';
    dotColor = 'bg-rose-500';
  } else if (status === 'Waiting') {
    colorClass = 'bg-amber-100 text-amber-800';
    dotColor = 'bg-amber-500';
  } else if (status === 'Stopped') {
    colorClass = 'bg-slate-200 text-slate-800';
    dotColor = 'bg-slate-600';
  }

  badge.className = `inline-flex items-center px-3 py-1 rounded-full text-xs font-bold ${colorClass}`;
  badge.innerHTML = `<span class="w-2 h-2 rounded-full ${dotColor} mr-2"></span>${status}`;
}

function updateUIWithStatus(data) {
  if (!data) return;

  updateStatusBadge(data.status);

  const collected = data.collected || 0;
  const total = data.total || data.limit || 20;
  const pct = data.percentage || (total > 0 ? Math.min(100, Math.round((collected / total) * 100)) : 0);

  const countLabel = document.getElementById('count-label');
  const pctLabel = document.getElementById('pct-label');
  const progressBar = document.getElementById('progress-bar');
  const currentSourceLabel = document.getElementById('current-source-label');
  const currentItemLabel = document.getElementById('current-item-label');
  const activityDetail = document.getElementById('activity-detail');

  if (countLabel) countLabel.textContent = `${collected} / ${total}`;
  if (pctLabel) pctLabel.textContent = `${pct}%`;
  if (progressBar) progressBar.style.width = `${pct}%`;

  if (data.current_source && currentSourceLabel) {
    currentSourceLabel.textContent = `Source: ${data.current_source}`;
  }
  if (data.current_title && currentItemLabel) {
    currentItemLabel.textContent = `Current: ${data.current_title}`;
    // Log telemetry if changed
    if (data.status === 'Running' && data.current_title) {
      addTelemetryLog(`[EXTRACT] ${data.current_title}`);
    }
  }

  if (activityDetail) {
    if (data.status === 'Running') {
      activityDetail.textContent = data.current_title || `Mengambil dan memproses artikel...`;
      setCrawlingState(true);
    } else if (data.status === 'Completed') {
      activityDetail.textContent = `Berhasil mengumpulkan ${collected} artikel bersih ke articles.json.`;
      setCrawlingState(false);
    } else if (data.status === 'Failed') {
      activityDetail.textContent = data.error_message || 'Crawling terhenti atau gagal.';
      setCrawlingState(false);
    }
  }

  // Render per-source live chips if available
  renderSourceStatsChips(data.source_stats);

  // Sync new articles into local cache incrementally
  if (data.articles && data.articles.length > 0) {
    const existingMap = new Map();
    state.allArticles.forEach(a => existingMap.set(getArticleId(a), a));
    data.articles.forEach(a => existingMap.set(getArticleId(a), a));
    state.allArticles = Array.from(existingMap.values());
  }
}

function renderSourceStatsChips(sourceStats) {
  const container = document.getElementById('live-source-stats-container');
  if (!container) return;

  if (!sourceStats || Object.keys(sourceStats).length === 0) {
    container.innerHTML = '';
    return;
  }

  container.innerHTML = Object.entries(sourceStats).map(([name, st]) => {
    let statusClass = 'bg-slate-50 text-slate-700 border-slate-200';
    if (st.status === 'RUNNING') statusClass = 'bg-blue-50 text-blue-800 border-blue-200 animate-pulse';
    else if (st.status === 'SUCCESS' || st.success > 0) statusClass = 'bg-emerald-50 text-emerald-800 border-emerald-200';
    else if (st.status === 'FAILED') statusClass = 'bg-rose-50 text-rose-800 border-rose-200';

    return `
      <div class="p-2 rounded-lg border text-xs font-mono flex items-center justify-between ${statusClass}">
        <div class="flex items-center space-x-2 truncate">
          <i data-lucide="shield" class="w-3.5 h-3.5 flex-shrink-0"></i>
          <span class="font-bold truncate">${escapeHTML(name)}</span>
        </div>
        <div class="text-[11px] font-semibold ml-2 whitespace-nowrap">
          <span>${st.success || 0}/${st.target || 0}</span>
          <span class="text-slate-400 ml-1">(${st.new || 0} new, ${st.failed || 0} fail)</span>
        </div>
      </div>
    `;
  }).join('');

  lucide.createIcons();
}

function addTelemetryLog(msg, type = 'info') {
  if (!msg) return;
  const timestamp = new Date().toLocaleTimeString('id-ID', { hour12: false });
  const logEntry = { timestamp, message: msg, type };
  
  // Prevent duplicate consecutive logs
  if (state.telemetryLogs.length > 0 && state.telemetryLogs[0].message === msg) {
    return;
  }

  state.telemetryLogs.unshift(logEntry);
  if (state.telemetryLogs.length > 30) {
    state.telemetryLogs.pop();
  }

  renderTelemetryLogs();
}

function renderTelemetryLogs() {
  const container = document.getElementById('telemetry-logs-container');
  if (!container) return;

  if (state.telemetryLogs.length === 0) {
    container.innerHTML = `<p class="text-xs text-slate-400 italic py-2 text-center">Menunggu aktivitas crawler...</p>`;
    return;
  }

  container.innerHTML = state.telemetryLogs.slice(0, 10).map(l => {
    let color = 'text-slate-600';
    let icon = 'info';
    if (l.type === 'error') { color = 'text-rose-600'; icon = 'alert-triangle'; }
    else if (l.type === 'success') { color = 'text-emerald-700'; icon = 'check-circle-2'; }

    return `
      <div class="flex items-start space-x-2 text-[11px] font-mono py-1 border-b border-slate-100 last:border-0 ${color}">
        <span class="text-slate-400 flex-shrink-0">${l.timestamp}</span>
        <span class="break-all flex-1">${escapeHTML(l.message)}</span>
      </div>
    `;
  }).join('');
}

function renderTodayRunSummary(data) {
  const latest = data?.latest_run;
  const badge = document.getElementById('today-run-badge');
  const runIdEl = document.getElementById('today-run-id');
  const startedEl = document.getElementById('today-run-started');
  const finishedEl = document.getElementById('today-run-finished');
  const articlesEl = document.getElementById('today-run-articles');
  const totalHariIniEl = document.getElementById('today-run-duplicates');
  const durationEl = document.getElementById('today-run-duration');

  if (!latest) {
    if (badge) {
      badge.textContent = 'Belum Ada Run Hari Ini';
      badge.className = 'ml-2.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-slate-100 text-slate-500';
    }
    if (runIdEl) runIdEl.textContent = 'No Run';
    return;
  }

  if (badge) {
    badge.textContent = `${latest.display_name} • ${latest.status}`;
    if (latest.status === 'COMPLETED') {
      badge.className = 'ml-2.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-emerald-100 text-emerald-800';
    } else if (latest.status === 'PARTIAL_SUCCESS' || latest.status === 'PARTIAL') {
      badge.className = 'ml-2.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-amber-100 text-amber-800';
    } else if (latest.status === 'RUNNING') {
      badge.className = 'ml-2.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-blue-100 text-blue-800 animate-pulse';
    } else if (latest.status === 'FAILED') {
      badge.className = 'ml-2.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-rose-100 text-rose-800';
    }
  }

  if (runIdEl) {
    runIdEl.textContent = latest.id;
    runIdEl.title = latest.id;
  }
  if (startedEl) startedEl.textContent = formatScrapedAt(latest.started_at);
  if (finishedEl) finishedEl.textContent = latest.finished_at ? formatScrapedAt(latest.finished_at) : 'Sedang Berjalan...';
  if (articlesEl) articlesEl.textContent = `${latest.total_success} Articles (${latest.total_new} New)`;

  const todayRuns = Array.isArray(data.today_runs) ? data.today_runs : [];
  const totalHariIni = todayRuns.reduce((sum, r) => sum + (r.total_new || 0), 0);
  if (totalHariIniEl) totalHariIniEl.textContent = `${totalHariIni} Artikel`;

  if (durationEl) {
    durationEl.textContent = latest.duration_sec > 0 ? `${latest.duration_sec.toFixed(1)}s` : '-';
  }
}

// ==========================================
// Articles Catalog Tab
// ==========================================

function populateCategoryFilters(articles) {
  const categorySelect = document.getElementById('catalog-category-filter');
  if (!categorySelect) return;

  const currentVal = state.catalog.category || 'all';
  const categoriesMap = new Map();

  articles.forEach(a => {
    const cat = (a.category || 'General Health').trim();
    if (cat) {
      categoriesMap.set(cat, (categoriesMap.get(cat) || 0) + 1);
    }
  });

  const sortedCategories = Array.from(categoriesMap.entries()).sort((a, b) => b[1] - a[1]);

  let optionsHTML = `<option value="all">Semua Kategori (${articles.length})</option>`;
  sortedCategories.forEach(([cat, count]) => {
    const isSelected = cat === currentVal ? 'selected' : '';
    optionsHTML += `<option value="${escapeHTML(cat)}" ${isSelected}>${escapeHTML(cat)} (${count})</option>`;
  });

  categorySelect.innerHTML = optionsHTML;
}

function updateRunOptionsInCatalog() {
  const select = document.getElementById('catalog-run-filter');
  if (!select) return;

  const currentVal = state.catalog.runId || 'all';
  let optionsHTML = '<option value="all">Semua Run / Sesi</option>';
  
  state.allRunsList.forEach(r => {
    const isSelected = (r.id === currentVal || r.display_name === currentVal) ? 'selected' : '';
    optionsHTML += `<option value="${escapeHTML(r.id)}" ${isSelected}>${escapeHTML(r.display_name)} (${r.total_success || 0} art)</option>`;
  });

  select.innerHTML = optionsHTML;
}

function syncCatalogFilterUI() {
  const searchInput = document.getElementById('catalog-search-input');
  const catSelect = document.getElementById('catalog-category-filter');
  const srcSelect = document.getElementById('catalog-source-filter');
  const daySelect = document.getElementById('catalog-day-filter');
  const runSelect = document.getElementById('catalog-run-filter');
  const sortSelect = document.getElementById('catalog-sort-select');

  if (searchInput) searchInput.value = state.catalog.search;
  if (catSelect) catSelect.value = state.catalog.category;
  if (srcSelect) srcSelect.value = state.catalog.source;
  if (daySelect) daySelect.value = state.catalog.day;
  if (runSelect) runSelect.value = state.catalog.runId;
  if (sortSelect) sortSelect.value = state.catalog.sort;
}

function onCatalogSearchInput(val) {
  state.catalog.search = (val || '').toLowerCase().trim();
  applyCatalogFilters();
}

function onCatalogCategoryChange(val) {
  state.catalog.category = val || 'all';
  applyCatalogFilters();
}

function onCatalogSourceChange(val) {
  state.catalog.source = val || 'all';
  applyCatalogFilters();
}

function onCatalogDayChange(val) {
  state.catalog.day = val || '';
  applyCatalogFilters();
}

function onCatalogRunChange(val) {
  state.catalog.runId = val || 'all';
  applyCatalogFilters();
}

function onCatalogSortChange(val) {
  state.catalog.sort = val || 'newest';
  applyCatalogFilters();
}

function resetCatalogFilters() {
  state.catalog.search = '';
  state.catalog.category = 'all';
  state.catalog.source = 'all';
  state.catalog.day = '';
  state.catalog.runId = 'all';
  state.catalog.sort = 'newest';
  syncCatalogFilterUI();
  applyCatalogFilters();
}

function applyCatalogFilters() {
  let list = [...state.allArticles];

  // 1. Search filter
  if (state.catalog.search) {
    const q = state.catalog.search;
    list = list.filter(a => {
      const t = (a.title || '').toLowerCase();
      const c = (a.category || '').toLowerCase();
      let d = '';
      if (Array.isArray(a.description)) {
        d = a.description.join(' ').toLowerCase();
      } else if (typeof a.description === 'string') {
        d = a.description.toLowerCase();
      }
      return t.includes(q) || c.includes(q) || d.includes(q);
    });
  }

  // 2. Category filter
  if (state.catalog.category && state.catalog.category !== 'all') {
    list = list.filter(a => (a.category || '').toLowerCase() === state.catalog.category.toLowerCase());
  }

  // 3. Source filter
  if (state.catalog.source && state.catalog.source !== 'all') {
    list = list.filter(a => matchesSource(a, state.catalog.source, state.catalog.source));
  }

  // 4. Day filter
  if (state.catalog.day) {
    list = list.filter(a => getRunLocalDate(a.scraped_at) === state.catalog.day);
  }

  // 5. Run filter
  if (state.catalog.runId && state.catalog.runId !== 'all') {
    const targetRun = state.allRunsList.find(r => r.id === state.catalog.runId || r.display_name === state.catalog.runId);
    const targetName = targetRun ? targetRun.display_name : state.catalog.runId;
    const targetID = targetRun ? targetRun.id : state.catalog.runId;
    const targetArticleIDs = new Set((targetRun && Array.isArray(targetRun.article_ids)) ? targetRun.article_ids : []);

    list = list.filter(a => {
      const artId = getArticleId(a);
      return (
        a.crawl_session === targetName ||
        a.crawl_session === targetID ||
        targetArticleIDs.has(artId)
      );
    });
  }

  // 6. Sort
  list = sortArticlesClient(list, state.catalog.sort);
  state.catalog.filteredArticles = list;

  renderCatalogGrid(list);
}

function renderCatalogGrid(articles) {
  const grid = document.getElementById('catalog-articles-grid');
  const emptyState = document.getElementById('catalog-empty-state');
  const filterCountEl = document.getElementById('catalog-filtered-count');

  if (filterCountEl) {
    filterCountEl.textContent = `Menampilkan ${articles.length} dari ${state.allArticles.length} artikel`;
  }

  if (!articles || articles.length === 0) {
    if (grid) grid.innerHTML = '';
    if (emptyState) emptyState.classList.remove('hidden');
    return;
  }

  if (emptyState) emptyState.classList.add('hidden');

  grid.innerHTML = articles.map(art => {
    const artId = getArticleId(art);
    const title = escapeHTML(art.title || 'Untitled Article');
    const category = escapeHTML(art.category || 'General Health');
    const hasImage = art.image && art.image !== '-' && art.image.trim() !== '';
    const scrapedAtText = formatScrapedAt(art.scraped_at);
    const hasSourceURL = Boolean(art.source_url && art.source_url.trim() !== '');

    let catColor = 'bg-blue-50 text-blue-700 border-blue-200';
    const catLower = category.toLowerCase();
    if (catLower.includes('cancer') || catLower.includes('kanker')) catColor = 'bg-purple-50 text-purple-700 border-purple-200';
    else if (catLower.includes('diabetes')) catColor = 'bg-emerald-50 text-emerald-700 border-emerald-200';
    else if (catLower.includes('vaccin') || catLower.includes('imun')) catColor = 'bg-teal-50 text-teal-700 border-teal-200';
    else if (catLower.includes('heart') || catLower.includes('jantung')) catColor = 'bg-rose-50 text-rose-700 border-rose-200';
    else if (catLower.includes('infect') || catLower.includes('kulit')) catColor = 'bg-amber-50 text-amber-700 border-amber-200';
    else if (catLower.includes('herbal') || catLower.includes('tanaman')) catColor = 'bg-lime-50 text-lime-700 border-lime-200';

    let descPreview = '';
    if (Array.isArray(art.description) && art.description.length > 0) {
      descPreview = art.description[0];
    } else if (typeof art.description === 'string') {
      descPreview = art.description.split('\n\n')[0] || art.description;
    }
    if (!descPreview || descPreview.trim() === '') descPreview = 'Tidak ada ringkasan konten tersedia.';

    let imageBlock = '';
    if (hasImage) {
      imageBlock = `
        <img
          src="${escapeHTML(art.image)}"
          alt="${title}"
          loading="lazy"
          onerror="this.onerror=null; this.parentElement.innerHTML='<div class=\\'w-full h-full flex flex-col items-center justify-center bg-slate-100 text-slate-400 font-mono text-xs\\'><i data-lucide=\\'image-off\\' class=\\'w-6 h-6 mb-1 text-slate-300\\'></i> Image: -</div>'; lucide.createIcons();"
          class="w-full h-full object-cover group-hover:scale-105 transition duration-300"
        />
      `;
    } else {
      imageBlock = `
        <div class="w-full h-full flex flex-col items-center justify-center bg-slate-100 text-slate-400">
          <i data-lucide="image-off" class="w-7 h-7 mb-1 text-slate-300"></i>
          <span class="font-mono text-xs text-slate-400 font-semibold">Image: -</span>
        </div>
      `;
    }

    return `
      <div class="article-card bg-white rounded-2xl border border-slate-200 overflow-hidden shadow-sm flex flex-col group relative">
        <div class="h-48 w-full bg-slate-100 relative overflow-hidden border-b border-slate-100 flex items-center justify-center cursor-pointer" onclick="openDetailModal('${escapeJS(artId)}')">
          ${imageBlock}
          <div class="absolute top-3 left-3">
            <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold ${catColor} border backdrop-blur-sm bg-white/90 shadow-xs">
              ${category}
            </span>
          </div>
          <div class="absolute top-3 right-3 flex items-center space-x-1">
            <button
              type="button"
              onclick="event.stopPropagation(); confirmDeleteArticle('${escapeJS(artId)}', '${escapeJS(art.title || '')}')"
              title="Hapus Artikel"
              class="p-1.5 rounded-lg bg-white/90 hover:bg-rose-50 text-slate-500 hover:text-rose-600 shadow-sm border border-slate-200/80 transition"
            >
              <i data-lucide="trash-2" class="w-3.5 h-3.5"></i>
            </button>
          </div>
        </div>

        <div class="p-4 flex-1 flex flex-col justify-between space-y-3">
          <div class="space-y-2">
            <h4
              onclick="openDetailModal('${escapeJS(artId)}')"
              class="font-bold text-slate-900 text-sm leading-snug group-hover:text-emerald-700 transition cursor-pointer line-clamp-2"
              title="${title}"
            >
              ${title}
            </h4>
            <p class="text-xs text-slate-600 leading-relaxed line-clamp-3">
              ${escapeHTML(descPreview)}
            </p>
          </div>

          <div class="pt-3 border-t border-slate-100 space-y-2">
            <div class="flex items-center justify-between text-[11px] text-slate-500 font-mono">
              <span class="flex items-center" title="Waktu Scraping: ${scrapedAtText}">
                <i data-lucide="clock" class="w-3 h-3 mr-1 text-emerald-600 flex-shrink-0"></i>
                <span class="truncate max-w-[170px]">${scrapedAtText}</span>
              </span>
              <span class="text-[10px] text-slate-400 uppercase tracking-wider">${escapeHTML(artId.substring(0, 10))}</span>
            </div>

            <div class="flex items-center justify-between pt-1 gap-2">
              <button
                type="button"
                onclick="openDetailModal('${escapeJS(artId)}')"
                class="inline-flex items-center px-3 py-1.5 text-xs font-semibold text-emerald-700 bg-emerald-50 hover:bg-emerald-100 border border-emerald-200 rounded-lg transition"
              >
                <i data-lucide="eye" class="w-3.5 h-3.5 mr-1.5"></i> Detail
              </button>

              <div class="flex items-center space-x-1.5">
                ${hasSourceURL ? `
                  <a
                    href="${escapeHTML(art.source_url)}"
                    target="_blank"
                    rel="noopener noreferrer"
                    title="Buka URL Sumber Asli"
                    class="p-1.5 text-slate-500 hover:text-slate-800 bg-slate-100 hover:bg-slate-200 rounded-lg transition"
                  >
                    <i data-lucide="external-link" class="w-3.5 h-3.5"></i>
                  </a>
                ` : ''}
                <button
                  type="button"
                  onclick="confirmDeleteArticle('${escapeJS(artId)}', '${escapeJS(art.title || '')}')"
                  title="Hapus Artikel"
                  class="p-1.5 text-rose-500 hover:text-rose-700 bg-rose-50 hover:bg-rose-100 rounded-lg transition"
                >
                  <i data-lucide="trash-2" class="w-3.5 h-3.5"></i>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    `;
  }).join('');

  lucide.createIcons();
}

function handleExportCatalogJSON() {
  const qParams = new URLSearchParams();
  if (state.catalog.day) qParams.set('day', state.catalog.day);
  if (state.catalog.source && state.catalog.source !== 'all') qParams.set('source', state.catalog.source);
  if (state.catalog.runId && state.catalog.runId !== 'all') qParams.set('run_id', state.catalog.runId);

  const url = qParams.toString() ? `/api/download?${qParams.toString()}` : '/api/download';
  window.location.href = url;
}

// ==========================================
// History & Scheduler Tab
// ==========================================

function renderSchedulerInfo(st) {
  const badgeText = document.getElementById('scheduler-badge-text');
  const nextRunText = document.getElementById('scheduler-next-run-text');
  const targetPerSourceText = document.getElementById('scheduler-target-text');

  if (st && st.daily_schedule) {
    if (badgeText) badgeText.textContent = `${st.daily_schedule} (Aktif)`;
  }
  if (st && st.next_run_time && nextRunText) {
    nextRunText.textContent = `Next Run: ${formatScrapedAt(st.next_run_time)}`;
  }
  if (st && typeof st.articles_per_source === 'number' && targetPerSourceText) {
    targetPerSourceText.textContent = `${st.articles_per_source} artikel/sumber`;
  }

  if (st && typeof st.daily_at_hour === 'number' && typeof st.daily_at_minute === 'number') {
    state.currentSchedulerHour = st.daily_at_hour;
    state.currentSchedulerMinute = st.daily_at_minute;
    const timeInput = document.getElementById('scheduler-time-input');
    if (timeInput) {
      const h = String(state.currentSchedulerHour).padStart(2, '0');
      const m = String(state.currentSchedulerMinute).padStart(2, '0');
      timeInput.value = `${h}:${m}`;
    }
  }
}

function handleHistoryDaySelectChange(val) {
  state.history.selectedDay = val || '';
  renderRunsTimeline();
}

function handleExportHistoryByDay() {
  const dayVal = state.history.selectedDay || document.getElementById('export-day-select')?.value;
  if (!dayVal) {
    alert('Silakan pilih tanggal terlebih dahulu dari dropdown untuk export.');
    return;
  }
  window.location.href = `/api/download?day=${encodeURIComponent(dayVal)}`;
}

function renderRunsTimeline() {
  const container = document.getElementById('runs-timeline-container');
  if (!container) return;

  const list = state.allRunsList;
  const filteredRuns = state.history.selectedDay
    ? list.filter(r => getRunLocalDate(r.started_at) === state.history.selectedDay)
    : list;

  if (!filteredRuns || filteredRuns.length === 0) {
    const emptyMsg = state.history.selectedDay
      ? `Tidak ada riwayat crawling run pada tanggal ${escapeHTML(state.history.selectedDay)}.`
      : 'Belum ada riwayat Crawling Run yang tercatat.';
    container.innerHTML = `
      <div class="p-8 text-center bg-slate-50 rounded-2xl border border-dashed border-slate-200 text-xs text-slate-500 space-y-2">
        <i data-lucide="history" class="w-8 h-8 mx-auto text-slate-400"></i>
        <p class="font-medium">${emptyMsg}</p>
      </div>
    `;
    lucide.createIcons();
    return;
  }

  container.innerHTML = filteredRuns.map(r => {
    const startedText = formatScrapedAt(r.started_at);
    const finishedText = r.finished_at ? formatScrapedAt(r.finished_at) : 'Masih berjalan...';
    const dur = (r.duration > 0 ? r.duration : (r.duration_sec > 0 ? r.duration_sec : 0));
    const durText = dur > 0 ? `${dur.toFixed(1)}s` : '-';

    let statusBadge = 'bg-slate-100 text-slate-700';
    if (r.status === 'COMPLETED' || r.status === 'SUCCESS') statusBadge = 'bg-emerald-100 text-emerald-800 border-emerald-200';
    else if (r.status === 'PARTIAL_SUCCESS' || r.status === 'PARTIAL') statusBadge = 'bg-amber-100 text-amber-800 border-amber-200';
    else if (r.status === 'RUNNING') statusBadge = 'bg-blue-100 text-blue-800 border-blue-200 animate-pulse';
    else if (r.status === 'FAILED') statusBadge = 'bg-rose-100 text-rose-800 border-rose-200';

    let triggerBadge = r.trigger === 'cron' 
      ? '<span class="px-2 py-0.5 text-[10px] font-semibold bg-purple-50 text-purple-700 border border-purple-200 rounded-md">CRON</span>' 
      : '<span class="px-2 py-0.5 text-[10px] font-semibold bg-slate-100 text-slate-600 rounded-md">Manual</span>';

    const srcName = r.trusted_source || r.source || 'Semua Sumber';
    const totalSuccess = (typeof r.total_success === 'number' ? r.total_success : (r.saved_articles || 0));
    const totalNew = (typeof r.total_new === 'number' ? r.total_new : (r.saved_articles || 0));
    const totalDup = (typeof r.total_duplicate === 'number' ? r.total_duplicate : (r.duplicate_articles || 0));

    let sourceStatsHTML = '';
    if (r.source_stats && Object.keys(r.source_stats).length > 0) {
      const badges = Object.entries(r.source_stats).map(([sName, st]) => {
        const isOk = st.status === 'SUCCESS' || st.success > 0;
        const badgeColor = isOk ? 'bg-slate-50 text-slate-700 border-slate-200' : 'bg-rose-50 text-rose-700 border-rose-200';
        return `
          <span class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-mono border ${badgeColor}">
            <strong class="mr-1">${escapeHTML(sName)}:</strong> ${st.success || 0} ok, ${st.failed || 0} fail (${st.new || 0} new)
          </span>
        `;
      }).join('');
      sourceStatsHTML = `<div class="flex items-center space-x-2 flex-wrap gap-y-1 pt-1">${badges}</div>`;
    }

    let errorHTML = '';
    if (r.error_message) {
      errorHTML = `
        <div class="mt-1.5 text-xs text-rose-600 font-mono flex items-center">
          <i data-lucide="alert-circle" class="w-3.5 h-3.5 mr-1 text-rose-500 flex-shrink-0"></i>
          <span>${escapeHTML(r.error_message)}</span>
        </div>
      `;
    }

    return `
      <div class="p-5 rounded-2xl border border-slate-200 bg-white hover:border-slate-300 transition shadow-sm flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div class="space-y-2 flex-1">
          <div class="flex items-center space-x-2 flex-wrap gap-y-1">
            <span class="font-bold text-sm text-slate-900">${escapeHTML(r.display_name)}</span>
            <span class="font-mono text-xs text-slate-500 bg-slate-100 px-2 py-0.5 rounded border border-slate-200">${escapeHTML(r.id)}</span>
            <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[10px] font-bold border ${statusBadge}">${escapeHTML(r.status)}</span>
            <span class="px-2 py-0.5 text-[10px] font-semibold bg-teal-50 text-teal-700 border border-teal-200 rounded-md">${escapeHTML(srcName)}</span>
            ${triggerBadge}
          </div>
          <div class="flex items-center space-x-4 text-xs text-slate-500 font-mono flex-wrap gap-y-1">
            <span>Started: <strong class="text-slate-700">${startedText}</strong></span>
            <span>•</span>
            <span>Finished: <strong class="text-slate-700">${finishedText}</strong></span>
            <span>•</span>
            <span>Duration: <strong class="text-slate-700">${durText}</strong></span>
          </div>
          ${sourceStatsHTML}
          ${errorHTML}
        </div>

        <div class="flex items-center space-x-2 justify-between md:justify-end border-t md:border-t-0 pt-3 md:pt-0 border-slate-100 flex-wrap gap-y-2">
          <div class="text-right text-xs mr-2">
            <div class="font-bold text-slate-800">${totalSuccess} Articles</div>
            <div class="text-[11px] text-slate-400">${totalNew} new, ${totalDup} dup</div>
          </div>
          
          <a
            href="/api/download?run_id=${encodeURIComponent(r.id)}"
            download="articles_${escapeHTML(r.display_name).replace(/ /g, '_')}.json"
            class="inline-flex items-center px-3 py-1.5 text-xs font-semibold text-slate-700 bg-white hover:bg-slate-50 border border-slate-300 rounded-lg shadow-xs transition"
            title="Download JSON artikel run ini"
          >
            <i data-lucide="download" class="w-3.5 h-3.5 mr-1 text-slate-500"></i> Export JSON
          </a>

          <button
            type="button"
            onclick="viewRunInCatalog('${escapeJS(r.id)}', '${escapeJS(r.display_name)}')"
            class="inline-flex items-center px-3 py-1.5 text-xs font-semibold text-emerald-700 bg-emerald-50 hover:bg-emerald-100 border border-emerald-200 rounded-lg transition"
          >
            <i data-lucide="newspaper" class="w-3.5 h-3.5 mr-1"></i> Lihat Artikel
          </button>

          <button
            type="button"
            id="btn-del-run-${escapeHTML(r.id)}"
            onclick="confirmDeleteRun('${escapeJS(r.id)}', '${escapeJS(r.display_name)}')"
            class="inline-flex items-center px-2.5 py-1.5 text-xs font-semibold text-rose-700 bg-rose-50 hover:bg-rose-100 border border-rose-200 rounded-lg transition"
            title="Hapus Run ini dan artikel terkaitnya"
          >
            <i data-lucide="trash-2" class="w-3.5 h-3.5 mr-1 text-rose-600"></i> Delete
          </button>
        </div>
      </div>
    `;
  }).join('');

  lucide.createIcons();
}

function viewRunInCatalog(runId, runDisplayName) {
  switchTab('articles', { runId: runId || runDisplayName });
}

// ==========================================
// Trusted Sources Tab
// ==========================================

function updateSourceDropdowns(sources) {
  const crawlSelect = document.getElementById('source-select');
  const catalogSelect = document.getElementById('catalog-source-filter');

  let crawlOptionsHTML = `<option value="all">Semua Sumber Aktif (${sources.length} URL Terdaftar)</option>`;
  let catalogOptionsHTML = `<option value="all">Semua Sumber</option>`;

  sources.forEach(s => {
    const safeURL = escapeHTML(s.url);
    const name = escapeHTML(s.name || s.hostname);
    crawlOptionsHTML += `<option value="${safeURL}">${name} (${safeURL})</option>`;
    catalogOptionsHTML += `<option value="${safeURL}">${name}</option>`;
  });

  if (crawlSelect) {
    const prevVal = crawlSelect.value;
    crawlSelect.innerHTML = crawlOptionsHTML;
    if (prevVal && crawlSelect.querySelector(`option[value="${prevVal}"]`)) {
      crawlSelect.value = prevVal;
    }
  }

  if (catalogSelect) {
    const prevVal = catalogSelect.value;
    catalogSelect.innerHTML = catalogOptionsHTML;
    if (prevVal && catalogSelect.querySelector(`option[value="${prevVal}"]`)) {
      catalogSelect.value = prevVal;
    }
  }
}

function toggleAddSourceForm() {
  const container = document.getElementById('add-source-container');
  if (!container) return;
  container.classList.toggle('hidden');
  if (!container.classList.contains('hidden')) {
    document.getElementById('new-source-url')?.focus();
  }
}

async function handleAddSource(event) {
  if (event) event.preventDefault();
  const input = document.getElementById('new-source-url');
  const rawURL = input?.value?.trim() || '';
  const errorBanner = document.getElementById('source-error-banner');
  const errorText = document.getElementById('source-error-text');

  if (errorBanner) errorBanner.classList.add('hidden');

  if (!rawURL.startsWith('http://') && !rawURL.startsWith('https://')) {
    if (errorText) errorText.textContent = 'URL tidak valid. URL harus diawali dengan http:// atau https:// (contoh: https://www.halodoc.com/artikel)';
    if (errorBanner) errorBanner.classList.remove('hidden');
    return;
  }

  try {
    const { ok, data } = await safeFetchJSON('/api/sources', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: rawURL })
    });

    if (!ok) {
      if (errorText) errorText.textContent = data.error || 'Gagal menambahkan sumber.';
      if (errorBanner) errorBanner.classList.remove('hidden');
      return;
    }

    if (input) input.value = '';
    toggleAddSourceForm();
    showToast(`Sumber terpercaya berhasil ditambahkan: ${rawURL}`, 'success');
    await loadSources();
  } catch (err) {
    if (errorText) errorText.textContent = err.message || 'Koneksi ke server gagal.';
    if (errorBanner) errorBanner.classList.remove('hidden');
  }
}

function handleDeleteSource(urlToDelete) {
  confirmDeleteSource(urlToDelete);
}

function confirmDeleteSource(urlToDelete) {
  state.sourcePendingDelete = urlToDelete;
  const urlSpan = document.getElementById('delete-confirm-source-url');
  if (urlSpan) urlSpan.textContent = urlToDelete;
  const modal = document.getElementById('delete-source-confirm-modal');
  if (modal) modal.classList.remove('hidden');
  lucide.createIcons();
}

function closeDeleteSourceConfirmModal() {
  const modal = document.getElementById('delete-source-confirm-modal');
  if (modal) modal.classList.add('hidden');
  state.sourcePendingDelete = null;
}

async function executeDeleteSource() {
  if (!state.sourcePendingDelete) return;

  const btn = document.getElementById('btn-confirm-delete-source');
  const originalHTML = btn?.innerHTML || '';
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menghapus...';
    lucide.createIcons();
  }

  const urlToDelete = state.sourcePendingDelete;

  try {
    const { ok, data } = await safeFetchJSON(`/api/sources?url=${encodeURIComponent(urlToDelete)}`, {
      method: 'DELETE'
    });
    if (!ok) {
      showToast(data.error || 'Gagal menghapus sumber.', 'error');
      closeDeleteSourceConfirmModal();
      return;
    }
    closeDeleteSourceConfirmModal();
    showToast('Sumber terpercaya berhasil dihapus.', 'info');
    await loadSources();
  } catch (err) {
    showToast(err.message || 'Gagal menghubungi server.', 'error');
    closeDeleteSourceConfirmModal();
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = originalHTML;
      lucide.createIcons();
    }
  }
}

function renderSourcesList(sources) {
  const tbody = document.getElementById('sources-table-body');
  const countBadge = document.getElementById('sources-count-badge');
  const emptyState = document.getElementById('sources-empty-state');

  if (countBadge) countBadge.textContent = `${sources.length} Sumber Terdaftar`;

  if (!tbody) return;

  if (!sources || sources.length === 0) {
    tbody.innerHTML = '';
    if (emptyState) emptyState.classList.remove('hidden');
    return;
  }

  if (emptyState) emptyState.classList.add('hidden');

  tbody.innerHTML = sources.map(s => {
    const safeURL = escapeHTML(s.url);
    const name = escapeHTML(s.name || s.hostname || 'Trusted Source');
    const count = state.allArticles.filter(a => matchesSource(a, s.name || s.hostname, s.url)).length;

    return `
      <tr class="hover:bg-slate-50 transition">
        <td class="py-3.5 px-4 font-semibold text-slate-800">
          <div class="flex items-center space-x-2">
            <span class="w-2.5 h-2.5 rounded-full bg-emerald-500 flex-shrink-0"></span>
            <span class="font-bold text-sm text-slate-900">${name}</span>
          </div>
        </td>
        <td class="py-3.5 px-4 font-mono text-xs text-slate-600 break-all">
          <a href="${safeURL}" target="_blank" rel="noopener noreferrer" class="hover:text-emerald-600 hover:underline inline-flex items-center text-slate-700">
            ${safeURL}
            <i data-lucide="external-link" class="w-3.5 h-3.5 ml-1.5 text-slate-400"></i>
          </a>
        </td>
        <td class="py-3.5 px-4 text-center">
          <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-bold ${count > 0 ? 'bg-emerald-100 text-emerald-800 border border-emerald-200' : 'bg-slate-100 text-slate-600'}">
            ${count} Artikel
          </span>
        </td>
        <td class="py-3.5 px-4 text-center">
          <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-emerald-100 text-emerald-800">
            Active
          </span>
        </td>
        <td class="py-3.5 px-4 text-right">
          <div class="flex items-center justify-end space-x-2">
            <button
              type="button"
              onclick="viewSourceInCatalog('${escapeJS(s.url)}')"
              class="inline-flex items-center px-3 py-1.5 text-xs font-semibold text-white bg-emerald-600 hover:bg-emerald-700 rounded-lg shadow-xs transition"
              title="Buka artikel dari sumber ini di Katalog"
            >
              <i data-lucide="newspaper" class="w-3.5 h-3.5 mr-1.5"></i>
              Lihat Artikel
            </button>
            <button
              type="button"
              onclick="handleDeleteSource('${escapeJS(s.url)}')"
              class="inline-flex items-center px-2.5 py-1.5 text-xs font-semibold text-rose-700 bg-rose-50 hover:bg-rose-100 border border-rose-200 rounded-lg transition"
              title="Hapus URL sumber ini dari daftar aktif"
            >
              <i data-lucide="trash-2" class="w-3.5 h-3.5 mr-1 text-rose-500"></i>
              Delete
            </button>
          </div>
        </td>
      </tr>
    `;
  }).join('');

  lucide.createIcons();
}

function viewSourceInCatalog(sourceUrl) {
  switchTab('articles', { source: sourceUrl });
}

// ==========================================
// Modals: Article Detail, Scheduler, Deletions
// ==========================================

function setupModalListeners() {
  const detailModal = document.getElementById('article-detail-modal');
  if (detailModal) {
    detailModal.addEventListener('click', (e) => {
      if (e.target === detailModal) closeDetailModal();
    });
  }
  const delModal = document.getElementById('delete-confirm-modal');
  if (delModal) {
    delModal.addEventListener('click', (e) => {
      if (e.target === delModal) closeDeleteConfirmModal();
    });
  }
  const delRunModal = document.getElementById('delete-run-confirm-modal');
  if (delRunModal) {
    delRunModal.addEventListener('click', (e) => {
      if (e.target === delRunModal) closeDeleteRunConfirmModal();
    });
  }
  const delSourceModal = document.getElementById('delete-source-confirm-modal');
  if (delSourceModal) {
    delSourceModal.addEventListener('click', (e) => {
      if (e.target === delSourceModal) closeDeleteSourceConfirmModal();
    });
  }
  const editSchedModal = document.getElementById('edit-schedule-modal');
  if (editSchedModal) {
    editSchedModal.addEventListener('click', (e) => {
      if (e.target === editSchedModal) closeEditScheduleModal();
    });
  }
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      closeDetailModal();
      closeDeleteConfirmModal();
      closeDeleteRunConfirmModal();
      closeDeleteSourceConfirmModal();
      closeEditScheduleModal();
    }
  });
}

function openDetailModal(articleId) {
  const art = state.allArticles.find(a => getArticleId(a) === articleId);
  if (!art) return;

  state.currentDetailArticle = art;
  const modal = document.getElementById('article-detail-modal');

  document.getElementById('detail-modal-title').textContent = art.title || 'Untitled Article';
  document.getElementById('detail-modal-id').textContent = `ID: ${articleId}`;

  const catEl = document.getElementById('detail-modal-category');
  if (catEl) catEl.textContent = art.category || 'General Health';

  const scrapedAtEl = document.getElementById('detail-modal-scraped-at');
  if (scrapedAtEl) scrapedAtEl.textContent = formatScrapedAt(art.scraped_at);

  const sessionEl = document.getElementById('detail-modal-session');
  if (sessionEl) sessionEl.textContent = art.crawl_session || 'Crawl #1';

  const sourceLink = document.getElementById('detail-modal-source-url');
  const btnSource = document.getElementById('detail-modal-btn-source');
  if (art.source_url && art.source_url.trim() !== '') {
    if (sourceLink) {
      sourceLink.textContent = art.source_url;
      sourceLink.href = art.source_url;
      sourceLink.classList.remove('hidden');
    }
    if (btnSource) {
      btnSource.href = art.source_url;
      btnSource.classList.remove('hidden');
    }
  } else {
    if (sourceLink) {
      sourceLink.textContent = 'Tidak tersedia';
      sourceLink.removeAttribute('href');
    }
    if (btnSource) btnSource.classList.add('hidden');
  }

  // Hero Image
  const imgContainer = document.getElementById('detail-modal-image-container');
  const hasImage = art.image && art.image !== '-' && art.image.trim() !== '';
  if (imgContainer) {
    imgContainer.innerHTML = `
      <img
        id="detail-modal-image"
        src="${hasImage ? escapeHTML(art.image) : ''}"
        alt="${escapeHTML(art.title || '')}"
        class="w-full h-full object-cover ${hasImage ? '' : 'hidden'}"
        onerror="handleDetailImageError(this)"
      />
      <div class="absolute inset-0 bg-gradient-to-t from-black/85 via-black/35 to-transparent"></div>
      <button
        onclick="closeDetailModal()"
        aria-label="Tutup detail artikel"
        class="absolute top-4 right-4 w-9 h-9 rounded-full bg-black/50 hover:bg-black/80 text-white flex items-center justify-center backdrop-blur-sm transition z-10"
      >
        <i data-lucide="x" class="w-5 h-5"></i>
      </button>
      <div class="absolute bottom-4 left-6 right-6 flex items-center justify-between text-white flex-wrap gap-2">
        <span id="detail-modal-category" class="px-3 py-1 rounded-full text-xs font-semibold bg-emerald-600/90 backdrop-blur-sm shadow">${escapeHTML(art.category || 'General Health')}</span>
        <span id="detail-modal-id" class="font-mono text-xs bg-white/20 backdrop-blur-sm px-2.5 py-1 rounded-md text-slate-200">ID: ${escapeHTML(articleId)}</span>
      </div>
    `;
    if (!hasImage) {
      const placeholder = document.createElement('div');
      placeholder.className = 'w-full h-full flex flex-col items-center justify-center bg-slate-800 text-slate-400 p-4 text-center';
      placeholder.innerHTML = '<i data-lucide="image-off" class="w-8 h-8 mb-2 text-slate-500"></i><span class="font-mono text-xs text-slate-400 font-semibold">Image: -</span>';
      imgContainer.insertBefore(placeholder, imgContainer.firstChild);
    }
  }

  // Full Content Paragraphs
  const contentEl = document.getElementById('detail-modal-content');
  if (contentEl) {
    contentEl.innerHTML = '';
    let paragraphs = [];
    if (Array.isArray(art.description)) {
      paragraphs = art.description;
    } else if (typeof art.description === 'string') {
      paragraphs = art.description.split('\n\n');
    }

    if (paragraphs.length > 0) {
      paragraphs.forEach(p => {
        const t = p.trim();
        if (t) {
          const pTag = document.createElement('p');
          pTag.className = 'text-sm text-slate-700 leading-relaxed mb-3';
          pTag.textContent = t;
          contentEl.appendChild(pTag);
        }
      });
    } else {
      contentEl.innerHTML = '<p class="text-sm text-slate-400 italic">Tidak ada konten teks artikel tersedia.</p>';
    }
  }

  if (modal) modal.classList.remove('hidden');
  lucide.createIcons();
}

function closeDetailModal() {
  const modal = document.getElementById('article-detail-modal');
  if (modal) modal.classList.add('hidden');
  state.currentDetailArticle = null;
}

function promptDeleteCurrentDetailArticle() {
  if (state.currentDetailArticle) {
    confirmDeleteArticle(getArticleId(state.currentDetailArticle), state.currentDetailArticle.title || 'Untitled Article');
  }
}

function handleDetailImageError(imgEl) {
  if (!imgEl) return;
  imgEl.onerror = null;
  imgEl.style.display = 'none';
  const container = document.getElementById('detail-modal-image-container');
  if (container) {
    const placeholder = document.createElement('div');
    placeholder.className = 'w-full h-full flex flex-col items-center justify-center bg-slate-800 text-slate-400 p-4 text-center';
    placeholder.innerHTML = '<i data-lucide="image-off" class="w-8 h-8 mb-2 text-slate-500"></i><span class="font-mono text-xs text-slate-400 font-semibold">Image: -</span>';
    container.insertBefore(placeholder, container.firstChild);
    lucide.createIcons();
  }
}

function confirmDeleteArticle(articleId, articleTitle) {
  state.articlePendingDelete = { id: articleId, title: articleTitle };
  const titleSpan = document.getElementById('delete-confirm-article-title');
  if (titleSpan) titleSpan.textContent = `"${articleTitle}"`;
  const modal = document.getElementById('delete-confirm-modal');
  if (modal) modal.classList.remove('hidden');
  lucide.createIcons();
}

function closeDeleteConfirmModal() {
  const modal = document.getElementById('delete-confirm-modal');
  if (modal) modal.classList.add('hidden');
  state.articlePendingDelete = null;
}

async function executeDeleteArticle() {
  if (!state.articlePendingDelete) return;

  const btn = document.getElementById('btn-confirm-delete');
  const originalHTML = btn?.innerHTML || '';
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menghapus...';
    lucide.createIcons();
  }

  const targetID = state.articlePendingDelete.id;
  const targetTitle = state.articlePendingDelete.title;

  try {
    const { ok, data } = await safeFetchJSON('/api/articles/' + encodeURIComponent(targetID), {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' }
    });

    if (!ok) {
      throw new Error(data.error || 'Server menolak penghapusan');
    }

    state.allArticles = state.allArticles.filter(a => getArticleId(a) !== targetID);

    if (state.currentDetailArticle && getArticleId(state.currentDetailArticle) === targetID) {
      closeDetailModal();
    }

    closeDeleteConfirmModal();
    applyCatalogFilters();
    renderSourcesList(state.activeSourcesList);
    showToast(`Artikel "${targetTitle}" berhasil dihapus.`, 'success');
  } catch (err) {
    showToast(`Gagal menghapus artikel: ${err.message || 'Error'}`, 'error');
    closeDeleteConfirmModal();
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = originalHTML;
      lucide.createIcons();
    }
  }
}

function confirmDeleteRun(runId, runDisplayName) {
  state.runPendingDelete = { id: runId, displayName: runDisplayName };
  const nameSpan = document.getElementById('delete-confirm-run-name');
  const idSpan = document.getElementById('delete-confirm-run-id');
  if (nameSpan) nameSpan.textContent = runDisplayName || runId;
  if (idSpan) idSpan.textContent = runId;
  const modal = document.getElementById('delete-run-confirm-modal');
  if (modal) modal.classList.remove('hidden');
  lucide.createIcons();
}

function closeDeleteRunConfirmModal() {
  const modal = document.getElementById('delete-run-confirm-modal');
  if (modal) modal.classList.add('hidden');
  state.runPendingDelete = null;
}

async function executeDeleteRun() {
  if (!state.runPendingDelete) return;

  const btn = document.getElementById('btn-confirm-delete-run');
  const originalHTML = btn?.innerHTML || '';
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menghapus...';
    lucide.createIcons();
  }

  const targetID = state.runPendingDelete.id;
  const targetName = state.runPendingDelete.displayName;

  try {
    const { ok, data } = await safeFetchJSON('/api/runs/' + encodeURIComponent(targetID), {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' }
    });

    if (!ok) {
      throw new Error(data.error || 'Gagal menghapus run.');
    }

    closeDeleteRunConfirmModal();
    showToast(`Run "${targetName}" berhasil dihapus.`, 'success');

    if (state.catalog.runId === targetID || state.catalog.runId === targetName) {
      state.catalog.runId = 'all';
    }

    await Promise.all([
      loadRunsHistory(),
      loadTodayRun(),
      loadArticles()
    ]);
  } catch (err) {
    showToast(`Gagal menghapus run: ${err.message || 'Error'}`, 'error');
    closeDeleteRunConfirmModal();
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = originalHTML;
      lucide.createIcons();
    }
  }
}

function updateCronPreview(timeStr) {
  const previewEl = document.getElementById('cron-preview-time');
  if (previewEl && timeStr) {
    const cleanTime = timeStr.replace('.', ':').trim();
    previewEl.textContent = `${cleanTime} WIB`;
  }
}

function setCronTimePreset(timeStr) {
  const cronTimeInput = document.getElementById('setting-cron-time');
  if (cronTimeInput) {
    cronTimeInput.value = timeStr;
    const parts = timeStr.replace('.', ':').split(':');
    if (parts.length === 2) {
      const hEl = document.getElementById('setting-cron-hour');
      const mEl = document.getElementById('setting-cron-minute');
      if (hEl) hEl.value = parseInt(parts[0], 10);
      if (mEl) mEl.value = parseInt(parts[1], 10);
    }
    updateCronPreview(timeStr);
  }
}

function setModalTimePreset(timeStr) {
  const timeInput = document.getElementById('scheduler-time-input');
  if (timeInput) {
    timeInput.value = timeStr;
    timeInput.focus();
  }
}

function openEditScheduleModal() {
  const modal = document.getElementById('edit-schedule-modal');
  const timeInput = document.getElementById('scheduler-time-input');
  const errBox = document.getElementById('scheduler-edit-error');
  if (errBox) {
    errBox.textContent = '';
    errBox.classList.add('hidden');
  }
  if (timeInput) {
    const h = String(state.currentSchedulerHour).padStart(2, '0');
    const m = String(state.currentSchedulerMinute).padStart(2, '0');
    timeInput.value = `${h}:${m}`;
  }
  if (modal) {
    modal.classList.remove('hidden');
    if (timeInput) timeInput.focus();
  }
  lucide.createIcons();
}

function closeEditScheduleModal() {
  const modal = document.getElementById('edit-schedule-modal');
  if (modal) modal.classList.add('hidden');
}

async function saveScheduleConfig(event) {
  if (event) event.preventDefault();
  const timeInput = document.getElementById('scheduler-time-input');
  const errBox = document.getElementById('scheduler-edit-error');
  const btn = document.getElementById('btn-save-schedule');
  if (!timeInput) return;

  let timeVal = timeInput.value.trim().replace('.', ':');
  if (!timeVal || !timeVal.includes(':')) {
    if (errBox) {
      errBox.textContent = 'Format waktu harus valid (HH:mm). Contoh: 09:00 atau 09.00';
      errBox.classList.remove('hidden');
    }
    return;
  }

  // Normalize into HH:mm
  const parts = timeVal.split(':');
  if (parts.length === 2) {
    const h = String(parseInt(parts[0], 10) || 0).padStart(2, '0');
    const m = String(parseInt(parts[1], 10) || 0).padStart(2, '0');
    timeVal = `${h}:${m}`;
  }

  const originalHTML = btn?.innerHTML || '';
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menyimpan...';
    lucide.createIcons();
  }

  try {
    const { ok, data } = await safeFetchJSON('/api/scheduler/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ time: timeVal })
    });

    if (!ok) {
      throw new Error(data.error || 'Gagal menyimpan waktu scheduler');
    }

    closeEditScheduleModal();
    showToast(data.message || `Waktu Daily Scheduler berhasil diubah ke ${timeVal} WIB!`, 'success');
    await loadSchedulerStatus();
  } catch (err) {
    if (errBox) {
      errBox.textContent = err.message || 'Gagal menyimpan waktu scheduler';
      errBox.classList.remove('hidden');
    } else {
      showToast(`Error: ${err.message}`, 'error');
    }
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = originalHTML;
      lucide.createIcons();
    }
  }
}

async function triggerScheduledCrawlNow() {
  const btn = document.getElementById('btn-trigger-cron');
  if (btn) {
    btn.disabled = true;
    btn.textContent = 'Triggering...';
  }

  try {
    const { ok, data } = await safeFetchJSON('/api/scheduler/trigger', { method: 'POST' });
    if (!ok) {
      alert(data.message || data.error || 'Scheduler run dilewati (mungkin job sedang berjalan).');
    } else {
      showToast('CRON scheduler run berhasil dipicu!', 'success');
      await Promise.all([
        fetchStatus(),
        loadTodayRun(),
        loadRunsHistory()
      ]);
    }
  } catch (err) {
    alert('Gagal memicu scheduler: ' + err.message);
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = 'Run Now';
    }
  }
}

// ==========================================
// Toast & Utility Helpers
// ==========================================

function showToast(message, type = 'success') {
  const container = document.getElementById('toast-container');
  if (!container) return;

  const toast = document.createElement('div');
  const isSuccess = type === 'success';
  const isError = type === 'error';

  let bgClass = 'bg-slate-900 text-white border-slate-800';
  let iconName = 'info';
  let iconColor = 'text-blue-400';

  if (isSuccess) {
    bgClass = 'bg-slate-900 text-white border-slate-800';
    iconName = 'check-circle';
    iconColor = 'text-emerald-400';
  } else if (isError) {
    bgClass = 'bg-rose-600 text-white border-rose-700';
    iconName = 'alert-circle';
    iconColor = 'text-white';
  }

  toast.className = `pointer-events-auto flex items-center px-4 py-3 rounded-xl shadow-xl text-xs font-medium transition duration-300 transform translate-y-2 opacity-0 max-w-sm border ${bgClass}`;
  toast.innerHTML = `
    <i data-lucide="${iconName}" class="w-4 h-4 mr-2 flex-shrink-0 ${iconColor}"></i>
    <span class="truncate">${escapeHTML(message)}</span>
  `;
  container.appendChild(toast);
  lucide.createIcons();

  setTimeout(() => {
    toast.classList.remove('translate-y-2', 'opacity-0');
  }, 10);

  setTimeout(() => {
    toast.classList.add('opacity-0', 'translate-y-2');
    setTimeout(() => toast.remove(), 300);
  }, 3500);
}

function showError(msg) {
  const banner = document.getElementById('error-banner');
  const text = document.getElementById('error-text');
  if (text) text.textContent = msg;
  if (banner) banner.classList.remove('hidden');
}

function formatScrapedAt(isoStr) {
  if (!isoStr || typeof isoStr !== 'string' || isoStr.trim() === '') {
    return 'Not available';
  }
  try {
    const d = new Date(isoStr);
    if (isNaN(d.getTime())) return 'Not available';
    const options = {
      timeZone: 'Asia/Jakarta',
      year: 'numeric',
      month: 'long',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false
    };
    const formatted = new Intl.DateTimeFormat('id-ID', options).format(d);
    return `${formatted.replace(/\./g, ':')} WIB`;
  } catch (e) {
    return 'Not available';
  }
}

function getRunLocalDate(startedAtStr) {
  if (!startedAtStr) return '';
  try {
    const d = new Date(startedAtStr);
    if (isNaN(d.getTime())) return '';
    const options = { timeZone: 'Asia/Jakarta', year: 'numeric', month: '2-digit', day: '2-digit' };
    const parts = new Intl.DateTimeFormat('en-CA', options).formatToParts(d);
    const y = parts.find(p => p.type === 'year')?.value;
    const m = parts.find(p => p.type === 'month')?.value;
    const day = parts.find(p => p.type === 'day')?.value;
    if (y && m && day) return `${y}-${m}-${day}`;
    return startedAtStr.slice(0, 10);
  } catch (e) {
    return startedAtStr.slice(0, 10);
  }
}

function matchesSource(article, sourceName, sourceUrl) {
  if (!article) return false;
  const artSource = (article.source_url || '').toLowerCase();
  const artCrawlSource = (article.source || '').toLowerCase();
  const name = (sourceName || '').toLowerCase().trim();
  const sUrl = (sourceUrl || '').toLowerCase().trim();

  try {
    if (sUrl) {
      const urlObj = new URL(sUrl.startsWith('http') ? sUrl : 'https://' + sUrl);
      const targetHost = urlObj.hostname.replace(/^www\./, '');
      if (artSource.includes(targetHost)) return true;
    }
  } catch (e) {}

  if (name && name !== 'trusted source' && name !== 'all' && name !== 'semua sumber') {
    if (artSource.includes(name) || artCrawlSource.includes(name)) return true;
  }
  return false;
}

function getArticleId(art) {
  if (art && art.id && String(art.id).trim() !== '') return String(art.id).trim();
  const str = ((art && art.title) || '') + '|' + ((art && art.source_url) || '');
  let hash = 0;
  for (let i = 0; i < str.length; i++) {
    hash = ((hash << 5) - hash) + str.charCodeAt(i);
    hash |= 0;
  }
  return 'art_' + Math.abs(hash).toString(16).padStart(8, '0');
}

function sortArticlesClient(list, order) {
  const sorted = [...list];
  if (order === 'oldest') {
    sorted.sort((a, b) => {
      if (!a.scraped_at && !b.scraped_at) return (a.title || '').localeCompare(b.title || '');
      if (!a.scraped_at) return 1;
      if (!b.scraped_at) return -1;
      return new Date(a.scraped_at) - new Date(b.scraped_at);
    });
  } else {
    sorted.sort((a, b) => {
      if (!a.scraped_at && !b.scraped_at) return (a.title || '').localeCompare(b.title || '');
      if (!a.scraped_at) return 1;
      if (!b.scraped_at) return -1;
      return new Date(b.scraped_at) - new Date(a.scraped_at);
    });
  }
  return sorted;
}

function escapeHTML(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#039;');
}

function escapeJS(str) {
  return String(str || '')
    .replace(/\\/g, '\\\\')
    .replace(/'/g, "\\'")
    .replace(/"/g, '\\"');
}

// ==========================================
// System Settings & Dynamic Configuration
// ==========================================

async function loadSystemSettings() {
  try {
    const { ok, data } = await safeFetchJSON('/api/config');
    if (!ok || !data) return;
    populateSystemSettingsUI(data);
  } catch (err) {
    console.warn('Failed to load system settings:', err);
  }
}

function populateSystemSettingsUI(cfg) {
  if (!cfg) return;

  // AI & Paraphrase
  const enabledToggle = document.getElementById('setting-paraphrase-enabled');
  const enabledLabel = document.getElementById('label-paraphrase-enabled');
  if (enabledToggle) {
    enabledToggle.checked = Boolean(cfg.paraphrase_enabled);
    if (enabledLabel) {
      enabledLabel.textContent = cfg.paraphrase_enabled ? 'Aktif' : 'Nonaktif';
      enabledLabel.className = cfg.paraphrase_enabled ? 'ml-2 text-xs font-bold text-emerald-700' : 'ml-2 text-xs font-bold text-slate-500';
    }
  }




  // Crawler Engine
  const workersInput = document.getElementById('setting-crawler-workers');
  if (workersInput) workersInput.value = cfg.crawler_workers || 3;

  const limitInput = document.getElementById('setting-crawler-limit');
  if (limitInput) limitInput.value = cfg.crawler_default_limit || 20;

  const dashboardLimitInput = document.getElementById('limit-input');
  if (dashboardLimitInput && cfg.crawler_default_limit) {
    dashboardLimitInput.value = cfg.crawler_default_limit;
  }

  const crawlTimeoutInput = document.getElementById('setting-crawler-timeout');
  if (crawlTimeoutInput) {
    const timeoutSec = (typeof cfg.crawler_timeout_seconds === 'number') ? cfg.crawler_timeout_seconds : 0;
    crawlTimeoutInput.value = timeoutSec;
  }

  const dedupInput = document.getElementById('setting-dedup-threshold');
  if (dedupInput) dedupInput.value = cfg.dedup_similarity_threshold || 0.85;

  // Daily Scheduler Defaults
  const cronArticlesInput = document.getElementById('setting-cron-articles');
  if (cronArticlesInput) cronArticlesInput.value = cfg.cron_articles_per_source || 100;

  const hour = typeof cfg.cron_daily_hour === 'number' ? cfg.cron_daily_hour : 2;
  const minute = typeof cfg.cron_daily_minute === 'number' ? cfg.cron_daily_minute : 30;
  const timeStr = `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;

  const cronTimeInput = document.getElementById('setting-cron-time');
  if (cronTimeInput) cronTimeInput.value = timeStr;
  updateCronPreview(timeStr);

  const cronHourInput = document.getElementById('setting-cron-hour');
  if (cronHourInput) cronHourInput.value = hour;

  const cronMinuteInput = document.getElementById('setting-cron-minute');
  if (cronMinuteInput) cronMinuteInput.value = minute;

  // Directory & Server
  const outputDirInput = document.getElementById('setting-output-dir');
  if (outputDirInput) outputDirInput.value = cfg.output_dir || 'output';

  const serverPortInput = document.getElementById('setting-server-port');
  if (serverPortInput) serverPortInput.value = cfg.port || 8081;

  const serverHostInput = document.getElementById('setting-server-host');
  if (serverHostInput) serverHostInput.value = cfg.host || '0.0.0.0';
}

async function saveSystemSettings(event) {
  if (event) event.preventDefault();

  const btnTop = document.getElementById('btn-save-settings');
  const btnBottom = document.getElementById('btn-save-settings-bottom');
  const origTop = btnTop ? btnTop.innerHTML : '';
  const origBottom = btnBottom ? btnBottom.innerHTML : '';

  if (btnTop) {
    btnTop.disabled = true;
    btnTop.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menyimpan...';
  }
  if (btnBottom) {
    btnBottom.disabled = true;
    btnBottom.innerHTML = '<i data-lucide="loader-2" class="w-3.5 h-3.5 mr-1.5 animate-spin"></i> Menyimpan...';
  }
  lucide.createIcons();

  const payload = {};

  // Paraphrase
  const enabledEl = document.getElementById('setting-paraphrase-enabled');
  if (enabledEl) payload.paraphrase_enabled = enabledEl.checked;





  payload.paraphrase_test_limit = 0;
  payload.paraphrase_timeout_seconds = 0;

  // Crawler
  const workersEl = document.getElementById('setting-crawler-workers');
  if (workersEl && workersEl.value) payload.crawler_workers = parseInt(workersEl.value, 10);

  const limitEl = document.getElementById('setting-crawler-limit');
  if (limitEl && limitEl.value) payload.crawler_default_limit = parseInt(limitEl.value, 10);

  const crawlTimeoutEl = document.getElementById('setting-crawler-timeout');
  if (crawlTimeoutEl && crawlTimeoutEl.value !== '') payload.crawler_timeout_seconds = parseInt(crawlTimeoutEl.value, 10);

  const dedupEl = document.getElementById('setting-dedup-threshold');
  if (dedupEl && dedupEl.value) payload.dedup_threshold = parseFloat(dedupEl.value);

  // Scheduler
  const cronArticlesEl = document.getElementById('setting-cron-articles');
  if (cronArticlesEl && cronArticlesEl.value) payload.cron_articles_per_source = parseInt(cronArticlesEl.value, 10);

  const cronTimeEl = document.getElementById('setting-cron-time');
  if (cronTimeEl && cronTimeEl.value) {
    const cleanTime = cronTimeEl.value.replace('.', ':').trim();
    payload.cron_daily_time = cleanTime;
    const parts = cleanTime.split(':');
    if (parts.length === 2) {
      const h = parseInt(parts[0], 10);
      const m = parseInt(parts[1], 10);
      if (!isNaN(h) && !isNaN(m)) {
        payload.cron_daily_hour = h;
        payload.cron_daily_minute = m;
      }
    }
  } else {
    const cronHourEl = document.getElementById('setting-cron-hour');
    if (cronHourEl && cronHourEl.value !== '') payload.cron_daily_hour = parseInt(cronHourEl.value, 10);

    const cronMinEl = document.getElementById('setting-cron-minute');
    if (cronMinEl && cronMinEl.value !== '') payload.cron_daily_minute = parseInt(cronMinEl.value, 10);
  }

  // Storage & Server
  const outDirEl = document.getElementById('setting-output-dir');
  if (outDirEl && outDirEl.value.trim() !== '') payload.output_dir = outDirEl.value.trim();

  const portEl = document.getElementById('setting-server-port');
  if (portEl && portEl.value) payload.server_port = parseInt(portEl.value, 10);

  const hostEl = document.getElementById('setting-server-host');
  if (hostEl && hostEl.value.trim() !== '') payload.server_host = hostEl.value.trim();

  try {
    const { ok, data } = await safeFetchJSON('/api/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });

    if (!ok) {
      throw new Error(data.error || 'Gagal menyimpan konfigurasi');
    }

    showToast('Konfigurasi sistem & .env berhasil disimpan dan di-reload secara live!', 'success');
    if (data.config) {
      populateSystemSettingsUI(data.config);
    } else {
      await loadSystemSettings();
    }
    await loadSchedulerStatus();
  } catch (err) {
    showToast(`Error: ${err.message || 'Gagal menyimpan konfigurasi'}`, 'error');
  } finally {
    if (btnTop) {
      btnTop.disabled = false;
      btnTop.innerHTML = origTop;
    }
    if (btnBottom) {
      btnBottom.disabled = false;
      btnBottom.innerHTML = origBottom;
    }
    lucide.createIcons();
  }
}

function togglePasswordVisibility(inputId, btnEl) {
  const input = document.getElementById(inputId);
  if (!input) return;

  if (input.type === 'password') {
    input.type = 'text';
    if (btnEl) {
      btnEl.innerHTML = '<i data-lucide="eye-off" class="w-4 h-4 text-emerald-600"></i>';
    }
  } else {
    input.type = 'password';
    if (btnEl) {
      btnEl.innerHTML = '<i data-lucide="eye" class="w-4 h-4 text-slate-400"></i>';
    }
  }
  lucide.createIcons();
}

// Live Toggle change handler
document.addEventListener('DOMContentLoaded', () => {
  const enabledToggle = document.getElementById('setting-paraphrase-enabled');
  const enabledLabel = document.getElementById('label-paraphrase-enabled');
  if (enabledToggle && enabledLabel) {
    enabledToggle.addEventListener('change', () => {
      enabledLabel.textContent = enabledToggle.checked ? 'Aktif' : 'Nonaktif';
      enabledLabel.className = enabledToggle.checked ? 'ml-2 text-xs font-bold text-emerald-700' : 'ml-2 text-xs font-bold text-slate-500';
    });
  }

  const cronTimeInput = document.getElementById('setting-cron-time');
  if (cronTimeInput) {
    const handleTimeChange = () => {
      let val = cronTimeInput.value.replace('.', ':').trim();
      updateCronPreview(val);
      const parts = val.split(':');
      if (parts.length === 2) {
        const hEl = document.getElementById('setting-cron-hour');
        const mEl = document.getElementById('setting-cron-minute');
        if (hEl) hEl.value = parseInt(parts[0], 10);
        if (mEl) mEl.value = parseInt(parts[1], 10);
      }
    };
    cronTimeInput.addEventListener('input', handleTimeChange);
    cronTimeInput.addEventListener('change', handleTimeChange);
  }
});

