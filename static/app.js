'use strict';

const CATEGORIES = [
  { key: 'overall', label: 'Overall' },
  { key: 'solo', label: 'Solo' },
  { key: 'party', label: 'Party' },
];
const PERIODS = [7, 30, 90];
const PERIOD_LABELS = { 7: '7 days', 30: '30 days', 90: '90 days' };

const $ = (sel) => document.querySelector(sel);

let colors = null;
let progressionChart = null;
let dailyChart = null;
let lastDaily = [];

async function getJSON(url) {
  const res = await fetch(url, { headers: { Accept: 'application/json' } });
  if (!res.ok) throw new Error(url + ': HTTP ' + res.status);
  return res.json();
}

function fmtMMR(v) {
  return (v > 0 ? '+' : '') + String(v);
}

function mmrClass(v) {
  return v > 0 ? 'pos' : v < 0 ? 'neg' : '';
}

function shortDate(unixSec) {
  return new Date(unixSec * 1000).toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', timeZone: 'UTC',
  });
}

function fullDate(unixSec) {
  return new Date(unixSec * 1000).toISOString().slice(0, 16).replace('T', ' ') + ' UTC';
}

function dayLabel(isoDate) {
  return new Date(isoDate + 'T00:00:00Z').toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', timeZone: 'UTC',
  });
}

function renderStatus(data) {
  const dot = $('#status-dot');
  const text = $('#status-text');
  if (data.ready) {
    dot.className = 'dot ok';
    const updated = new Date(data.updated_at);
    text.textContent = 'Updated ' + updated.toLocaleString('en-US', { timeZone: 'UTC' }) +
      ' UTC · auto-refreshes every 5 min';
  } else {
    dot.className = 'dot pending';
    text.textContent = 'Waiting for match data from OpenDota…';
  }
}

function renderStats(stats) {
  const container = $('#cards');
  container.innerHTML = '';
  for (const cat of CATEGORIES) {
    const rows = PERIODS.map((p) => {
      const s = stats[cat.key][String(p)];
      return '<tr>' +
        '<td>' + PERIOD_LABELS[p] + '</td>' +
        '<td>' + s.matches + '</td>' +
        '<td>' + s.wins + '–' + s.losses + '</td>' +
        '<td>' + s.win_rate.toFixed(1) + '%</td>' +
        '<td class="' + mmrClass(s.mmr_change) + '">' + fmtMMR(s.mmr_change) + '</td>' +
        '</tr>';
    }).join('');

    const card = document.createElement('article');
    card.className = 'card';
    card.innerHTML =
      '<h2>' + cat.label + '</h2>' +
      '<table>' +
      '<thead><tr><th>Period</th><th>Matches</th><th>W–L</th><th>Win rate</th><th>Est. MMR</th></tr></thead>' +
      '<tbody>' + rows + '</tbody>' +
      '</table>';
    container.appendChild(card);
  }
}

function initCharts() {
  const css = getComputedStyle(document.documentElement);
  colors = {
    accent: css.getPropertyValue('--accent').trim() || '#4da3ff',
    green: css.getPropertyValue('--green').trim() || '#3fb950',
    red: css.getPropertyValue('--red').trim() || '#f85149',
    muted: css.getPropertyValue('--muted').trim() || '#8fa0b3',
    grid: 'rgba(143, 160, 179, 0.12)',
    zero: 'rgba(143, 160, 179, 0.25)',
  };

  Chart.defaults.color = colors.muted;
  Chart.defaults.borderColor = colors.grid;
  Chart.defaults.font.family = getComputedStyle(document.body).fontFamily;

  progressionChart = new Chart($('#chart-progression'), {
    type: 'line',
    data: {
      datasets: [{
        label: 'Estimated MMR',
        data: [],
        borderColor: colors.accent,
        backgroundColor: 'rgba(77, 163, 255, 0.12)',
        fill: true,
        borderWidth: 2,
        pointRadius: 0,
        pointHitRadius: 6,
        tension: 0,
      }],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      interaction: { mode: 'nearest', axis: 'x', intersect: false },
      scales: {
        x: {
          type: 'linear',
          grid: { color: colors.grid },
          ticks: { maxTicksLimit: 7, callback: (v) => shortDate(v) },
        },
        y: {
          grid: { color: colors.grid },
          title: { display: true, text: 'Estimated MMR' },
        },
      },
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            title: (items) => fullDate(items[0].parsed.x),
            label: (item) => 'MMR ' + fmtMMR(item.parsed.y),
          },
        },
      },
    },
  });

  dailyChart = new Chart($('#chart-daily'), {
    type: 'bar',
    data: {
      labels: [],
      datasets: [
        { label: 'MMR change', data: [], backgroundColor: [], borderRadius: 2 },
        {
          type: 'line',
          label: 'Played, net 0',
          data: [],
          showLine: false,
          pointRadius: 3,
          pointHoverRadius: 4,
          pointBackgroundColor: colors.muted,
          pointBorderColor: 'transparent',
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      scales: {
        x: {
          grid: { display: false },
          ticks: { maxTicksLimit: 10, autoSkip: true },
        },
        y: {
          grid: { color: colors.grid },
          title: { display: true, text: 'MMR change' },
        },
      },
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            label: (item) => {
              const d = lastDaily[item.dataIndex];
              const games = d ? d.games : 0;
              return games + (games === 1 ? ' game' : ' games') + ' · MMR ' + fmtMMR(item.parsed.y);
            },
          },
        },
      },
    },
  });
}

async function loadCharts() {
  const period = $('#filter-period').value;
  const cat = $('#filter-category').value;
  try {
    const data = await getJSON('/api/charts?period=' + period + '&matchmaking=' + cat);
    if (!data.ready) return false;

    $('#empty-progression')?.remove();
    $('#empty-daily')?.remove();

    progressionChart.data.datasets[0].data =
      data.progression.map((p) => ({ x: p.x, y: p.y }));
    progressionChart.update();

    dailyChart.data.labels = data.daily.map((d) => dayLabel(d.date));
    dailyChart.data.datasets[0].data = data.daily.map((d) => d.mmr);
    dailyChart.data.datasets[0].backgroundColor = data.daily.map((d) =>
      d.mmr > 0 ? colors.green : d.mmr < 0 ? colors.red : colors.zero);
    lastDaily = data.daily;
    dailyChart.data.datasets[1].data = data.daily.map((d) => (d.mmr === 0 && d.games > 0 ? 0 : null));
    dailyChart.update();
    return true;
  } catch (err) {
    console.error('charts:', err);
    return false;
  }
}

async function loadSummary() {
  try {
    const data = await getJSON('/api/summary');
    renderStatus(data);
    if (!data.ready) return false;
    $('#account-id').textContent = data.account_id;
    renderStats(data.stats);
    await loadCharts();
    return true;
  } catch (err) {
    $('#status-text').textContent = 'Error: ' + err.message;
    $('#status-dot').className = 'dot pending';
    return false;
  }
}

async function init() {
  initCharts();
  $('#filter-period').addEventListener('change', loadCharts);
  $('#filter-category').addEventListener('change', loadCharts);
  const ready = await loadSummary();
  if (!ready) {
    const retry = setInterval(async () => {
      if (await loadSummary()) clearInterval(retry);
    }, 5000);
  }
  setInterval(loadSummary, 5 * 60 * 1000);
}

init();