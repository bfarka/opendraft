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
    workoutDetailCard: $('workout-detail-card'),
    workoutDetailTitle: $('workout-detail-title'),
    workoutDetailMeta: $('workout-detail-meta'),
    workoutExportJsonl: $('workout-export-jsonl'),
    workoutExportCsv: $('workout-export-csv'),
    workoutDeleteBtn: $('workout-delete-btn'),
    workoutStatsGrid: $('workout-stats-grid'),
    workoutChartSvg: $('workout-chart-svg'),
    ekgCard: $('ekg-card'),
    ekgMeta: $('ekg-meta'),
    ekgCanvas: $('ekg-canvas'),
  };

  let latestState = null;
  let sliderDragging = false;
  let curveInitialized = false;
  let selectedScanTransport = 'all';
  let selectedWorkoutId = null;
  const EKG_WINDOW_SAMPLES = 520; // ~4s at 130 Hz
  const ekgBuffer = [];
  let ekgSampleRate = 130;
  let ekgDrawScheduled = false;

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

    const errText = st.last_err || st.err_msg || '';
    if (errText) {
      els.alertBanner.hidden = false;
      els.alertBanner.textContent = errText;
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

  function renderWorkoutDetail(detail) {
    const hdr = detail.header || {};
    const sum = detail.summary || {};
    const stats = sum.stats || {};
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
    els.workoutDetailMeta.textContent = metaParts.join(' · ');

    const encId = encodeURIComponent(hdr.id);
    els.workoutExportJsonl.href = `/api/workouts/${encId}/export?format=jsonl`;
    els.workoutExportCsv.href = `/api/workouts/${encId}/export?format=csv`;

    const statItems = [
      ['Duration', formatDuration(sum.duration_s)],
      ['Avg HR', stats.hr_bpm ? `${Math.round(stats.hr_bpm.avg)} bpm` : '—'],
      ['Max HR', stats.hr_bpm ? `${Math.round(stats.hr_bpm.max)} bpm` : '—'],
      ['Avg Fan', stats.fan_applied_pct ? `${Math.round(stats.fan_applied_pct.avg)}%` : '—'],
      ['Max Fan', stats.fan_applied_pct ? `${Math.round(stats.fan_applied_pct.max)}%` : '—'],
    ];
    if (stats.power_w) {
      statItems.push(['Avg Power', `${Math.round(stats.power_w.avg)} W`]);
      statItems.push(['Max Power', `${Math.round(stats.power_w.max)} W`]);
    }
    if (stats.cadence_rpm) {
      statItems.push(['Avg Cadence', `${Math.round(stats.cadence_rpm.avg)} rpm`]);
    }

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

    renderWorkoutChart(detail.samples || []);
  }

  function renderWorkoutChart(samples) {
    const svg = els.workoutChartSvg;
    const W = 640;
    const H = 240;
    const pad = { l: 42, r: 42, t: 16, b: 28 };
    const pw = W - pad.l - pad.r;
    const ph = H - pad.t - pad.b;

    if (!samples || samples.length === 0) {
      svg.innerHTML = `<text x="${W / 2}" y="${H / 2}" text-anchor="middle" fill="var(--muted)" font-size="13">No samples recorded</text>`;
      return;
    }

    const hrs = samples.map((s) => (s.metrics && s.metrics.hr_bpm) || 0);
    const fans = samples.map((s) => (s.metrics && s.metrics.fan_applied_pct) || 0);
    const powers = samples.map((s) => (s.metrics && s.metrics.power_w) || 0);
    const cadences = samples.map((s) => (s.metrics && s.metrics.cadence_rpm) || 0);
    const validHrs = hrs.filter((v) => v > 0);
    const validPowers = powers.filter((v) => v > 0);
    const validCadences = cadences.filter((v) => v > 0);
    const minHR = validHrs.length ? Math.max(40, Math.min(...validHrs) - 10) : 60;
    const maxHR = validHrs.length ? Math.min(230, Math.max(...validHrs) + 10) : 180;
    const hrRange = Math.max(10, maxHR - minHR);
    const maxPower = validPowers.length ? Math.max(100, Math.ceil(Math.max(...validPowers) / 50) * 50) : 400;
    const maxCadence = validCadences.length ? Math.max(100, Math.ceil(Math.max(...validCadences) / 20) * 20) : 120;

    const maxElapsed = Math.max(1, samples[samples.length - 1].elapsed_s || samples.length - 1);
    const xOf = (s) => pad.l + ((s.elapsed_s || 0) / maxElapsed) * pw;
    const yHR = (bpm) => pad.t + ph - ((Math.max(minHR, Math.min(maxHR, bpm)) - minHR) / hrRange) * ph;
    const yFan = (pct) => pad.t + ph - (Math.max(0, Math.min(100, pct)) / 100) * ph;
    const yPower = (w) => pad.t + ph - (Math.max(0, Math.min(maxPower, w)) / maxPower) * ph;
    const yCadence = (rpm) => pad.t + ph - (Math.max(0, Math.min(maxCadence, rpm)) / maxCadence) * ph;

    const grid = [0, 50, 100].map((pct) => {
      const y = yFan(pct).toFixed(1);
      const hrTick = Math.round(minHR + (pct / 100) * hrRange);
      return `<line x1="${pad.l}" y1="${y}" x2="${W - pad.r}" y2="${y}" stroke="var(--border)" stroke-dasharray="3 3" />
              <text x="${pad.l - 6}" y="${Number(y) + 4}" text-anchor="end" fill="var(--err)" font-size="11">${hrTick}</text>
              <text x="${W - pad.r + 6}" y="${Number(y) + 4}" text-anchor="start" fill="var(--brand)" font-size="11">${pct}%</text>`;
    }).join('');

    const fanPath = samples.map((s, i) => `${i === 0 ? 'M' : 'L'}${xOf(s).toFixed(1)},${yFan(fans[i]).toFixed(1)}`).join(' ');

    const buildSegmentedPaths = (vals, yFn, color, width) => {
      const segs = [];
      let seg = [];
      for (let i = 0; i < samples.length; i++) {
        if (vals[i] > 0) {
          seg.push([xOf(samples[i]), yFn(vals[i])]);
        } else if (seg.length > 0) {
          segs.push(seg);
          seg = [];
        }
      }
      if (seg.length > 0) segs.push(seg);
      return segs.map((pts) => {
        const d = pts.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
        return `<path d="${d}" fill="none" stroke="${color}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round" />`;
      }).join('');
    };

    const hrPaths = buildSegmentedPaths(hrs, yHR, 'var(--err)', '2.2');
    const powerPaths = validPowers.length ? buildSegmentedPaths(powers, yPower, 'var(--warn)', '1.8') : '';
    const cadencePaths = validCadences.length ? buildSegmentedPaths(cadences, yCadence, 'var(--ok)', '1.6') : '';

    const legendItems = [
      { label: 'HR (bpm)', color: 'var(--err)' },
      { label: 'Fan (%)', color: 'var(--brand)' },
    ];
    if (validPowers.length) legendItems.push({ label: `Power (0–${maxPower}W)`, color: 'var(--warn)' });
    if (validCadences.length) legendItems.push({ label: `Cadence (0–${maxCadence}rpm)`, color: 'var(--ok)' });
    const legend = legendItems.map((it, idx) => {
      const lx = pad.l + idx * 125;
      return `<rect x="${lx}" y="3" width="10" height="3" rx="1.5" fill="${it.color}" />
              <text x="${lx + 14}" y="8" fill="var(--muted)" font-size="10">${it.label}</text>`;
    }).join('');

    svg.innerHTML = `${grid}
      ${legend}
      <path d="${fanPath}" fill="none" stroke="var(--brand)" stroke-width="2" opacity="0.85" stroke-linejoin="round" />
      ${powerPaths}
      ${cadencePaths}
      ${hrPaths}
      <text x="${pad.l}" y="${H - 6}" fill="var(--muted)" font-size="11">0:00</text>
      <text x="${W - pad.r}" y="${H - 6}" text-anchor="end" fill="var(--muted)" font-size="11">${formatDuration(maxElapsed)}</text>`;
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
    const ctx = canvas.getContext('2d');
    const W = canvas.width;
    const H = canvas.height;
    ctx.clearRect(0, 0, W, H);

    // Subtle ECG grid
    ctx.strokeStyle = 'rgba(45, 212, 191, 0.10)';
    ctx.lineWidth = 1;
    const step = 40;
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

    ctx.strokeStyle = '#34d399';
    ctx.lineWidth = 2;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    for (let i = 0; i < ekgBuffer.length; i++) {
      const x = (i / (EKG_WINDOW_SAMPLES - 1)) * W;
      const y = H - ((ekgBuffer[i] - lo) / (hi - lo)) * H;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.stroke();

    if (els.ekgMeta) {
      els.ekgMeta.textContent = `${ekgSampleRate} Hz · range ${Math.round(minV)}..${Math.round(maxV)} µV`;
    }
  }

  const ekgES = new EventSource('/api/ekg');
  ekgES.addEventListener('ekg', (ev) => {
    try {
      const pkt = JSON.parse(ev.data);
      if (pkt.sample_rate > 0) ekgSampleRate = pkt.sample_rate;
      if (Array.isArray(pkt.samples) && pkt.samples.length > 0) {
        for (let i = 0; i < pkt.samples.length; i++) {
          ekgBuffer.push(pkt.samples[i]);
        }
        if (ekgBuffer.length > EKG_WINDOW_SAMPLES) {
          ekgBuffer.splice(0, ekgBuffer.length - EKG_WINDOW_SAMPLES);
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
