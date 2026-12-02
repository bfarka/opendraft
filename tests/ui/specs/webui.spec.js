import { expect, test } from '@playwright/test';

test.describe('opendraft WebUI', () => {
  let consoleErrors = [];
  let pageErrors = [];
  let allowBadRequestConsole = false;

  test.beforeEach(async ({ page }) => {
    consoleErrors = [];
    pageErrors = [];
    allowBadRequestConsole = false;
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        if (allowBadRequestConsole && msg.text().includes('status of 400')) {
          return;
        }
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => {
      pageErrors.push(err.message);
    });

    await page.goto('/');
    await expect(page.locator('#conn-badge')).toHaveText('Live');
  });

  test.afterEach(() => {
    expect(pageErrors, 'unexpected uncaught page errors').toEqual([]);
    expect(consoleErrors, 'unexpected console.error messages').toEqual([]);
  });

  test('renders live SSE state, mock devices, version, and SVG charts', async ({ page }) => {
    await expect(page).toHaveTitle(/opendraft/);
    await expect(page.locator('#app-version')).not.toBeEmpty();

    await expect(page.locator('#hr-conn-badge')).toHaveText('Connected');
    await expect(page.locator('#hr-device-name')).not.toHaveText('None selected');
    await expect(page.locator('#fan-device-name')).not.toHaveText('None selected');

    // Mock HR emits BPM readings via SSE
    await expect(page.locator('#live-bpm')).toHaveText(/^\d+$/);
    await expect(page.locator('#eff-bpm')).toHaveText(/^\d+$/);

    // Charts should render SVG geometry
    await expect(page.locator('#history-svg path')).toHaveCount(1);
    await expect(page.locator('#curve-svg path')).toHaveCount(2);
  });

  test('toggles fan running state with Start/Stop button', async ({ page }) => {
    const toggleBtn = page.locator('#toggle-run-btn');
    const runBadge = page.locator('#run-badge');

    const initialRunning = (await runBadge.textContent()) === 'RUNNING';
    if (initialRunning) {
      await toggleBtn.click();
      await expect(runBadge).toHaveText('STOPPED');
      await expect(toggleBtn).toHaveText('Start Fan');
    }

    await toggleBtn.click();
    await expect(runBadge).toHaveText('RUNNING');
    await expect(toggleBtn).toHaveText('Stop Fan');

    await toggleBtn.click();
    await expect(runBadge).toHaveText('STOPPED');
    await expect(toggleBtn).toHaveText('Start Fan');
  });

  test('switches between Auto and Manual modes and adjusts manual speed', async ({ page }) => {
    const modeBadge = page.locator('#mode-badge');
    const autoBtn = page.locator('#mode-auto-btn');
    const manualBtn = page.locator('#mode-manual-btn');

    await manualBtn.click();
    await expect(modeBadge).toHaveText('MANUAL');
    await expect(manualBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(autoBtn).toHaveAttribute('aria-pressed', 'false');

    // Set manual speed to 40% via slider change event
    const slider = page.locator('#manual-slider');
    await slider.fill('40');
    await slider.dispatchEvent('change');
    await expect(page.locator('#target-speed')).toHaveText('40%');
    await expect(page.locator('#manual-slider-val')).toHaveText('40%');

    // Step +10% and -10%
    await page.locator('#speed-up-btn').click();
    await expect(page.locator('#target-speed')).toHaveText('50%');

    await page.locator('#speed-down-btn').click();
    await expect(page.locator('#target-speed')).toHaveText('40%');

    // Return to AUTO mode
    await autoBtn.click();
    await expect(modeBadge).toHaveText('AUTO');
    await expect(autoBtn).toHaveAttribute('aria-pressed', 'true');
  });

  test('saves curve & window settings and persists across reload', async ({ page }) => {
    await page.locator('#cfg-min-hr').fill('115');
    await page.locator('#cfg-min-speed').fill('20');
    await page.locator('#cfg-max-hr').fill('175');
    await page.locator('#cfg-max-speed').fill('95');
    await page.locator('#cfg-window').fill('90');
    await page.locator('#cfg-percentile').fill('75');

    await page.locator('#curve-form button[type="submit"]').click();
    await expect(page.locator('#save-status')).toHaveText('Saved');
    await expect(page.locator('#history-meta')).toHaveText('90s window');

    // Reload and verify persistence from temp config file
    await page.reload();
    await expect(page.locator('#conn-badge')).toHaveText('Live');
    await expect(page.locator('#cfg-min-hr')).toHaveValue('115');
    await expect(page.locator('#cfg-min-speed')).toHaveValue('20');
    await expect(page.locator('#cfg-max-hr')).toHaveValue('175');
    await expect(page.locator('#cfg-max-speed')).toHaveValue('95');
    await expect(page.locator('#cfg-window')).toHaveValue('90');
    await expect(page.locator('#cfg-percentile')).toHaveValue('75');
  });

  test('validates and saves curve via Thresholds modal dialog', async ({ page }) => {
    allowBadRequestConsole = true;
    await page.locator('#open-thresholds-btn').click();
    const dialog = page.locator('#thresholds-dialog');
    await expect(dialog).toBeVisible();

    // Invalid: min_hr >= max_hr
    await page.locator('#dlg-min-hr').fill('180');
    await page.locator('#dlg-max-hr').fill('160');
    await page.locator('#save-thresholds-btn').click();
    await expect(page.locator('#dlg-error')).not.toBeEmpty();
    await expect(dialog).toBeVisible();

    // Valid values
    await page.locator('#dlg-min-hr').fill('120');
    await page.locator('#dlg-min-speed').fill('15');
    await page.locator('#dlg-max-hr').fill('180');
    await page.locator('#dlg-max-speed').fill('100');
    await page.locator('#dlg-window').fill('120');
    await page.locator('#dlg-percentile').fill('80');
    await page.locator('#save-thresholds-btn').click();

    await expect(dialog).toBeHidden();
    await expect(page.locator('#cfg-min-hr')).toHaveValue('120');
    await expect(page.locator('#history-meta')).toHaveText('120s window');
  });

  test('opens Device Discovery modal, scans mock devices, and closes cleanly', async ({ page }) => {
    await page.locator('#open-devices-btn').click();
    const dialog = page.locator('#devices-dialog');
    await expect(dialog).toBeVisible();

    // Transport selector should default to All and allow switching to Bluetooth / ANT+
    const antBtn = page.locator('#scan-transport-ant');
    await expect(page.locator('#scan-transport-all')).toHaveAttribute('aria-pressed', 'true');
    await antBtn.click();
    await expect(antBtn).toHaveAttribute('aria-pressed', 'true');
    await page.locator('#scan-transport-all').click();

    // Trigger scan if not already auto-started
    const scanBtn = page.locator('#scan-devices-btn');
    if (await scanBtn.isEnabled()) {
      await scanBtn.click();
    }

    // Mock HR (TICKR + Polar H10), Smart Trainer, and Shelly devices should appear
    await expect(page.locator('#disc-hr-list .discovery-item')).toHaveCount(2);
    await expect(page.locator('#disc-trainer-list .discovery-item')).toHaveCount(1);
    await expect(page.locator('#disc-fan-list .discovery-item')).toHaveCount(1);

    await page.locator('#close-devices-btn').click();
    await expect(dialog).toBeHidden();
  });

  test('has no horizontal overflow on desktop and mobile viewports', async ({ page }) => {
    for (const viewport of [
      { width: 1280, height: 800 },
      { width: 390, height: 844 },
    ]) {
      await page.setViewportSize(viewport);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow, `horizontal overflow at ${viewport.width}x${viewport.height}`).toBe(false);
    }
  });

  test('renders stacked Strava/Garmin-style workout charts, KPIs, smoothing, and zones', async ({ page }) => {
    const samples = Array.from({ length: 120 }, (_, i) => ({
      type: 'sample',
      ts: new Date(Date.UTC(2026, 11, 2, 17, 41, 54 + i)).toISOString(),
      elapsed_s: i,
      mode: 'AUTO',
      hr_connected: true,
      metrics: {
        hr_bpm: 115 + Math.round(20 * Math.sin(i / 20)),
        effective_bpm: 120 + Math.round(15 * Math.sin(i / 20)),
        power_w: 140 + Math.round(60 * Math.sin(i / 15)),
        cadence_rpm: 82 + Math.round(10 * Math.cos(i / 18)),
        fan_applied_pct: 20 + Math.round(30 * Math.max(0, Math.sin(i / 20))),
        fan_target_pct: 20 + Math.round(30 * Math.max(0, Math.sin(i / 20))),
      },
    }));

    const workoutId = '2026-12-02T17-41-54Z_mock01';
    await page.route('**/api/workouts', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          workouts: [{
            id: workoutId,
            started_at: '2026-12-02T17:41:54Z',
            ended_at: '2026-12-02T17:43:53Z',
            duration_s: 119,
            sample_count: samples.length,
            hr_device: { id: 'ble:1', name: 'Polar H10', battery_pct: 70 },
            fan_device: { id: 'shelly-1', name: 'Shelly Fan' },
            stats: {
              hr_bpm: { min: 95, max: 135, avg: 118, count: 120 },
              power_w: { min: 80, max: 200, avg: 142, count: 120 },
              cadence_rpm: { min: 72, max: 92, avg: 82, count: 120 },
              fan_applied_pct: { min: 20, max: 50, avg: 30, count: 120 },
            },
          }],
        }),
      });
    });

    await page.route(`**/api/workouts/${workoutId}`, async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          header: {
            type: 'header',
            schema_version: 1,
            id: workoutId,
            started_at: '2026-12-02T17:41:54Z',
            hr_device: { id: 'ble:1', name: 'Polar H10', battery_pct: 70 },
            fan_device: { id: 'shelly-1', name: 'Shelly Fan' },
            curve: { min_hr: 120, max_hr: 155, min_speed: 15, max_speed: 100, window_seconds: 120, percentile: 80 },
          },
          summary: {
            type: 'summary',
            ended_at: '2026-12-02T17:43:53Z',
            duration_s: 119,
            sample_count: samples.length,
            stats: {
              hr_bpm: { min: 95, max: 135, avg: 118, count: 120 },
              power_w: { min: 80, max: 200, avg: 142, count: 120 },
              cadence_rpm: { min: 72, max: 92, avg: 82, count: 120 },
              fan_applied_pct: { min: 20, max: 50, avg: 30, count: 120 },
            },
          },
          samples,
        }),
      });
    });

    await page.route(`**/api/workouts/${workoutId}/ecg/summary`, async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          has_ecg: true,
          sample_rate_hz: 130,
          total_samples: 15600,
          duration_s: 120,
          beat_count: 236,
          median_rr_ms: 508,
          rmssd_ms: 24.5,
          sdnn_ms: 38.2,
          pnn50_pct: 8.4,
          peak_hr_s: 31,
          peak_hr_bpm: 135,
          peak_power_s: 24,
          peak_power_w: 200,
          irregular_beats: [{
            elapsed_s: 62.4,
            rr_ms: 315,
            local_median_ms: 510,
            next_rr_ms: 690,
            ratio: 0.618,
            kind: 'premature_with_pause',
          }],
          hrv_timeline: [],
        }),
      });
    });

    await page.route(`**/api/workouts/${workoutId}/ecg/strip*`, async (route) => {
      const vals = Array.from({ length: 1300 }, (_, i) => (i % 65 === 30 ? 750 : Math.sin(i / 5) * 40));
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          start_s: 26,
          duration_s: 10,
          total_duration_s: 120,
          sample_rate_hz: 130,
          values: vals,
          peaks: [
            { offset_s: 1.0, sample_idx: 130, rr_ms: 508, instant_bpm: 118, irregular: false },
            { offset_s: 1.32, sample_idx: 171, rr_ms: 315, instant_bpm: 190, irregular: true },
          ],
        }),
      });
    });

    await page.locator('#tab-workouts-btn').click();
    await expect(page.locator('#workout-detail-card')).toBeVisible();

    // 4 stacked tracks: Power, Heart Rate, Cadence, Fan Speed
    await expect(page.locator('#workout-charts-container .workout-track')).toHaveCount(4);
    await expect(page.locator('#workout-charts-container .workout-axis-svg')).toHaveCount(1);

    // Enhanced KPIs including Norm Power, Total Work, Efficiency, Torque, HRR
    await expect(page.locator('#training-trends-card')).toBeVisible();
    await expect(page.locator('#workout-stats-grid')).toContainText('Norm Power');
    await expect(page.locator('#workout-stats-grid')).toContainText('Total Work');
    await expect(page.locator('#workout-stats-grid')).toContainText('Efficiency (EF)');
    await expect(page.locator('#workout-stats-grid')).toContainText('Avg Torque');
    await expect(page.locator('#workout-stats-grid')).toContainText('HRR (60s)');

    // Zone distribution cards: HR & Cooling Zones + Power Distribution
    await expect(page.locator('#workout-zones-grid .workout-zone-card')).toHaveCount(2);

    // ECG Analysis & Rhythm Strip section
    await expect(page.locator('#workout-ecg-section')).toBeVisible();
    await expect(page.locator('#workout-ecg-stats')).toContainText('RMSSD (HRV)');
    await expect(page.locator('#workout-ecg-bookmarks .ecg-chip')).toHaveCount(4);
    await page.locator('#workout-ecg-bookmarks .ecg-chip-warn').first().click();
    await expect(page.locator('#workout-ecg-strip-label')).toContainText('10s · 130 Hz');

    // Smoothing toggle
    const btn30 = page.locator('#workout-smooth-group button[data-smooth="30"]');
    await btn30.click();
    await expect(btn30).toHaveAttribute('aria-pressed', 'true');

    // Scrubbing updates live readout
    const firstSvg = page.locator('#workout-charts-container .workout-track-svg').first();
    const box = await firstSvg.boundingBox();
    await page.mouse.move(box.x + box.width * 0.5, box.y + box.height * 0.5);
    await expect(page.locator('#workout-scrub-readout')).toContainText('W');
    await expect(page.locator('#workout-scrub-readout')).toContainText('bpm');

    // Mobile viewport has no horizontal overflow on Workouts tab
    await page.setViewportSize({ width: 390, height: 844 });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
  });
});
