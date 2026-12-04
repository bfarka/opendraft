(() => {
  const $ = (id) => document.getElementById(id);

  const els = {
    appVersion: $('app-version'),
    connBadge: $('conn-badge'),
    runBadge: $('run-badge'),
    modeBadge: $('mode-badge'),
    otelToggleBtn: $('otel-toggle-btn'),
    alertBanner: $('alert-banner'),
    toggleRunBtn: $('toggle-run-btn'),
    appliedSpeed: $('applied-speed'),
    targetSpeed: $('target-speed'),
    fanGaugeFill: $('fan-gauge-fill'),
    fanStatusHint: $('fan-status-hint'),
    modeAutoBtn: $('mode-auto-btn'),
    modeManualBtn: $('mode-manual-btn'),
    manualSlider: $('manual-slider'),
    manualSliderVal: $('manual-slider-val'),
    speedDownBtn: $('speed-down-btn'),
    speedUpBtn: $('speed-up-btn'),
    hrConnBadge: $('hr-conn-badge'),
    liveBpm: $('live-bpm'),
    effBpm: $('eff-bpm'),
    effLabel: $('eff-label'),
    livePower: $('live-power'),
    liveCadence: $('live-cadence'),
    hrDeviceName: $('hr-device-name'),
    trainerDeviceName: $('trainer-device-name'),
    fanDeviceName: $('fan-device-name'),
    lastHrAge: $('last-hr-age'),
    historyMeta: $('history-meta'),
    historySvg: $('history-svg'),
    powerSvg: $('power-svg'),
    powerMeta: $('power-meta'),
    cadenceSvg: $('cadence-svg'),
    cadenceMeta: $('cadence-meta'),
    curveSvg: $('curve-svg'),
    curveForm: $('curve-form'),
    saveStatus: $('save-status'),
    cfgMinHr: $('cfg-min-hr'),
    cfgMinSpeed: $('cfg-min-speed'),
    cfgMaxHr: $('cfg-max-hr'),
    cfgMaxSpeed: $('cfg-max-speed'),
    cfgWindow: $('cfg-window'),
    cfgPercentile: $('cfg-percentile'),
    openThresholdsBtn: $('open-thresholds-btn'),
    thresholdsDialog: $('thresholds-dialog'),
    closeThresholdsBtn: $('close-thresholds-btn'),
    cancelThresholdsBtn: $('cancel-thresholds-btn'),
    thresholdsDialogForm: $('thresholds-dialog-form'),
    saveThresholdsBtn: $('save-thresholds-btn'),
    dlgMinHr: $('dlg-min-hr'),
    dlgMinSpeed: $('dlg-min-speed'),
    dlgMaxHr: $('dlg-max-hr'),
    dlgMaxSpeed: $('dlg-max-speed'),
    dlgWindow: $('dlg-window'),
    dlgPercentile: $('dlg-percentile'),
    dlgError: $('dlg-error'),
    openDevicesBtn: $('open-devices-btn'),
    cardScanBtn: $('card-scan-btn'),
    hrReconnectBtn: $('hr-reconnect-btn'),
    devicesDialog: $('devices-dialog'),
    closeDevicesBtn: $('close-devices-btn'),
    scanDevicesBtn: $('scan-devices-btn'),
    stopScanBtn: $('stop-scan-btn'),
    scanTransportAll: $('scan-transport-all'),
    scanTransportBle: $('scan-transport-ble'),
    scanTransportAnt: $('scan-transport-ant'),
    scanStatusText: $('scan-status-text'),
    devicesError: $('devices-error'),
    discHrBadge: $('disc-hr-badge'),
    discTrainerBadge: $('disc-trainer-badge'),
    discFanBadge: $('disc-fan-badge'),
    discHrList: $('disc-hr-list'),
    discTrainerList: $('disc-trainer-list'),
    discFanList: $('disc-fan-list'),
    tabLiveBtn: $('tab-live-btn'),
    tabWorkoutsBtn: $('tab-workouts-btn'),
    liveView: $('live-view'),
    workoutsView: $('workouts-view'),
    recBadge: $('rec-badge'),
    refreshWorkoutsBtn: $('refresh-workouts-btn'),
    workoutsEmpty: $('workouts-empty'),
    workoutsList: $('workouts-list'),
    trainingTrendsCard: $('training-trends-card'),
    trainingTrendsMeta: $('training-trends-meta'),
    trainingReadinessBadge: $('training-readiness-badge'),
    trainingTrendsGrid: $('training-trends-grid'),
    trainingEfTrend: $('training-ef-trend'),
    trainingEfLatest: $('training-ef-latest'),
    trainingEfSvg: $('training-ef-svg'),
    workoutDetailCard: $('workout-detail-card'),
    workoutDetailTitle: $('workout-detail-title'),
    workoutDetailMeta: $('workout-detail-meta'),
    workoutExportJsonl: $('workout-export-jsonl'),
    workoutExportCsv: $('workout-export-csv'),
    workoutDeleteBtn: $('workout-delete-btn'),
    workoutStatsGrid: $('workout-stats-grid'),
    workoutSmoothGroup: $('workout-smooth-group'),
    workoutResetZoomBtn: $('workout-reset-zoom-btn'),
    workoutScrubReadout: $('workout-scrub-readout'),
    workoutSelectionBar: $('workout-selection-bar'),
    workoutChartsContainer: $('workout-charts-container'),
    workoutZonesGrid: $('workout-zones-grid'),
    workoutEcgSection: $('workout-ecg-section'),
    workoutEcgStats: $('workout-ecg-stats'),
    workoutEcgBookmarks: $('workout-ecg-bookmarks'),
    workoutEcgStripLabel: $('workout-ecg-strip-label'),
    workoutEcgPrevBtn: $('workout-ecg-prev-btn'),
    workoutEcgNextBtn: $('workout-ecg-next-btn'),
    workoutEcgCanvas: $('workout-ecg-canvas'),
    ekgCard: $('ekg-card'),
    ekgMeta: $('ekg-meta'),
    ekgCanvas: $('ekg-canvas'),
  };

  let latestState = null;
  let sliderDragging = false;
  let curveInitialized = false;
  let selectedScanTransport = 'all';
  let selectedWorkoutId = null;
  let currentWorkoutDetail = null;
  let workoutSmoothSec = 15;
  let workoutZoomRange = null;
  let currentECGSummary = null;
  let currentECGStripStart = 0;
  const EKG_WINDOW_SECONDS = 2; // 2s window (~260 samples at 130 Hz) for clear beat spacing
  const ekgBuffer = [];
  let ekgSampleRate = 130;
  let ekgDrawScheduled = false;

  function ekgWindowSamples() {
    return Math.max(2, Math.round(ekgSampleRate * EKG_WINDOW_SECONDS));
  }

  async function postJSON(url, payload) {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: payload !== undefined ? JSON.stringify(payload) : undefined,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  function setBadge(el, text, kind) {
    el.textContent = text;
    el.className = `badge badge-${kind}`;
  }

  function updateSliderProgress(val) {
    els.manualSlider.style.setProperty('--progress', `${val}%`);
  }

  function render(st) {
    latestState = st;

    if (els.appVersion && st.version) {
      els.appVersion.textContent = st.version;
    }

    if (els.recBadge) {
      if (st.recording_workout_id) {
        els.recBadge.hidden = false;
        els.recBadge.textContent = `REC ${formatDuration(st.recording_elapsed_s || 0)}`;
      } else {
        els.recBadge.hidden = true;
      }
    }

    // Top badges
    if (st.running) {
      setBadge(els.runBadge, 'RUNNING', 'ok');
      els.toggleRunBtn.textContent = 'Stop Fan';
      els.toggleRunBtn.className = 'btn btn-danger';
    } else {
      setBadge(els.runBadge, 'STOPPED', 'muted');
      els.toggleRunBtn.textContent = 'Start Fan';
      els.toggleRunBtn.className = 'btn btn-primary';
    }

    const isManual = st.mode === 'MANUAL';
    setBadge(els.modeBadge, st.mode || 'AUTO', isManual ? 'warn' : 'brand');
    els.modeAutoBtn.setAttribute('aria-pressed', String(!isManual));
    els.modeManualBtn.setAttribute('aria-pressed', String(isManual));

    if (els.otelToggleBtn) {
      const tel = st.telemetry || {};
      if (tel.enabled) {
        els.otelToggleBtn.textContent = tel.last_err ? 'OTel: ERR' : 'OTel: ON';
        els.otelToggleBtn.className = tel.last_err ? 'btn btn-danger' : 'btn btn-primary';
        els.otelToggleBtn.title = tel.last_err ? `OTel export error: ${tel.last_err}` : `Exporting to ${tel.endpoint || 'OTLP'}`;
      } else {
        els.otelToggleBtn.textContent = 'OTel: OFF';
        els.otelToggleBtn.className = 'btn btn-ghost';
        els.otelToggleBtn.title = tel.endpoint ? `Click to enable OTel export to ${tel.endpoint}` : 'Click to enable OTel export (configure otel_endpoint)';
      }
    }

    if (els.ekgCard) {
      const showEKG = Boolean(st.ekg_active);
      els.ekgCard.hidden = !showEKG;
      if (!showEKG) {
        ekgBuffer.length = 0;
      }
    }

    // Fan metrics
    els.appliedSpeed.textContent = `${st.applied_speed}%`;
    els.targetSpeed.textContent = `${st.target_speed}%`;
    els.fanGaugeFill.style.width = `${Math.max(0, Math.min(100, st.applied_speed))}%`;

    if (els.fanStatusHint) {
      if (st.running && st.mode === 'AUTO' && !st.hr_connected && st.target_speed > 0) {
        els.fanStatusHint.hidden = false;
        els.fanStatusHint.textContent = 'Holding last speed while HR reconnects…';
      } else {
        els.fanStatusHint.hidden = true;
      }
    }

    if (!sliderDragging) {
      els.manualSlider.value = String(st.target_speed);
      els.manualSliderVal.textContent = `${st.target_speed}%`;
      updateSliderProgress(st.target_speed);
    }

    // HR metrics
    if (st.hr_connected) {
      setBadge(els.hrConnBadge, 'Connected', 'ok');
    } else {
      setBadge(els.hrConnBadge, 'Disconnected', 'muted');
    }

    els.liveBpm.textContent = st.bpm > 0 ? String(st.bpm) : '--';
    els.effBpm.textContent = st.effective_bpm > 0 ? String(st.effective_bpm) : '--';
    const pct = st.percentile || st.curve.percentile || 80;
    const winSec = st.window_seconds || st.curve.window_seconds || 120;
    els.effLabel.textContent = `P${pct} (${st.window_count || 0}/${winSec}s)`;

    if (st.hr_device) {
      const bat = st.hr_device.battery_pct != null ? ` (Battery ${st.hr_device.battery_pct}%)` : '';
      els.hrDeviceName.textContent = `${st.hr_device.name || st.hr_device.id}${bat}`;
    } else {
      els.hrDeviceName.textContent = 'None selected';
    }
    if (els.hrReconnectBtn) {
      els.hrReconnectBtn.hidden = !(st.hr_device && !st.hr_connected);
    }

    if (els.livePower) {
      els.livePower.textContent = st.trainer_connected ? String(st.power_watts || 0) : '--';
    }
    if (els.liveCadence) {
      els.liveCadence.textContent = st.trainer_connected ? String(st.cadence_rpm || 0) : '--';
    }
    if (els.trainerDeviceName) {
      els.trainerDeviceName.textContent = st.trainer_device ? (st.trainer_device.name || st.trainer_device.id) : 'None selected';
    }

    if (st.fan_device) {
      const host = st.fan_device.host ? ` (${st.fan_device.host})` : '';
      els.fanDeviceName.textContent = `${st.fan_device.name || st.fan_device.id}${host}`;
    } else {
      els.fanDeviceName.textContent = 'None selected';
    }

    if (st.last_hr_at) {
      const ageSec = Math.max(0, Math.round((Date.now() - Date.parse(st.last_hr_at)) / 1000));
      els.lastHrAge.textContent = `${ageSec}s ago`;
    } else {
      els.lastHrAge.textContent = '—';
    }

    if (st.last_err) {
      els.alertBanner.hidden = false;
      if (st.running) {
        els.alertBanner.className = 'alert alert-warn';
        els.alertBanner.textContent = `Fan dimmer unreachable — retrying… (${st.last_err})`;
      } else {
        els.alertBanner.className = 'alert';
        els.alertBanner.textContent = st.last_err;
      }
    } else if (st.err_msg) {
      els.alertBanner.hidden = false;
      els.alertBanner.className = 'alert';
      els.alertBanner.textContent = st.err_msg;
    } else {
      els.alertBanner.hidden = true;
    }

    // Sync curve inputs only if not currently editing any field
    const formFocused = els.curveForm.contains(document.activeElement);
    if (!curveInitialized || !formFocused) {
      els.cfgMinHr.value = st.curve.min_hr;
      els.cfgMinSpeed.value = st.curve.min_speed;
      els.cfgMaxHr.value = st.curve.max_hr;
      els.cfgMaxSpeed.value = st.curve.max_speed;
      els.cfgWindow.value = st.curve.window_seconds;
      els.cfgPercentile.value = st.curve.percentile;
      curveInitialized = true;
    }

    els.historyMeta.textContent = `${winSec}s window`;
    renderHistoryChart(st.history || [], st.effective_bpm, pct);
    renderCurveChart(st.curve, st.bpm, st.effective_bpm);
    updateTrainerCharts(st);
    renderDiscovery(st);
  }

  const TRAINER_HISTORY_LEN = 120;
  const trainerHistory = { power: [], cadence: [] };
  let lastTrainerSampleAt = 0;

  function updateTrainerCharts(st) {
    const now = Date.now();
    if (st.trainer_connected && now - lastTrainerSampleAt >= 950) {
      lastTrainerSampleAt = now;
      trainerHistory.power.push(st.power_watts || 0);
      trainerHistory.cadence.push(st.cadence_rpm || 0);
      if (trainerHistory.power.length > TRAINER_HISTORY_LEN) trainerHistory.power.shift();
      if (trainerHistory.cadence.length > TRAINER_HISTORY_LEN) trainerHistory.cadence.shift();
    }
    const cfgs = [
      ['power', els.powerSvg, els.powerMeta, 'W', 'var(--warn)', 50, 100],
      ['cadence', els.cadenceSvg, els.cadenceMeta, 'rpm', 'var(--ok)', 20, 100],
    ];
    for (const [key, svg, meta, unit, color, step, minMax] of cfgs) {
      if (!svg) continue;
      const data = trainerHistory[key];
      if (meta) {
        if (data.length) {
          const avg = Math.round(data.reduce((a, b) => a + b, 0) / data.length);
          meta.textContent = `now ${data[data.length - 1]} ${unit} · avg ${avg} ${unit}`;
        } else {
          meta.textContent = '--';
        }
      }
      renderSimpleChart(svg, data, unit, color, step, minMax);
    }
  }

  function renderSimpleChart(svg, data, unit, color, step, minMax) {
    const W = 480;
    const H = 180;
    const pad = { l: 38, r: 12, t: 14, b: 24 };
    const pw = W - pad.l - pad.r;
    const ph = H - pad.t - pad.b;
    if (data.length === 0) {
      svg.innerHTML = `<text x="${W / 2}" y="${H / 2}" text-anchor="middle" fill="currentColor" opacity="0.5" font-size="13">Waiting for trainer samples…</text>`;
      return;
    }
    const maxY = Math.max(minMax, Math.ceil(Math.max(...data) / step) * step);
    const xOf = (i) => pad.l + (data.length <= 1 ? pw : (i / (data.length - 1)) * pw);
    const yOf = (v) => pad.t + ph - (Math.max(0, Math.min(maxY, v)) / maxY) * ph;
    const grid = [0, maxY / 2, maxY].map((val) => {
      const y = yOf(val).toFixed(1);
      return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="var(--border)" stroke-dasharray="3 3" />
              <text x="${pad.l - 6}" y="${Number(y) + 4}" text-anchor="end" fill="var(--muted)" font-size="11">${Math.round(val)}</text>`;
    }).join('');
    const d = data.map((v, i) => `${i === 0 ? 'M' : 'L'}${xOf(i).toFixed(1)},${yOf(v).toFixed(1)}`).join(' ');
    svg.innerHTML = `${grid}<path d="${d}" fill="none" stroke="${color}" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
      <text x="${pad.l}" y="${H - 5}" fill="var(--muted)" font-size="11">-${data.length}s</text>
      <text x="${W - pad.r}" y="${H - 5}" text-anchor="end" fill="var(--muted)" font-size="11">now (${unit})</text>`;
  }

  function renderHistoryChart(history, effBpm, pct) {
    const svg = els.historySvg;
    const W = 480;
    const H = 180;
    const pad = { l: 38, r: 12, t: 14, b: 24 };
    const pw = W - pad.l - pad.r;
    const ph = H - pad.t - pad.b;

    const valid = history.filter((v) => v > 0);
    if (valid.length === 0) {
      svg.innerHTML = `<text x="${W / 2}" y="${H / 2}" text-anchor="middle" fill="currentColor" opacity="0.5" font-size="13">Waiting for heart rate samples…</text>`;
      return;
    }

    let minY = Math.min(...valid, effBpm || 999) - 8;
    let maxY = Math.max(...valid, effBpm || 0) + 8;
    if (minY < 40) minY = 40;
    if (maxY - minY < 20) maxY = minY + 20;

    const xOf = (i) => pad.l + (history.length <= 1 ? pw : (i / (history.length - 1)) * pw);
    const yOf = (bpm) => pad.t + ph - ((bpm - minY) / (maxY - minY)) * ph;

    // Build contiguous segments for non-zero readings
    // Sensors such as the Polar H10 deliver notifications with jitter, so single
    // 1s slots are often empty. Bridge gaps up to MAX_GAP seconds; only longer
    // gaps break the line.
    const MAX_GAP = 5;
    let segments = [];
    let cur = [];
    let gap = 0;
    for (let i = 0; i < history.length; i++) {
      if (history[i] > 0) {
        cur.push([xOf(i), yOf(history[i])]);
        gap = 0;
      } else if (cur.length > 0 && ++gap > MAX_GAP) {
        segments.push(cur);
        cur = [];
      }
    }
    if (cur.length > 0) segments.push(cur);

    const gridLines = [minY, Math.round((minY + maxY) / 2), maxY].map((val) => {
      const y = yOf(val).toFixed(1);
      return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="var(--border)" stroke-dasharray="3 3" />
              <text x="${pad.l - 6}" y="${Number(y) + 4}" text-anchor="end" fill="var(--muted)" font-size="11">${val}</text>`;
    }).join('');

    const paths = segments.map((pts) => {
      if (pts.length === 1) {
        return `<circle cx="${pts[0][0].toFixed(1)}" cy="${pts[0][1].toFixed(1)}" r="2.2" fill="var(--brand)" />`;
      }
      const d = pts.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
      return `<path d="${d}" fill="none" stroke="var(--brand)" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />`;
    }).join('');

    let effLine = '';
    if (effBpm > 0) {
      const ey = yOf(effBpm).toFixed(1);
      effLine = `<line x1="${pad.l}" y1="${ey}" x2="${W - pad.r}" y2="${ey}" stroke="var(--warn)" stroke-width="1.5" stroke-dasharray="5 4" />
                 <text x="${W - pad.r - 4}" y="${Number(ey) - 4}" text-anchor="end" fill="var(--warn)" font-size="11">P${pct}: ${effBpm}</text>`;
    }

    svg.innerHTML = `${gridLines}${paths}${effLine}
      <text x="${pad.l}" y="${H - 5}" fill="var(--muted)" font-size="11">-${history.length}s</text>
      <text x="${W - pad.r}" y="${H - 5}" text-anchor="end" fill="var(--muted)" font-size="11">now</text>`;
  }

  function mapSpeed(curve, bpm) {
    if (bpm <= 0) return 0;
    if (bpm <= curve.min_hr) return curve.min_speed;
    if (bpm >= curve.max_hr) return curve.max_speed;
    const ratio = (bpm - curve.min_hr) / (curve.max_hr - curve.min_hr);
    return Math.round(curve.min_speed + ratio * (curve.max_speed - curve.min_speed));
  }

  function renderCurveChart(curve, liveBpm, effBpm) {
    const svg = els.curveSvg;
    const W = 480;
    const H = 180;
    const pad = { l: 38, r: 16, t: 14, b: 26 };
    const pw = W - pad.l - pad.r;
    const ph = H - pad.t - pad.b;

    const minX = Math.max(40, curve.min_hr - 20);
    const maxX = Math.min(230, curve.max_hr + 20);
    const xOf = (bpm) => {
      const clamped = Math.max(minX, Math.min(maxX, bpm));
      return pad.l + ((clamped - minX) / (maxX - minX)) * pw;
    };
    const yOf = (spd) => pad.t + ph - (spd / 100) * ph;

    const gridY = [0, 50, 100].map((spd) => {
      const y = yOf(spd).toFixed(1);
      return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="var(--border)" stroke-dasharray="3 3" />
              <text x="${pad.l - 6}" y="${Number(y) + 4}" text-anchor="end" fill="var(--muted)" font-size="11">${spd}%</text>`;
    }).join('');

    const pts = [
      [xOf(minX), yOf(curve.min_speed)],
      [xOf(curve.min_hr), yOf(curve.min_speed)],
      [xOf(curve.max_hr), yOf(curve.max_speed)],
      [xOf(maxX), yOf(curve.max_speed)],
    ];
    const lineD = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
    const areaD = `${lineD} L${pts[3][0].toFixed(1)},${yOf(0).toFixed(1)} L${pts[0][0].toFixed(1)},${yOf(0).toFixed(1)} Z`;

    let markers = '';
    if (liveBpm > 0) {
      const lx = xOf(liveBpm).toFixed(1);
      const ly = yOf(mapSpeed(curve, liveBpm)).toFixed(1);
      markers += `<circle cx="${lx}" cy="${ly}" r="5" fill="var(--ok)" stroke="var(--surface)" stroke-width="1.5" />`;
    }
    if (effBpm > 0) {
      const ex = xOf(effBpm);
      const ey = yOf(mapSpeed(curve, effBpm));
      markers += `<polygon points="${ex.toFixed(1)},${(ey - 6).toFixed(1)} ${(ex + 6).toFixed(1)},${ey.toFixed(1)} ${ex.toFixed(1)},${(ey + 6).toFixed(1)} ${(ex - 6).toFixed(1)},${ey.toFixed(1)}" fill="var(--warn)" stroke="var(--surface)" stroke-width="1.5" />`;
    }

    svg.innerHTML = `${gridY}
      <path d="${areaD}" fill="var(--brand)" opacity="0.12" />
      <path d="${lineD}" fill="none" stroke="var(--brand)" stroke-width="2.4" stroke-linejoin="round" />
      ${markers}
      <text x="${xOf(curve.min_hr).toFixed(1)}" y="${H - 5}" text-anchor="middle" fill="var(--muted)" font-size="11">${curve.min_hr}</text>
      <text x="${xOf(curve.max_hr).toFixed(1)}" y="${H - 5}" text-anchor="middle" fill="var(--muted)" font-size="11">${curve.max_hr} bpm</text>`;
  }

  // Event listeners
  els.toggleRunBtn.addEventListener('click', async () => {
    if (!latestState) return;
    const url = latestState.running ? '/api/stop' : '/api/start';
    try {
      const st = await postJSON(url);
      render(st);
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = err.message;
    }
  });

  els.modeAutoBtn.addEventListener('click', async () => {
    try {
      render(await postJSON('/api/mode', { mode: 'AUTO' }));
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = err.message;
    }
  });

  els.modeManualBtn.addEventListener('click', async () => {
    try {
      render(await postJSON('/api/mode', { mode: 'MANUAL' }));
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = err.message;
    }
  });

  els.manualSlider.addEventListener('pointerdown', () => { sliderDragging = true; });
  els.manualSlider.addEventListener('pointerup', () => { sliderDragging = false; });
  els.manualSlider.addEventListener('input', (e) => {
    const val = Number(e.target.value);
    els.manualSliderVal.textContent = `${val}%`;
    updateSliderProgress(val);
  });
  els.manualSlider.addEventListener('change', async (e) => {
    sliderDragging = false;
    try {
      render(await postJSON('/api/speed', { speed: Number(e.target.value) }));
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = err.message;
    }
  });

  async function stepManual(delta) {
    const cur = latestState ? latestState.target_speed : Number(els.manualSlider.value);
    const next = Math.max(0, Math.min(100, cur + delta));
    try {
      render(await postJSON('/api/speed', { speed: next }));
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = err.message;
    }
  }

  els.speedDownBtn.addEventListener('click', () => stepManual(-10));
  els.speedUpBtn.addEventListener('click', () => stepManual(10));

  els.curveForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    els.saveStatus.textContent = 'Saving…';
    try {
      const st = await postJSON('/api/curve', {
        min_hr: Number(els.cfgMinHr.value),
        min_speed: Number(els.cfgMinSpeed.value),
        max_hr: Number(els.cfgMaxHr.value),
        max_speed: Number(els.cfgMaxSpeed.value),
        window_seconds: Number(els.cfgWindow.value),
        percentile: Number(els.cfgPercentile.value),
      });
      els.saveStatus.textContent = 'Saved';
      render(st);
    } catch (err) {
      els.saveStatus.textContent = err.message;
    }
  });

  function openThresholdsDialog() {
    const c = latestState?.curve;
    els.dlgMinHr.value = c ? c.min_hr : els.cfgMinHr.value;
    els.dlgMinSpeed.value = c ? c.min_speed : els.cfgMinSpeed.value;
    els.dlgMaxHr.value = c ? c.max_hr : els.cfgMaxHr.value;
    els.dlgMaxSpeed.value = c ? c.max_speed : els.cfgMaxSpeed.value;
    els.dlgWindow.value = c ? c.window_seconds : els.cfgWindow.value;
    els.dlgPercentile.value = c ? c.percentile : els.cfgPercentile.value;
    els.dlgError.textContent = '';
    els.thresholdsDialog.showModal();
  }

  function enableLightDismissFallback(dialog) {
    if ('closedBy' in HTMLDialogElement.prototype) return;
    const outside = (e) => {
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    let pressedOutside = false;
    dialog.addEventListener('pointerdown', (e) => {
      pressedOutside = outside(e);
    });
    dialog.addEventListener('pointerup', (e) => {
      if (pressedOutside && outside(e)) {
        dialog.close();
      }
    });
  }

  function renderDiscovery(st) {
    const disc = st.discovery || {};
    const bleScanning = Boolean(disc.ble_scanning);
    const trainerScanning = Boolean(disc.trainer_scanning);
    const fanScanning = Boolean(disc.fan_scanning);
    const anyScanning = bleScanning || trainerScanning || fanScanning;

    els.scanDevicesBtn.disabled = anyScanning;
    els.scanDevicesBtn.textContent = anyScanning ? 'Scanning…' : 'Scan Devices';
    els.stopScanBtn.hidden = !anyScanning;

    if (anyScanning) {
      els.scanStatusText.textContent = 'Scanning HR (BLE / ANT+) & Shelly mDNS (15s)…';
    } else {
      els.scanStatusText.textContent = 'Scan for nearby BLE / ANT+ heart rate straps and Shelly dimmers on your LAN.';
    }

    setBadge(els.discHrBadge, bleScanning ? 'Scanning…' : 'Idle', bleScanning ? 'brand' : 'muted');
    if (els.discTrainerBadge) {
      setBadge(els.discTrainerBadge, trainerScanning ? 'Scanning…' : 'Idle', trainerScanning ? 'brand' : 'muted');
    }
    setBadge(els.discFanBadge, fanScanning ? 'Scanning…' : 'Idle', fanScanning ? 'brand' : 'muted');

    // HR devices list
    els.discHrList.replaceChildren();
    const hrs = disc.hr_devices || [];
    if (disc.ble_error) {
      const li = document.createElement('li');
      li.className = 'discovery-empty';
      li.textContent = `BLE error: ${disc.ble_error}`;
      els.discHrList.appendChild(li);
    } else if (hrs.length === 0) {
      const li = document.createElement('li');
      li.className = 'discovery-empty';
      li.textContent = bleScanning ? 'Listening for BLE / ANT+ heart rate sensors…' : 'No HR monitors found yet.';
      els.discHrList.appendChild(li);
    } else {
      for (const dev of hrs) {
        const li = document.createElement('li');
        li.className = 'discovery-item';

        const info = document.createElement('div');
        info.className = 'discovery-item-info';
        const nameEl = document.createElement('span');
        nameEl.className = 'discovery-item-name';
        nameEl.textContent = dev.name || dev.id;
        const metaEl = document.createElement('span');
        metaEl.className = 'discovery-item-meta';
        const transportLabel = dev.transport ? `[${dev.transport.toUpperCase()}] ` : '';
        metaEl.textContent = `${transportLabel}${dev.rssi} dBm`;
        info.append(nameEl, metaEl);
        li.appendChild(info);

        const isConnected = Boolean(st.hr_device && st.hr_device.id === dev.id && st.hr_connected);
        if (isConnected) {
          const badge = document.createElement('span');
          badge.className = 'badge badge-ok';
          badge.textContent = 'Connected';
          li.appendChild(badge);
        } else {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'btn btn-primary btn-sm';
          btn.textContent = 'Connect';
          btn.addEventListener('click', async () => {
            els.devicesError.textContent = '';
            btn.disabled = true;
            btn.textContent = 'Connecting…';
            try {
              const next = await postJSON('/api/devices/hr', { id: dev.id });
              render(next);
            } catch (err) {
              els.devicesError.textContent = err.message;
              btn.disabled = false;
              btn.textContent = 'Connect';
            }
          });
          li.appendChild(btn);
        }
        els.discHrList.appendChild(li);
      }
    }

    // Smart Trainers list
    if (els.discTrainerList) {
      els.discTrainerList.replaceChildren();
      const trainers = disc.trainer_devices || [];
      if (disc.trainer_error) {
        const li = document.createElement('li');
        li.className = 'discovery-empty';
        li.textContent = `ANT+ trainer error: ${disc.trainer_error}`;
        els.discTrainerList.appendChild(li);
      } else if (trainers.length === 0) {
        const li = document.createElement('li');
        li.className = 'discovery-empty';
        li.textContent = trainerScanning ? 'Listening for ANT+ FE-C / Power trainers…' : 'No smart trainers found yet.';
        els.discTrainerList.appendChild(li);
      } else {
        for (const dev of trainers) {
          const li = document.createElement('li');
          li.className = 'discovery-item';

          const info = document.createElement('div');
          info.className = 'discovery-item-info';
          const nameEl = document.createElement('span');
          nameEl.className = 'discovery-item-name';
          nameEl.textContent = dev.name || dev.id;
          const metaEl = document.createElement('span');
          metaEl.className = 'discovery-item-meta';
          const typeLabel = dev.device_type ? `[${dev.device_type.toUpperCase()}] ` : '';
          metaEl.textContent = `${typeLabel}${dev.rssi} dBm`;
          info.append(nameEl, metaEl);
          li.appendChild(info);

          const isConnected = Boolean(st.trainer_device && st.trainer_device.id === dev.id && st.trainer_connected);
          if (isConnected) {
            const badge = document.createElement('span');
            badge.className = 'badge badge-ok';
            badge.textContent = 'Connected';
            li.appendChild(badge);
          } else {
            const btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'btn btn-primary btn-sm';
            btn.textContent = 'Connect';
            btn.addEventListener('click', async () => {
              els.devicesError.textContent = '';
              btn.disabled = true;
              btn.textContent = 'Connecting…';
              try {
                const next = await postJSON('/api/devices/trainer', { id: dev.id });
                render(next);
              } catch (err) {
                els.devicesError.textContent = err.message;
                btn.disabled = false;
                btn.textContent = 'Connect';
              }
            });
            li.appendChild(btn);
          }
          els.discTrainerList.appendChild(li);
        }
      }
    }

    // Fan devices list
    els.discFanList.replaceChildren();
    const fans = disc.fan_devices || [];
    if (disc.fan_error) {
      const li = document.createElement('li');
      li.className = 'discovery-empty';
      li.textContent = `mDNS error: ${disc.fan_error}`;
      els.discFanList.appendChild(li);
    } else if (fans.length === 0) {
      const li = document.createElement('li');
      li.className = 'discovery-empty';
      li.textContent = fanScanning ? 'Browsing LAN via mDNS (_http._tcp / _shelly._tcp)…' : 'No Shelly dimmers found yet.';
      els.discFanList.appendChild(li);
    } else {
      for (const dev of fans) {
        const li = document.createElement('li');
        li.className = 'discovery-item';

        const info = document.createElement('div');
        info.className = 'discovery-item-info';
        const nameEl = document.createElement('span');
        nameEl.className = 'discovery-item-name';
        nameEl.textContent = dev.name || dev.id;
        const metaEl = document.createElement('span');
        metaEl.className = 'discovery-item-meta';
        metaEl.textContent = dev.ip ? `${dev.ip}:${dev.port || 80}` : dev.id;
        info.append(nameEl, metaEl);
        li.appendChild(info);

        const isSelected = Boolean(st.fan_device && st.fan_device.id === dev.id);
        if (isSelected) {
          const badge = document.createElement('span');
          badge.className = 'badge badge-ok';
          badge.textContent = 'Selected';
          li.appendChild(badge);
        } else {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'btn btn-primary btn-sm';
          btn.textContent = 'Select';
          btn.addEventListener('click', async () => {
            els.devicesError.textContent = '';
            btn.disabled = true;
            btn.textContent = 'Selecting…';
            try {
              const next = await postJSON('/api/devices/fan', { id: dev.id });
              render(next);
            } catch (err) {
              els.devicesError.textContent = err.message;
              btn.disabled = false;
              btn.textContent = 'Select';
            }
          });
          li.appendChild(btn);
        }
        els.discFanList.appendChild(li);
      }
    }
  }

  function setScanTransport(transport) {
    selectedScanTransport = transport || 'all';
    for (const btn of [els.scanTransportAll, els.scanTransportBle, els.scanTransportAnt]) {
      if (!btn) continue;
      btn.setAttribute('aria-pressed', String(btn.dataset.transport === selectedScanTransport));
    }
  }

  for (const btn of [els.scanTransportAll, els.scanTransportBle, els.scanTransportAnt]) {
    if (!btn) continue;
    btn.addEventListener('click', () => setScanTransport(btn.dataset.transport));
  }

  async function startDeviceScan() {
    els.devicesError.textContent = '';
    els.scanDevicesBtn.disabled = true;
    try {
      const st = await postJSON('/api/scan', { transport: selectedScanTransport });
      render(st);
    } catch (err) {
      els.devicesError.textContent = err.message;
      els.scanDevicesBtn.disabled = false;
    }
  }

  function openDevicesDialog(autoScan) {
    els.devicesError.textContent = '';
    if (latestState) {
      renderDiscovery(latestState);
    }
    els.devicesDialog.showModal();
    const disc = latestState && latestState.discovery;
    const scanning = disc && (disc.ble_scanning || disc.fan_scanning);
    const empty = !disc || ((disc.hr_devices || []).length === 0 && (disc.fan_devices || []).length === 0);
    if ((autoScan || empty) && !scanning) {
      startDeviceScan();
    }
  }

  els.openThresholdsBtn.addEventListener('click', openThresholdsDialog);
  if (els.otelToggleBtn) {
    els.otelToggleBtn.addEventListener('click', async () => {
      const currentlyEnabled = Boolean(latestState && latestState.telemetry && latestState.telemetry.enabled);
      els.otelToggleBtn.disabled = true;
      try {
        render(await postJSON('/api/telemetry', { enabled: !currentlyEnabled }));
      } catch (err) {
        if (els.alertBanner) {
          els.alertBanner.textContent = `OTel: ${err.message}`;
          els.alertBanner.hidden = false;
        }
      } finally {
        els.otelToggleBtn.disabled = false;
      }
    });
  }
  els.closeThresholdsBtn.addEventListener('click', () => els.thresholdsDialog.close());
  els.cancelThresholdsBtn.addEventListener('click', () => els.thresholdsDialog.close());
  enableLightDismissFallback(els.thresholdsDialog);

  els.openDevicesBtn.addEventListener('click', () => openDevicesDialog(false));
  els.cardScanBtn.addEventListener('click', () => openDevicesDialog(true));
  if (els.hrReconnectBtn) {
    els.hrReconnectBtn.addEventListener('click', async () => {
      els.hrReconnectBtn.disabled = true;
      try {
        render(await postJSON('/api/hr/reconnect'));
      } catch (err) {
        if (els.alertBanner) {
          els.alertBanner.textContent = err.message;
          els.alertBanner.hidden = false;
        }
      } finally {
        els.hrReconnectBtn.disabled = false;
      }
    });
  }
  els.closeDevicesBtn.addEventListener('click', () => els.devicesDialog.close());
  els.scanDevicesBtn.addEventListener('click', startDeviceScan);
  els.stopScanBtn.addEventListener('click', async () => {
    els.devicesError.textContent = '';
    try {
      render(await postJSON('/api/scan/stop'));
    } catch (err) {
      els.devicesError.textContent = err.message;
    }
  });
  enableLightDismissFallback(els.devicesDialog);

  els.thresholdsDialogForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    els.dlgError.textContent = '';
    els.saveThresholdsBtn.disabled = true;
    try {
      const st = await postJSON('/api/curve', {
        min_hr: Number(els.dlgMinHr.value),
        min_speed: Number(els.dlgMinSpeed.value),
        max_hr: Number(els.dlgMaxHr.value),
        max_speed: Number(els.dlgMaxSpeed.value),
        window_seconds: Number(els.dlgWindow.value),
        percentile: Number(els.dlgPercentile.value),
      });
      curveInitialized = false;
      els.saveStatus.textContent = 'Saved';
      render(st);
      els.thresholdsDialog.close();
    } catch (err) {
      els.dlgError.textContent = err.message;
    } finally {
      els.saveThresholdsBtn.disabled = false;
    }
  });

  function formatDuration(sec) {
    const s = Math.max(0, Math.floor(sec || 0));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    if (h > 0) {
      return `${h}:${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
    }
    return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
  }

  function formatDateTime(iso) {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  function switchTab(tab) {
    const isWorkouts = tab === 'workouts';
    els.liveView.hidden = isWorkouts;
    els.workoutsView.hidden = !isWorkouts;
    els.tabLiveBtn.setAttribute('aria-selected', String(!isWorkouts));
    els.tabLiveBtn.setAttribute('aria-pressed', String(!isWorkouts));
    els.tabWorkoutsBtn.setAttribute('aria-selected', String(isWorkouts));
    els.tabWorkoutsBtn.setAttribute('aria-pressed', String(isWorkouts));
    if (isWorkouts) {
      loadWorkouts();
    }
  }

  async function loadWorkouts() {
    try {
      const res = await fetch('/api/workouts');
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      const list = data.workouts || [];
      renderTrainingTrends(list);
      renderWorkoutsList(list);
      if (list.length > 0) {
        const target = selectedWorkoutId && list.some((w) => w.id === selectedWorkoutId)
          ? selectedWorkoutId
          : list[0].id;
        await selectWorkout(target);
      } else {
        selectedWorkoutId = null;
        els.workoutDetailCard.hidden = true;
      }
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = `Load workouts: ${err.message}`;
    }
  }

  function renderWorkoutsList(list) {
    els.workoutsList.innerHTML = '';
    els.workoutsEmpty.hidden = list.length > 0;
    for (const w of list) {
      const row = document.createElement('div');
      row.className = `workout-row${w.id === selectedWorkoutId ? ' selected' : ''}`;
      row.tabIndex = 0;

      const hrAvg = w.stats && w.stats.hr_bpm ? Math.round(w.stats.hr_bpm.avg) : 0;
      const fanAvg = w.stats && w.stats.fan_applied_pct ? Math.round(w.stats.fan_applied_pct.avg) : 0;

      const left = document.createElement('div');
      const title = document.createElement('div');
      title.className = 'workout-row-title';
      title.textContent = formatDateTime(w.started_at);
      if (w.incomplete) {
        const badge = document.createElement('span');
        badge.className = 'badge badge-warn';
        badge.style.marginLeft = '0.5rem';
        badge.textContent = 'Recovered';
        title.appendChild(badge);
      }
      const sub = document.createElement('div');
      sub.className = 'workout-row-sub';
      const devices = [w.hr_device?.name, w.fan_device?.name].filter(Boolean).join(' · ');
      sub.textContent = devices || w.id;
      left.append(title, sub);

      const right = document.createElement('div');
      right.className = 'workout-row-stats';
      right.textContent = `${formatDuration(w.duration_s)} · Avg HR ${hrAvg > 0 ? hrAvg + ' bpm' : '—'} · Avg Fan ${fanAvg}%`;

      row.append(left, right);
      row.addEventListener('click', () => selectWorkout(w.id));
      row.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          selectWorkout(w.id);
        }
      });
      els.workoutsList.appendChild(row);
    }
  }

  async function selectWorkout(id) {
    selectedWorkoutId = id;
    for (const row of els.workoutsList.children) {
      row.classList.remove('selected');
    }
    try {
      const res = await fetch(`/api/workouts/${encodeURIComponent(id)}`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const detail = await res.json();
      renderWorkoutDetail(detail);
      // Re-highlight selected row
      const listRes = await fetch('/api/workouts');
      if (listRes.ok) {
        const data = await listRes.json();
        renderWorkoutsList(data.workouts || []);
      }
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = `Load workout: ${err.message}`;
    }
  }

  function computeNormalizedPower(powers) {
    if (!powers || powers.length < 30) return null;
    let sum4 = 0;
    let count = 0;
    let winSum = 0;
    for (let i = 0; i < powers.length; i++) {
      winSum += powers[i];
      if (i >= 30) winSum -= powers[i - 30];
      if (i >= 29) {
        const avg30 = winSum / 30;
        sum4 += avg30 * avg30 * avg30 * avg30;
        count++;
      }
    }
    return count > 0 ? Math.pow(sum4 / count, 0.25) : null;
  }

  function computeSliceStats(samples) {
    const n = samples.length;
    if (n === 0) return null;
    const dur = Math.max(1, (samples[n - 1].elapsed_s || 0) - (samples[0].elapsed_s || 0));
    let hrSum = 0, hrCount = 0, hrMax = 0;
    let pSum = 0, pMax = 0, hasPower = false;
    let cadSum = 0, cadCount = 0, cadMax = 0;
    let fanSum = 0, fanMax = 0;
    const powers = [];

    for (let i = 0; i < n; i++) {
      const m = samples[i].metrics || {};
      const hr = m.hr_bpm || 0;
      if (hr > 0) {
        hrSum += hr;
        hrCount++;
        if (hr > hrMax) hrMax = hr;
      }
      const p = m.power_w || 0;
      if (m.power_w !== undefined) hasPower = true;
      powers.push(p);
      pSum += p;
      if (p > pMax) pMax = p;

      const cad = m.cadence_rpm || 0;
      if (cad > 0) {
        cadSum += cad;
        cadCount++;
        if (cad > cadMax) cadMax = cad;
      }
      const fan = m.fan_applied_pct || 0;
      fanSum += fan;
      if (fan > fanMax) fanMax = fan;
    }

    const avgPower = hasPower ? pSum / n : null;
    const np = hasPower && pMax > 0 ? computeNormalizedPower(powers) : null;
    const workKJ = hasPower && pMax > 0 ? pSum / 1000 : null;
    const avgHR = hrCount > 0 ? hrSum / hrCount : null;
    const ef = avgHR && (np || avgPower) ? (np || avgPower) / avgHR : null;

    // Aerobic decoupling (Pw:HR) across active pedaling samples (>=10 min)
    let decouplingPct = null;
    const active = [];
    let torqueSum = 0, torqueCount = 0;
    for (let i = 0; i < n; i++) {
      const m = samples[i].metrics || {};
      const p = m.power_w || 0;
      const hr = m.hr_bpm || 0;
      const cad = m.cadence_rpm || 0;
      if (p > 0 && hr > 0) active.push({ p, hr });
      if (p > 0 && cad > 0) {
        torqueSum += p / (2 * Math.PI * (cad / 60));
        torqueCount++;
      }
    }
    if (active.length >= 600) {
      const mid = Math.floor(active.length / 2);
      const halfEF = (arr) => {
        let ps = 0, hs = 0;
        for (let i = 0; i < arr.length; i++) { ps += arr[i].p; hs += arr[i].hr; }
        return hs > 0 ? (ps / arr.length) / (hs / arr.length) : 0;
      };
      const ef1 = halfEF(active.slice(0, mid));
      const ef2 = halfEF(active.slice(mid));
      if (ef1 > 0 && ef2 > 0) {
        decouplingPct = ((ef1 - ef2) / ef1) * 100;
      }
    }

    // Best 60-second HR recovery drop from >=75% of peak HR
    let hrr60 = null;
    if (hrMax > 0 && n > 60) {
      const minStartHR = hrMax * 0.75;
      let j = 0;
      for (let i = 0; i < n; i++) {
        const hrI = (samples[i].metrics && samples[i].metrics.hr_bpm) || 0;
        if (hrI < minStartHR) continue;
        const targetT = (samples[i].elapsed_s || 0) + 60;
        while (j < n && (samples[j].elapsed_s || 0) < targetT) j++;
        if (j >= n) break;
        const dt = (samples[j].elapsed_s || 0) - (samples[i].elapsed_s || 0);
        const hrJ = (samples[j].metrics && samples[j].metrics.hr_bpm) || 0;
        if (dt >= 55 && dt <= 65 && hrJ > 0) {
          const drop = hrI - hrJ;
          if (hrr60 === null || drop > hrr60) hrr60 = drop;
        }
      }
    }

    return {
      durationSec: dur,
      avgHR,
      maxHR: hrCount > 0 ? hrMax : null,
      avgPower,
      maxPower: hasPower ? pMax : null,
      np,
      vi: np && avgPower > 0 ? np / avgPower : null,
      workKJ,
      ef,
      decouplingPct,
      hrr60,
      avgTorque: torqueCount > 0 ? torqueSum / torqueCount : null,
      avgCadence: cadCount > 0 ? cadSum / cadCount : null,
      maxCadence: cadCount > 0 ? cadMax : null,
      avgFan: fanSum / n,
      maxFan: fanMax,
    };
  }

  function renderTrainingTrends(workouts) {
    if (!els.trainingTrendsCard) return;
    if (!workouts || workouts.length === 0) {
      els.trainingTrendsCard.hidden = true;
      return;
    }
    els.trainingTrendsCard.hidden = false;

    const latestTs = Date.parse(workouts[0].started_at) || 0;
    const refNow = Math.max(Date.now(), latestTs);
    const ms7d = 7 * 86400 * 1000;
    const ms28d = 28 * 86400 * 1000;

    let cnt7 = 0, dur7 = 0, kj7 = 0, load7 = 0;
    let cnt28 = 0, dur28 = 0, kj28 = 0, load28 = 0;
    const efPoints = [];

    for (const w of workouts) {
      const ts = Date.parse(w.started_at);
      if (Number.isNaN(ts)) continue;
      const age = refNow - ts;
      const dur = w.duration_s || 0;
      const st = w.stats || {};
      const pAvg = st.power_w ? st.power_w.avg : 0;
      const hrAvg = st.hr_bpm ? st.hr_bpm.avg : 0;
      const kj = pAvg > 0 ? (pAvg * dur) / 1000 : 0;
      const load = kj > 0 ? kj : (hrAvg > 0 ? (dur / 60) * hrAvg : dur / 60);

      if (age <= ms7d) {
        cnt7++;
        dur7 += dur;
        kj7 += kj;
        load7 += load;
      }
      if (age <= ms28d) {
        cnt28++;
        dur28 += dur;
        kj28 += kj;
        load28 += load;
      }
      if (pAvg > 0 && hrAvg > 0) {
        efPoints.push({ ts, ef: pAvg / hrAvg, started_at: w.started_at });
      }
    }

    const chronicWeekly = load28 / 4;
    const ratio = chronicWeekly > 0 ? load7 / chronicWeekly : 1;
    let badgeText = 'Baseline';
    let badgeKind = 'muted';
    if (cnt28 >= 2 && chronicWeekly > 0) {
      if (ratio < 0.8) { badgeText = `Fresh (${ratio.toFixed(2)}×)`; badgeKind = 'ok'; }
      else if (ratio <= 1.3) { badgeText = `Optimal (${ratio.toFixed(2)}×)`; badgeKind = 'brand'; }
      else { badgeText = `High Strain (${ratio.toFixed(2)}×)`; badgeKind = 'warn'; }
    }
    setBadge(els.trainingReadinessBadge, badgeText, badgeKind);

    const kpis = [
      ['7d Sessions', String(cnt7)],
      ['7d Time', formatDuration(dur7)],
      ['7d Work', kj7 > 0 ? `${Math.round(kj7)} kJ` : '—'],
      ['28d Sessions', String(cnt28)],
      ['28d Time', formatDuration(dur28)],
      ['28d Work', kj28 > 0 ? `${Math.round(kj28)} kJ` : '—'],
    ];
    els.trainingTrendsGrid.innerHTML = '';
    for (const [label, val] of kpis) {
      const box = document.createElement('div');
      box.className = 'workout-stat';
      box.innerHTML = `<div class="workout-stat-label">${label}</div><div class="workout-stat-val">${val}</div>`;
      els.trainingTrendsGrid.appendChild(box);
    }

    if (efPoints.length >= 2) {
      els.trainingEfTrend.hidden = false;
      const chronological = efPoints.slice(0, 14).reverse();
      const latestEF = chronological[chronological.length - 1].ef;
      const prevEF = chronological[chronological.length - 2].ef;
      const delta = latestEF - prevEF;
      els.trainingEfLatest.textContent = `Latest ${latestEF.toFixed(2)} W/bpm (${delta >= 0 ? '+' : ''}${delta.toFixed(2)})`;

      const W = 600, H = 68, px = 12, py = 10;
      const vals = chronological.map((p) => p.ef);
      const minV = Math.min(...vals) * 0.96;
      const maxV = Math.max(...vals) * 1.04;
      const span = Math.max(0.1, maxV - minV);
      const pts = chronological.map((p, i) => {
        const x = px + (i / (chronological.length - 1)) * (W - 2 * px);
        const y = H - py - ((p.ef - minV) / span) * (H - 2 * py);
        return [x, y];
      });
      const d = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
      const dots = pts.map((p, i) => `<circle cx="${p[0].toFixed(1)}" cy="${p[1].toFixed(1)}" r="${i === pts.length - 1 ? 3.5 : 2.5}" fill="var(--brand)" />`).join('');
      els.trainingEfSvg.innerHTML = `<path d="${d}" fill="none" stroke="var(--brand)" stroke-width="2" stroke-linejoin="round" />${dots}`;
    } else {
      els.trainingEfTrend.hidden = true;
    }
  }

  function renderWorkoutDetail(detail) {
    currentWorkoutDetail = detail;
    workoutZoomRange = null;
    const hdr = detail.header || {};
    const sum = detail.summary || {};
    const stats = sum.stats || {};
    const samples = detail.samples || [];

    els.workoutDetailCard.hidden = false;
    els.workoutDetailTitle.textContent = formatDateTime(hdr.started_at);
    const metaParts = [
      `Duration ${formatDuration(sum.duration_s)}`,
      `${sum.sample_count || 0} samples`,
    ];
    if (hdr.hr_device?.name) {
      const bat = hdr.hr_device.battery_pct != null ? ` (Battery ${hdr.hr_device.battery_pct}%)` : '';
      metaParts.push(`${hdr.hr_device.name}${bat}`);
    }
    if (hdr.fan_device?.name) metaParts.push(hdr.fan_device.name);
    if (hdr.curve) {
      metaParts.push(`Curve ${hdr.curve.min_hr}–${hdr.curve.max_hr} bpm → ${hdr.curve.min_speed}–${hdr.curve.max_speed}%`);
    }
    els.workoutDetailMeta.textContent = metaParts.join(' · ');

    const encId = encodeURIComponent(hdr.id);
    els.workoutExportJsonl.href = `/api/workouts/${encId}/export?format=jsonl`;
    els.workoutExportCsv.href = `/api/workouts/${encId}/export?format=csv`;

    const slice = computeSliceStats(samples);
    const statItems = [
      ['Duration', formatDuration(sum.duration_s)],
    ];
    if (stats.power_w && slice && slice.maxPower > 0) {
      statItems.push(['Avg Power', `${Math.round(stats.power_w.avg)} W`]);
      if (slice.np) statItems.push(['Norm Power', `${Math.round(slice.np)} W`]);
      statItems.push(['Max Power', `${Math.round(stats.power_w.max)} W`]);
      if (slice.workKJ != null) statItems.push(['Total Work', `${Math.round(slice.workKJ)} kJ`]);
      if (slice.vi) statItems.push(['Variability', slice.vi.toFixed(2)]);
      if (slice.ef) statItems.push(['Efficiency (EF)', `${slice.ef.toFixed(2)} W/bpm`]);
      if (slice.decouplingPct != null) {
        const sign = slice.decouplingPct >= 0 ? '+' : '';
        statItems.push(['Decoupling', `${sign}${slice.decouplingPct.toFixed(1)}%`]);
      }
      if (slice.avgTorque != null) statItems.push(['Avg Torque', `${slice.avgTorque.toFixed(1)} N·m`]);
    }
    statItems.push(
      ['Avg HR', stats.hr_bpm ? `${Math.round(stats.hr_bpm.avg)} bpm` : '—'],
      ['Max HR', stats.hr_bpm ? `${Math.round(stats.hr_bpm.max)} bpm` : '—'],
    );
    if (slice && slice.hrr60 != null) {
      statItems.push(['HRR (60s)', `-${Math.round(slice.hrr60)} bpm`]);
    }
    if (stats.cadence_rpm && stats.cadence_rpm.max > 0) {
      statItems.push(['Avg Cadence', `${Math.round(stats.cadence_rpm.avg)} rpm`]);
      statItems.push(['Max Cadence', `${Math.round(stats.cadence_rpm.max)} rpm`]);
    }
    statItems.push(
      ['Avg Fan', stats.fan_applied_pct ? `${Math.round(stats.fan_applied_pct.avg)}%` : '—'],
      ['Max Fan', stats.fan_applied_pct ? `${Math.round(stats.fan_applied_pct.max)}%` : '—'],
    );

    els.workoutStatsGrid.innerHTML = '';
    for (const [label, val] of statItems) {
      const box = document.createElement('div');
      box.className = 'workout-stat';
      const l = document.createElement('div');
      l.className = 'workout-stat-label';
      l.textContent = label;
      const v = document.createElement('div');
      v.className = 'workout-stat-val';
      v.textContent = val;
      box.append(l, v);
      els.workoutStatsGrid.appendChild(box);
    }

    // Default to Raw for very short workouts (<60s), otherwise 15s
    const defaultSmooth = samples.length < 60 ? 1 : 15;
    setWorkoutSmoothing(defaultSmooth, false);
    renderWorkoutChartsAndZones();
    loadWorkoutECGSummary(hdr.id);
  }

  function setWorkoutSmoothing(sec, rerender = true) {
    workoutSmoothSec = sec;
    if (els.workoutSmoothGroup) {
      for (const btn of els.workoutSmoothGroup.querySelectorAll('button[data-smooth]')) {
        btn.setAttribute('aria-pressed', String(Number(btn.dataset.smooth) === sec));
      }
    }
    if (rerender && currentWorkoutDetail) {
      renderWorkoutChartsAndZones();
    }
  }

  function smoothSeries(vals, windowSec, skipZero) {
    if (windowSec <= 1 || vals.length < 2) return vals.slice();
    const half = Math.floor(windowSec / 2);
    const out = new Array(vals.length);
    for (let i = 0; i < vals.length; i++) {
      if (skipZero && vals[i] <= 0) {
        out[i] = 0;
        continue;
      }
      const lo = Math.max(0, i - half);
      const hi = Math.min(vals.length - 1, i + half);
      let sum = 0;
      let cnt = 0;
      for (let j = lo; j <= hi; j++) {
        if (skipZero && vals[j] <= 0) continue;
        sum += vals[j];
        cnt++;
      }
      out[i] = cnt > 0 ? sum / cnt : vals[i];
    }
    return out;
  }

  function downsampleBuckets(samples, vals, maxBuckets) {
    const n = samples.length;
    if (n <= maxBuckets) {
      return samples.map((s, i) => ({
        elapsed_s: s.elapsed_s || 0,
        avg: vals[i],
        min: vals[i],
        max: vals[i],
      }));
    }
    const buckets = [];
    const step = n / maxBuckets;
    for (let b = 0; b < maxBuckets; b++) {
      const i0 = Math.floor(b * step);
      const i1 = Math.min(n, Math.floor((b + 1) * step));
      if (i1 <= i0) continue;
      let sum = 0, minV = Infinity, maxV = -Infinity, cnt = 0;
      let tSum = 0;
      for (let i = i0; i < i1; i++) {
        const v = vals[i];
        tSum += samples[i].elapsed_s || 0;
        if (v > 0 || !Number.isNaN(v)) {
          sum += v;
          if (v < minV) minV = v;
          if (v > maxV) maxV = v;
          cnt++;
        }
      }
      buckets.push({
        elapsed_s: tSum / (i1 - i0),
        avg: cnt > 0 ? sum / cnt : 0,
        min: minV === Infinity ? 0 : minV,
        max: maxV === -Infinity ? 0 : maxV,
      });
    }
    return buckets;
  }

  function niceTicks(minVal, maxVal, targetCount = 4) {
    const span = Math.max(1, maxVal - minVal);
    const roughStep = span / Math.max(1, targetCount - 1);
    const mag = Math.pow(10, Math.floor(Math.log10(roughStep)));
    const norm = roughStep / mag;
    let step = mag;
    if (norm > 5) step = 10 * mag;
    else if (norm > 2.5) step = 5 * mag;
    else if (norm > 1.5) step = 2 * mag;
    const start = Math.floor(minVal / step) * step;
    const ticks = [];
    for (let v = start; v <= maxVal + step * 0.01; v += step) {
      if (v >= minVal - step * 0.01) ticks.push(Math.round(v * 100) / 100);
    }
    return ticks;
  }

  function findNearestSampleIndex(samples, targetSec) {
    let lo = 0;
    let hi = samples.length - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if ((samples[mid].elapsed_s || 0) < targetSec) lo = mid + 1;
      else hi = mid;
    }
    if (lo > 0) {
      const dPrev = Math.abs((samples[lo - 1].elapsed_s || 0) - targetSec);
      const dCurr = Math.abs((samples[lo].elapsed_s || 0) - targetSec);
      if (dPrev < dCurr) return lo - 1;
    }
    return lo;
  }

  function renderWorkoutChartsAndZones() {
    const detail = currentWorkoutDetail;
    if (!detail) return;
    const allSamples = detail.samples || [];
    const hdr = detail.header || {};
    const container = els.workoutChartsContainer;
    container.innerHTML = '';

    if (allSamples.length === 0) {
      container.innerHTML = '<div class="muted" style="padding:1.5rem;text-align:center">No samples recorded</div>';
      els.workoutZonesGrid.innerHTML = '';
      return;
    }

    const totalStart = allSamples[0].elapsed_s || 0;
    const totalEnd = Math.max(totalStart + 1, allSamples[allSamples.length - 1].elapsed_s || allSamples.length - 1);
    const isZoomed = Boolean(workoutZoomRange);
    const startSec = isZoomed ? workoutZoomRange[0] : totalStart;
    const endSec = isZoomed ? workoutZoomRange[1] : totalEnd;

    const visibleSamples = isZoomed
      ? allSamples.filter((s) => (s.elapsed_s || 0) >= startSec && (s.elapsed_s || 0) <= endSec)
      : allSamples;

    if (els.workoutResetZoomBtn) {
      els.workoutResetZoomBtn.hidden = !isZoomed;
    }
    if (els.workoutSelectionBar) {
      if (isZoomed && visibleSamples.length > 0) {
        const sl = computeSliceStats(visibleSamples);
        const parts = [`Selected ${formatDuration(startSec)} – ${formatDuration(endSec)} (${formatDuration(sl.durationSec)})`];
        if (sl.avgPower != null && sl.maxPower > 0) {
          parts.push(`Avg ${Math.round(sl.avgPower)} W`);
          if (sl.np) parts.push(`NP ${Math.round(sl.np)} W`);
          parts.push(`Max ${Math.round(sl.maxPower)} W`);
        }
        if (sl.avgHR != null) parts.push(`Avg HR ${Math.round(sl.avgHR)} bpm (Max ${Math.round(sl.maxHR)})`);
        if (sl.avgCadence != null) parts.push(`Avg Cad ${Math.round(sl.avgCadence)} rpm`);
        parts.push(`Avg Fan ${Math.round(sl.avgFan)}%`);
        els.workoutSelectionBar.textContent = parts.join(' · ');
        els.workoutSelectionBar.hidden = false;
      } else {
        els.workoutSelectionBar.hidden = true;
      }
    }

    if (visibleSamples.length === 0) {
      container.innerHTML = '<div class="muted" style="padding:1.5rem;text-align:center">No samples in selected range</div>';
      return;
    }

    const hasPower = allSamples.some((s) => (s.metrics && s.metrics.power_w) > 0);
    const hasHR = allSamples.some((s) => (s.metrics && s.metrics.hr_bpm) > 0);
    const hasEffHR = allSamples.some((s) => (s.metrics && s.metrics.effective_bpm) > 0);
    const hasCadence = allSamples.some((s) => (s.metrics && s.metrics.cadence_rpm) > 0);

    const W = 800;
    const pad = { l: 52, r: 16, t: 10, b: 8 };
    const pw = W - pad.l - pad.r;
    const spanSec = Math.max(1, endSec - startSec);
    const xOf = (sec) => pad.l + ((sec - startSec) / spanSec) * pw;

    const tracks = [];
    if (hasPower) {
      const raw = visibleSamples.map((s) => (s.metrics && s.metrics.power_w) || 0);
      const maxP = Math.max(100, Math.ceil(Math.max(...raw) * 1.08 / 50) * 50);
      const avgP = raw.reduce((a, b) => a + b, 0) / raw.length;
      tracks.push({
        id: 'power',
        title: 'Power',
        unit: 'W',
        color: '#a855f7',
        fillId: 'grad-power',
        height: 132,
        minY: 0,
        maxY: maxP,
        values: smoothSeries(raw, workoutSmoothSec, false),
        rawValues: raw,
        summary: `Avg ${Math.round(avgP)} W · Max ${Math.round(Math.max(...raw))} W`,
        refLines: [{ value: avgP, label: `Avg ${Math.round(avgP)}W`, color: '#a855f7' }],
      });
    }

    if (hasHR) {
      const raw = visibleSamples.map((s) => (s.metrics && s.metrics.hr_bpm) || 0);
      const valid = raw.filter((v) => v > 0);
      const effRaw = hasEffHR ? visibleSamples.map((s) => (s.metrics && s.metrics.effective_bpm) || 0) : null;
      const allVals = effRaw ? valid.concat(effRaw.filter((v) => v > 0)) : valid;
      const minHR = Math.max(40, Math.floor((Math.min(...allVals) - 8) / 10) * 10);
      const maxHR = Math.min(230, Math.ceil((Math.max(...allVals) + 8) / 10) * 10);
      const avgHR = valid.length ? valid.reduce((a, b) => a + b, 0) / valid.length : 0;
      const refLines = [];
      if (hdr.curve) {
        if (hdr.curve.min_hr >= minHR && hdr.curve.min_hr <= maxHR) {
          refLines.push({ value: hdr.curve.min_hr, label: `Entry ${hdr.curve.min_hr}`, color: 'var(--muted)' });
        }
        if (hdr.curve.max_hr >= minHR && hdr.curve.max_hr <= maxHR) {
          refLines.push({ value: hdr.curve.max_hr, label: `Max Fan ${hdr.curve.max_hr}`, color: 'var(--warn)' });
        }
      }
      tracks.push({
        id: 'hr',
        title: 'Heart Rate',
        unit: 'bpm',
        color: 'var(--err)',
        fillId: 'grad-hr',
        height: 140,
        minY: minHR,
        maxY: Math.max(minHR + 10, maxHR),
        values: smoothSeries(raw, workoutSmoothSec, true),
        rawValues: raw,
        overlayValues: effRaw ? smoothSeries(effRaw, Math.min(workoutSmoothSec, 5), true) : null,
        overlayColor: '#fb923c',
        overlayLabel: hdr.curve ? `Eff P${hdr.curve.percentile}` : 'Effective',
        skipZero: true,
        summary: `Avg ${Math.round(avgHR)} bpm · Max ${Math.round(Math.max(...valid))} bpm`,
        refLines,
      });
    }

    if (hasCadence) {
      const raw = visibleSamples.map((s) => (s.metrics && s.metrics.cadence_rpm) || 0);
      const valid = raw.filter((v) => v > 0);
      const maxC = Math.max(100, Math.ceil(Math.max(...raw) * 1.08 / 20) * 20);
      const avgC = valid.length ? valid.reduce((a, b) => a + b, 0) / valid.length : 0;
      tracks.push({
        id: 'cadence',
        title: 'Cadence',
        unit: 'rpm',
        color: 'var(--ok)',
        fillId: 'grad-cadence',
        height: 112,
        minY: 0,
        maxY: maxC,
        values: smoothSeries(raw, workoutSmoothSec, false),
        rawValues: raw,
        summary: `Avg ${Math.round(avgC)} rpm · Max ${Math.round(Math.max(...raw))} rpm`,
        refLines: [],
      });
    }

    {
      const raw = visibleSamples.map((s) => (s.metrics && s.metrics.fan_applied_pct) || 0);
      const avgF = raw.reduce((a, b) => a + b, 0) / raw.length;
      tracks.push({
        id: 'fan',
        title: 'Fan Speed',
        unit: '%',
        color: 'var(--brand)',
        fillId: 'grad-fan',
        height: 112,
        minY: 0,
        maxY: 100,
        values: smoothSeries(raw, Math.min(workoutSmoothSec, 5), false),
        rawValues: raw,
        summary: `Avg ${Math.round(avgF)}% · Max ${Math.round(Math.max(...raw))}%`,
        refLines: [],
      });
    }

    const trackElements = [];
    for (const tr of tracks) {
      const H = tr.height;
      const ph = H - pad.t - pad.b;
      const yRange = Math.max(1, tr.maxY - tr.minY);
      const yOf = (v) => pad.t + ph - ((Math.max(tr.minY, Math.min(tr.maxY, v)) - tr.minY) / yRange) * ph;

      const wrap = document.createElement('div');
      wrap.className = 'workout-track';

      const head = document.createElement('div');
      head.className = 'workout-track-head';
      const titleEl = document.createElement('span');
      titleEl.className = 'workout-track-title';
      titleEl.innerHTML = `<span class="legend-dot" style="background:${tr.color}"></span>${tr.title}`;
      if (tr.overlayValues) {
        const ov = document.createElement('span');
        ov.className = 'workout-track-sub';
        ov.innerHTML = `<span class="legend-dash" style="border-color:${tr.overlayColor}"></span>${tr.overlayLabel}`;
        titleEl.appendChild(ov);
      }
      const sumEl = document.createElement('span');
      sumEl.className = 'workout-track-summary muted';
      sumEl.textContent = tr.summary;
      head.append(titleEl, sumEl);

      const ticks = niceTicks(tr.minY, tr.maxY, 4);
      const gridSvg = ticks.map((tv) => {
        const y = yOf(tv).toFixed(1);
        return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="var(--border)" stroke-dasharray="2 3" opacity="0.7" />
                <text x="${pad.l - 8}" y="${Number(y) + 3.5}" text-anchor="end" fill="var(--muted)" font-size="10.5">${tv}${tr.unit === '%' ? '%' : ''}</text>`;
      }).join('');

      const refSvg = (tr.refLines || []).map((rf) => {
        const y = yOf(rf.value).toFixed(1);
        return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="${rf.color}" stroke-dasharray="4 4" stroke-width="1" opacity="0.65" />
                <text x="${W - pad.r - 4}" y="${Number(y) - 3}" text-anchor="end" fill="${rf.color}" font-size="9.5" opacity="0.85">${rf.label}</text>`;
      }).join('');

      const buckets = downsampleBuckets(visibleSamples, tr.values, 480);
      let lineD = '';
      let areaD = '';
      let envD = '';
      if (buckets.length > 0) {
        const pts = buckets.map((b) => [xOf(b.elapsed_s), yOf(b.avg)]);
        lineD = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
        const baseY = yOf(tr.minY).toFixed(1);
        areaD = `${lineD} L${pts[pts.length - 1][0].toFixed(1)},${baseY} L${pts[0][0].toFixed(1)},${baseY} Z`;

        if (visibleSamples.length > 480) {
          const topPts = buckets.map((b) => `${xOf(b.elapsed_s).toFixed(1)},${yOf(b.max).toFixed(1)}`);
          const botPts = buckets.slice().reverse().map((b) => `${xOf(b.elapsed_s).toFixed(1)},${yOf(b.min).toFixed(1)}`);
          envD = `M${topPts.join(' L')} L${botPts.join(' L')} Z`;
        }
      }

      let overlayPath = '';
      if (tr.overlayValues) {
        const ovBuckets = downsampleBuckets(visibleSamples, tr.overlayValues, 480);
        const ovD = ovBuckets.map((b, i) => `${i === 0 ? 'M' : 'L'}${xOf(b.elapsed_s).toFixed(1)},${yOf(b.avg).toFixed(1)}`).join(' ');
        overlayPath = `<path d="${ovD}" fill="none" stroke="${tr.overlayColor}" stroke-width="1.5" stroke-dasharray="4 3" opacity="0.9" />`;
      }

      const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
      svg.setAttribute('class', 'workout-track-svg');
      svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
      svg.setAttribute('role', 'img');
      svg.setAttribute('aria-label', `${tr.title} chart (${tr.summary})`);
      svg.innerHTML = `
        <defs>
          <linearGradient id="${tr.fillId}" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="${tr.color}" stop-opacity="0.32" />
            <stop offset="100%" stop-color="${tr.color}" stop-opacity="0.03" />
          </linearGradient>
        </defs>
        ${gridSvg}
        ${refSvg}
        ${envD ? `<path d="${envD}" fill="${tr.color}" opacity="0.12" />` : ''}
        ${areaD ? `<path d="${areaD}" fill="url(#${tr.fillId})" />` : ''}
        ${lineD ? `<path d="${lineD}" fill="none" stroke="${tr.color}" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" />` : ''}
        ${overlayPath}
        <rect class="chart-selection-rect" x="${pad.l}" y="${pad.t}" width="0" height="${ph}" fill="var(--brand)" opacity="0.18" hidden />
        <line class="chart-crosshair" x1="0" y1="${pad.t}" x2="0" y2="${H - pad.b}" stroke="var(--text)" stroke-width="1" stroke-dasharray="3 2" opacity="0.6" hidden />
        <circle class="chart-crosshair-dot" cx="0" cy="0" r="3.5" fill="${tr.color}" stroke="var(--surface)" stroke-width="1.5" hidden />
      `;

      wrap.append(head, svg);
      container.appendChild(wrap);
      trackElements.push({
        track: tr,
        svg,
        yOf,
        crosshair: svg.querySelector('.chart-crosshair'),
        dot: svg.querySelector('.chart-crosshair-dot'),
        selRect: svg.querySelector('.chart-selection-rect'),
      });
    }

    // Shared Time Axis
    const axisSvg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    axisSvg.setAttribute('class', 'workout-axis-svg');
    axisSvg.setAttribute('viewBox', `0 0 ${W} 24`);
    axisSvg.setAttribute('aria-hidden', 'true');
    const tickCount = 6;
    let axisHtml = `<line x1="${pad.l}" y1="1" x2="${W - pad.r}" y2="1" stroke="var(--border)" />`;
    for (let i = 0; i <= tickCount; i++) {
      const t = startSec + (i / tickCount) * spanSec;
      const x = xOf(t).toFixed(1);
      const anchor = i === 0 ? 'start' : (i === tickCount ? 'end' : 'middle');
      axisHtml += `<line x1="${x}" y1="1" x2="${x}" y2="5" stroke="var(--border)" />
                   <text x="${x}" y="18" text-anchor="${anchor}" fill="var(--muted)" font-size="10.5">${formatDuration(t)}</text>`;
    }
    axisSvg.innerHTML = axisHtml;
    container.appendChild(axisSvg);

    // Synchronized scrubbing & drag-to-zoom
    let dragStartSec = null;
    let dragCurrentSec = null;

    const clientXToSvgX = (clientX) => {
      const refSvg = trackElements[0]?.svg;
      if (!refSvg) return pad.l;
      const rect = refSvg.getBoundingClientRect();
      if (rect.width <= 0) return pad.l;
      return Math.max(pad.l, Math.min(W - pad.r, ((clientX - rect.left) / rect.width) * W));
    };

    const updateCrosshair = (clientX) => {
      const svgX = clientXToSvgX(clientX);
      const t = startSec + ((svgX - pad.l) / pw) * spanSec;
      const idx = findNearestSampleIndex(visibleSamples, t);
      const s = visibleSamples[idx];
      if (!s) return;
      const snapX = xOf(s.elapsed_s || 0).toFixed(1);

      for (const te of trackElements) {
        te.crosshair.setAttribute('x1', snapX);
        te.crosshair.setAttribute('x2', snapX);
        te.crosshair.removeAttribute('hidden');
        const val = te.track.rawValues[idx] || 0;
        te.dot.setAttribute('cx', snapX);
        te.dot.setAttribute('cy', te.yOf(val).toFixed(1));
        te.dot.removeAttribute('hidden');
      }

      if (els.workoutScrubReadout) {
        const m = s.metrics || {};
        const parts = [`<strong>${formatDuration(s.elapsed_s || 0)}</strong>`];
        if (hasPower) parts.push(`<span style="color:#a855f7">${Math.round(m.power_w || 0)} W</span>`);
        if (hasHR) {
          const eff = m.effective_bpm ? ` (Eff ${Math.round(m.effective_bpm)})` : '';
          parts.push(`<span style="color:var(--err)">${Math.round(m.hr_bpm || 0)} bpm${eff}</span>`);
        }
        if (hasCadence) parts.push(`<span style="color:var(--ok)">${Math.round(m.cadence_rpm || 0)} rpm</span>`);
        parts.push(`<span style="color:var(--brand)">Fan ${Math.round(m.fan_applied_pct || 0)}%</span>`);
        els.workoutScrubReadout.innerHTML = parts.join(' · ');
      }
    };

    const hideCrosshair = () => {
      for (const te of trackElements) {
        te.crosshair.setAttribute('hidden', '');
        te.dot.setAttribute('hidden', '');
      }
      if (els.workoutScrubReadout) {
        els.workoutScrubReadout.textContent = 'Hover to inspect · Drag to zoom';
      }
    };

    container.onpointerdown = (e) => {
      if (e.button !== 0) return;
      const svgX = clientXToSvgX(e.clientX);
      dragStartSec = startSec + ((svgX - pad.l) / pw) * spanSec;
      dragCurrentSec = dragStartSec;
      container.setPointerCapture?.(e.pointerId);
    };

    container.onpointermove = (e) => {
      updateCrosshair(e.clientX);
      if (dragStartSec !== null) {
        const svgX = clientXToSvgX(e.clientX);
        dragCurrentSec = startSec + ((svgX - pad.l) / pw) * spanSec;
        const x0 = xOf(Math.min(dragStartSec, dragCurrentSec));
        const x1 = xOf(Math.max(dragStartSec, dragCurrentSec));
        const w = Math.max(0, x1 - x0);
        for (const te of trackElements) {
          te.selRect.setAttribute('x', x0.toFixed(1));
          te.selRect.setAttribute('width', w.toFixed(1));
          te.selRect.removeAttribute('hidden');
        }
      }
    };

    container.onpointerup = () => {
      if (dragStartSec !== null && dragCurrentSec !== null) {
        const lo = Math.min(dragStartSec, dragCurrentSec);
        const hi = Math.max(dragStartSec, dragCurrentSec);
        for (const te of trackElements) {
          te.selRect.setAttribute('hidden', '');
        }
        dragStartSec = null;
        dragCurrentSec = null;
        if (hi - lo >= 5) {
          workoutZoomRange = [Math.floor(lo), Math.ceil(hi)];
          renderWorkoutChartsAndZones();
        } else if (currentECGSummary && currentECGSummary.has_ecg && currentWorkoutDetail?.header?.id) {
          loadWorkoutECGStrip(currentWorkoutDetail.header.id, Math.max(0, lo - 5));
        }
      }
    };

    container.onpointerleave = () => {
      if (dragStartSec === null) hideCrosshair();
    };

    container.ondblclick = () => {
      if (workoutZoomRange) {
        workoutZoomRange = null;
        renderWorkoutChartsAndZones();
      }
    };

    renderWorkoutZones(allSamples, hdr);
  }

  function buildZoneCard(title, rows, totalCount) {
    const card = document.createElement('section');
    card.className = 'workout-zone-card';
    const h = document.createElement('h3');
    h.className = 'workout-zone-title';
    h.textContent = title;
    card.appendChild(h);

    const list = document.createElement('div');
    list.className = 'workout-zone-list';
    for (const r of rows) {
      const pct = totalCount > 0 ? Math.round((r.count / totalCount) * 100) : 0;
      const row = document.createElement('div');
      row.className = 'workout-zone-row';
      row.innerHTML = `
        <div class="workout-zone-meta">
          <span>${r.label}</span>
          <span class="muted">${formatDuration(r.count)} (${pct}%)</span>
        </div>
        <div class="workout-zone-track">
          <div class="workout-zone-fill" style="width:${pct}%;background:${r.color}"></div>
        </div>
      `;
      list.appendChild(row);
    }
    card.appendChild(list);
    return card;
  }

  function renderWorkoutZones(samples, hdr) {
    const grid = els.workoutZonesGrid;
    if (!grid) return;
    grid.innerHTML = '';

    // HR / Cooling Zones
    const validHRs = samples.map((s) => (s.metrics && s.metrics.hr_bpm) || 0).filter((v) => v > 0);
    if (validHRs.length > 0) {
      let hrBands;
      if (hdr.curve && hdr.curve.max_hr > hdr.curve.min_hr) {
        const minH = hdr.curve.min_hr;
        const maxH = hdr.curve.max_hr;
        const step = (maxH - minH) / 3;
        const b1 = Math.round(minH + step);
        const b2 = Math.round(minH + step * 2);
        hrBands = [
          { label: `Z1 · Below Entry (<${minH} bpm)`, test: (v) => v < minH, color: '#64748b', count: 0 },
          { label: `Z2 · Low Cooling (${minH}–${b1 - 1} bpm)`, test: (v) => v >= minH && v < b1, color: '#38bdf8', count: 0 },
          { label: `Z3 · Mid Cooling (${b1}–${b2 - 1} bpm)`, test: (v) => v >= b1 && v < b2, color: '#34d399', count: 0 },
          { label: `Z4 · High Cooling (${b2}–${maxH - 1} bpm)`, test: (v) => v >= b2 && v < maxH, color: '#f59e0b', count: 0 },
          { label: `Z5 · Max Cooling (≥${maxH} bpm)`, test: (v) => v >= maxH, color: '#ef4444', count: 0 },
        ];
      } else {
        hrBands = [
          { label: 'Z1 · Easy (<115 bpm)', test: (v) => v < 115, color: '#64748b', count: 0 },
          { label: 'Z2 · Endurance (115–134 bpm)', test: (v) => v >= 115 && v < 135, color: '#38bdf8', count: 0 },
          { label: 'Z3 · Tempo (135–154 bpm)', test: (v) => v >= 135 && v < 155, color: '#34d399', count: 0 },
          { label: 'Z4 · Threshold (155–174 bpm)', test: (v) => v >= 155 && v < 175, color: '#f59e0b', count: 0 },
          { label: 'Z5 · Peak (≥175 bpm)', test: (v) => v >= 175, color: '#ef4444', count: 0 },
        ];
      }
      for (const hr of validHRs) {
        const b = hrBands.find((z) => z.test(hr));
        if (b) b.count++;
      }
      grid.appendChild(buildZoneCard('Heart Rate & Cooling Zones', hrBands, validHRs.length));
    }

    // Power Zones
    const hasPower = samples.some((s) => (s.metrics && s.metrics.power_w) > 0);
    if (hasPower) {
      const pBands = [
        { label: 'Z1 · Recovery (<100 W)', test: (v) => v < 100, color: '#64748b', count: 0 },
        { label: 'Z2 · Endurance (100–149 W)', test: (v) => v >= 100 && v < 150, color: '#38bdf8', count: 0 },
        { label: 'Z3 · Tempo (150–199 W)', test: (v) => v >= 150 && v < 200, color: '#34d399', count: 0 },
        { label: 'Z4 · Threshold (200–259 W)', test: (v) => v >= 200 && v < 260, color: '#f59e0b', count: 0 },
        { label: 'Z5 · VO2 / Sprint (≥260 W)', test: (v) => v >= 260, color: '#a855f7', count: 0 },
      ];
      for (const s of samples) {
        const p = (s.metrics && s.metrics.power_w) || 0;
        const b = pBands.find((z) => z.test(p));
        if (b) b.count++;
      }
      grid.appendChild(buildZoneCard('Power Distribution', pBands, samples.length));
    }
  }

  if (els.workoutSmoothGroup) {
    els.workoutSmoothGroup.addEventListener('click', (e) => {
      const btn = e.target.closest('button[data-smooth]');
      if (btn) setWorkoutSmoothing(Number(btn.dataset.smooth));
    });
  }
  if (els.workoutResetZoomBtn) {
    els.workoutResetZoomBtn.addEventListener('click', () => {
      workoutZoomRange = null;
      renderWorkoutChartsAndZones();
    });
  }

  async function loadWorkoutECGSummary(workoutId) {
    currentECGSummary = null;
    if (!els.workoutEcgSection) return;
    els.workoutEcgSection.hidden = true;
    try {
      const res = await fetch(`/api/workouts/${encodeURIComponent(workoutId)}/ecg/summary`);
      if (!res.ok) return;
      const sum = await res.json();
      if (!sum.has_ecg || selectedWorkoutId !== workoutId) return;
      currentECGSummary = sum;
      renderWorkoutECGSummary(workoutId, sum);
    } catch {
      // Ignore ECG summary errors for workouts without ECG
    }
  }

  function renderWorkoutECGSummary(workoutId, sum) {
    els.workoutEcgSection.hidden = false;
    const items = [
      ['Detected Beats', sum.beat_count ? sum.beat_count.toLocaleString() : '—'],
      ['Median R-R', sum.median_rr_ms ? `${Math.round(sum.median_rr_ms)} ms` : '—'],
      ['RMSSD (HRV)', sum.rmssd_ms ? `${sum.rmssd_ms.toFixed(1)} ms` : '—'],
      ['SDNN', sum.sdnn_ms ? `${sum.sdnn_ms.toFixed(1)} ms` : '—'],
      ['pNN50', sum.pnn50_pct ? `${sum.pnn50_pct.toFixed(1)}%` : '—'],
      ['Irregular Beats', String((sum.irregular_beats || []).length)],
    ];
    els.workoutEcgStats.innerHTML = '';
    for (const [label, val] of items) {
      const box = document.createElement('div');
      box.className = 'workout-stat';
      box.innerHTML = `<div class="workout-stat-label">${label}</div><div class="workout-stat-val">${val}</div>`;
      els.workoutEcgStats.appendChild(box);
    }

    const bookmarks = [];
    if (sum.peak_hr_bpm > 0) {
      bookmarks.push({
        label: `Peak HR · ${formatDuration(sum.peak_hr_s)} (${Math.round(sum.peak_hr_bpm)} bpm)`,
        start: Math.max(0, sum.peak_hr_s - 5),
        warn: false,
      });
    }
    if (sum.peak_power_w > 0) {
      bookmarks.push({
        label: `Peak Power · ${formatDuration(sum.peak_power_s)} (${Math.round(sum.peak_power_w)} W)`,
        start: Math.max(0, sum.peak_power_s - 5),
        warn: false,
      });
    }
    if (sum.duration_s > 15) {
      bookmarks.push({
        label: `Cooldown · ${formatDuration(Math.max(0, sum.duration_s - 10))}`,
        start: Math.max(0, sum.duration_s - 10),
        warn: false,
      });
    }
    for (const ib of (sum.irregular_beats || []).slice(0, 8)) {
      const tag = ib.kind === 'premature_with_pause' ? 'Premature+Pause' : 'R-R Outlier';
      bookmarks.push({
        label: `${tag} · ${formatDuration(ib.elapsed_s)} (${Math.round(ib.rr_ms)} vs ${Math.round(ib.local_median_ms)} ms)`,
        start: Math.max(0, ib.elapsed_s - 5),
        warn: true,
      });
    }

    els.workoutEcgBookmarks.innerHTML = '';
    bookmarks.forEach((bm, idx) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = `ecg-chip${bm.warn ? ' ecg-chip-warn' : ''}`;
      btn.setAttribute('aria-pressed', String(idx === 0));
      btn.textContent = bm.label;
      btn.addEventListener('click', () => {
        for (const child of els.workoutEcgBookmarks.children) {
          child.setAttribute('aria-pressed', 'false');
        }
        btn.setAttribute('aria-pressed', 'true');
        loadWorkoutECGStrip(workoutId, bm.start);
      });
      els.workoutEcgBookmarks.appendChild(btn);
    });

    const initialStart = bookmarks.length > 0 ? bookmarks[0].start : 0;
    loadWorkoutECGStrip(workoutId, initialStart);
  }

  async function loadWorkoutECGStrip(workoutId, startSec) {
    try {
      const res = await fetch(`/api/workouts/${encodeURIComponent(workoutId)}/ecg/strip?start_s=${encodeURIComponent(startSec.toFixed(1))}&duration_s=10`);
      if (!res.ok) return;
      const strip = await res.json();
      if (selectedWorkoutId !== workoutId) return;
      currentECGStripStart = strip.start_s || 0;
      drawWorkoutECGStrip(strip);
    } catch {
      // Ignore strip load errors
    }
  }

  function drawWorkoutECGStrip(strip) {
    const canvas = els.workoutEcgCanvas;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    const W = canvas.width;
    const H = canvas.height;
    ctx.clearRect(0, 0, W, H);

    const vals = strip.values || [];
    const dur = Math.max(1, strip.duration_s || 10);
    if (els.workoutEcgStripLabel) {
      els.workoutEcgStripLabel.textContent = `${formatDuration(strip.start_s)} – ${formatDuration(strip.start_s + dur)} (${dur.toFixed(0)}s · ${strip.sample_rate_hz || 130} Hz)`;
    }
    if (els.workoutEcgPrevBtn) els.workoutEcgPrevBtn.disabled = strip.start_s <= 0.1;
    if (els.workoutEcgNextBtn) els.workoutEcgNextBtn.disabled = strip.start_s + dur >= (strip.total_duration_s || 0) - 0.1;

    // Subtle clinical-style grid: minor 200ms vertical, major 1s vertical
    ctx.lineWidth = 1;
    for (let t = 0.2; t < dur; t += 0.2) {
      const x = (t / dur) * W;
      const isMajor = Math.abs(t - Math.round(t)) < 0.01;
      ctx.strokeStyle = isMajor ? 'rgba(45, 212, 191, 0.22)' : 'rgba(45, 212, 191, 0.08)';
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, H);
      ctx.stroke();
    }
    for (let y = 44; y < H; y += 44) {
      ctx.strokeStyle = 'rgba(45, 212, 191, 0.08)';
      ctx.beginPath();
      ctx.moveTo(0, y);
      ctx.lineTo(W, y);
      ctx.stroke();
    }

    if (vals.length < 2) return;

    let minV = Infinity, maxV = -Infinity;
    for (let i = 0; i < vals.length; i++) {
      if (vals[i] < minV) minV = vals[i];
      if (vals[i] > maxV) maxV = vals[i];
    }
    const span = Math.max(300, maxV - minV);
    const padV = span * 0.16;
    const lo = minV - padV;
    const hi = maxV + padV;
    const yOf = (v) => H - ((v - lo) / (hi - lo)) * H;

    // Waveform
    ctx.strokeStyle = '#34d399';
    ctx.lineWidth = 1.8;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    for (let i = 0; i < vals.length; i++) {
      const x = (i / (vals.length - 1)) * W;
      const y = yOf(vals[i]);
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.stroke();

    // R-peak markers & beat-to-beat annotations
    ctx.font = '600 11px system-ui, -apple-system, sans-serif';
    ctx.textAlign = 'center';
    for (const pk of (strip.peaks || [])) {
      const x = (pk.offset_s / dur) * W;
      const y = yOf(vals[pk.sample_idx] || 0);
      const color = pk.irregular ? '#f85149' : '#38bdf8';

      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.arc(x, y, pk.irregular ? 4.5 : 3, 0, Math.PI * 2);
      ctx.fill();

      if (pk.rr_ms > 0) {
        const label = pk.irregular ? `${Math.round(pk.rr_ms)}ms!` : `${Math.round(pk.instant_bpm)}`;
        ctx.fillStyle = color;
        ctx.fillText(label, Math.max(18, Math.min(W - 18, x)), 14);
      }
    }
  }

  if (els.workoutEcgPrevBtn) {
    els.workoutEcgPrevBtn.addEventListener('click', () => {
      if (selectedWorkoutId) loadWorkoutECGStrip(selectedWorkoutId, Math.max(0, currentECGStripStart - 10));
    });
  }
  if (els.workoutEcgNextBtn) {
    els.workoutEcgNextBtn.addEventListener('click', () => {
      if (selectedWorkoutId) loadWorkoutECGStrip(selectedWorkoutId, currentECGStripStart + 10);
    });
  }

  els.tabLiveBtn.addEventListener('click', () => switchTab('live'));
  els.tabWorkoutsBtn.addEventListener('click', () => switchTab('workouts'));
  els.refreshWorkoutsBtn.addEventListener('click', () => loadWorkouts());
  els.workoutDeleteBtn.addEventListener('click', async () => {
    if (!selectedWorkoutId) return;
    try {
      const res = await fetch(`/api/workouts/${encodeURIComponent(selectedWorkoutId)}`, { method: 'DELETE' });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      selectedWorkoutId = null;
      await loadWorkouts();
    } catch (err) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = `Delete workout: ${err.message}`;
    }
  });

  // Initial fetch + SSE stream
  fetch('/api/state')
    .then((r) => r.json())
    .then(render)
    .catch(() => {});

  const es = new EventSource('/api/events');
  es.onopen = () => setBadge(els.connBadge, 'Live', 'ok');
  es.onerror = () => setBadge(els.connBadge, 'Reconnecting…', 'warn');
  es.onmessage = (ev) => {
    try {
      render(JSON.parse(ev.data));
    } catch {
      // Ignore malformed frame
    }
  };

  function scheduleEKGDraw() {
    if (ekgDrawScheduled) return;
    ekgDrawScheduled = true;
    requestAnimationFrame(() => {
      ekgDrawScheduled = false;
      drawEKG();
    });
  }

  function drawEKG() {
    const canvas = els.ekgCanvas;
    if (!canvas) return;
    const dpr = Math.max(1, window.devicePixelRatio || 1);
    const W = canvas.clientWidth || 960;
    const H = canvas.clientHeight || 180;
    const targetW = Math.round(W * dpr);
    const targetH = Math.round(H * dpr);
    if (canvas.width !== targetW || canvas.height !== targetH) {
      canvas.width = targetW;
      canvas.height = targetH;
    }
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);

    // Subtle ECG grid
    ctx.strokeStyle = 'rgba(45, 212, 191, 0.10)';
    ctx.lineWidth = 1;
    const step = 36;
    for (let x = step; x < W; x += step) {
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, H);
      ctx.stroke();
    }
    for (let y = step; y < H; y += step) {
      ctx.beginPath();
      ctx.moveTo(0, y);
      ctx.lineTo(W, y);
      ctx.stroke();
    }

    if (ekgBuffer.length < 2) return;

    let minV = Infinity;
    let maxV = -Infinity;
    for (let i = 0; i < ekgBuffer.length; i++) {
      if (ekgBuffer[i] < minV) minV = ekgBuffer[i];
      if (ekgBuffer[i] > maxV) maxV = ekgBuffer[i];
    }
    const span = Math.max(200, maxV - minV);
    const pad = span * 0.12;
    const lo = minV - pad;
    const hi = maxV + pad;
    const windowSamples = ekgWindowSamples();

    ctx.strokeStyle = '#34d399';
    ctx.lineWidth = 2;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    for (let i = 0; i < ekgBuffer.length; i++) {
      const x = (i / (windowSamples - 1)) * W;
      const y = H - ((ekgBuffer[i] - lo) / (hi - lo)) * H;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.stroke();

    if (els.ekgMeta) {
      els.ekgMeta.textContent = `${ekgSampleRate} Hz · range ${Math.round(minV)}..${Math.round(maxV)} µV`;
    }
  }

  window.addEventListener('resize', () => {
    if (els.ekgCard && !els.ekgCard.hidden) {
      scheduleEKGDraw();
    }
  });

  const ekgES = new EventSource('/api/ekg');
  ekgES.addEventListener('ekg', (ev) => {
    try {
      const pkt = JSON.parse(ev.data);
      if (pkt.sample_rate > 0) ekgSampleRate = pkt.sample_rate;
      if (Array.isArray(pkt.samples) && pkt.samples.length > 0) {
        for (let i = 0; i < pkt.samples.length; i++) {
          ekgBuffer.push(pkt.samples[i]);
        }
        const windowSamples = ekgWindowSamples();
        if (ekgBuffer.length > windowSamples) {
          ekgBuffer.splice(0, ekgBuffer.length - windowSamples);
        }
        if (els.ekgCard && els.ekgCard.hidden) {
          els.ekgCard.hidden = false;
        }
        scheduleEKGDraw();
      }
    } catch {
      // Ignore malformed EKG frame
    }
  });
})();
