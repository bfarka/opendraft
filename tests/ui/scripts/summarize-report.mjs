import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const resultsDir = path.resolve(__dirname, '..', 'test-results');
const resultsPath = path.join(resultsDir, 'results.json');
const prCommentPath = path.join(resultsDir, 'pr-comment.md');

const marker = '<!-- opendraft-ui-tests -->';

function collectSpecs(suite, parentTitles = [], out = []) {
  const titles = suite.title ? [...parentTitles, suite.title] : parentTitles;
  for (const spec of suite.specs || []) {
    const fullTitle = [...titles, spec.title].filter(Boolean).join(' › ');
    for (const t of spec.tests || []) {
      const lastResult = t.results?.[t.results.length - 1];
      const status = t.status || lastResult?.status || 'unknown';
      const durationMs = (t.results || []).reduce((acc, r) => acc + (r.duration || 0), 0);
      const errorMsg = lastResult?.error?.message?.split('\n')[0] || '';
      out.push({ title: fullTitle, status, durationMs, errorMsg });
    }
  }
  for (const child of suite.suites || []) {
    collectSpecs(child, titles, out);
  }
  return out;
}

function formatDuration(ms) {
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

function statusIcon(status) {
  switch (status) {
    case 'expected':
    case 'passed':
      return '✅';
    case 'flaky':
      return '⚠️';
    case 'skipped':
      return '⏭️';
    default:
      return '❌';
  }
}

function buildMarkdown() {
  const serverUrl = process.env.GITHUB_SERVER_URL || 'https://github.com';
  const repo = process.env.GITHUB_REPOSITORY || '';
  const runId = process.env.GITHUB_RUN_ID || '';
  const runUrl = repo && runId ? `${serverUrl}/${repo}/actions/runs/${runId}` : '';

  if (!fs.existsSync(resultsPath)) {
    return [
      marker,
      '### ❌ WebUI Playwright Tests',
      '',
      'Playwright results file was not generated (the build or test runner failed before producing a report).',
      runUrl ? `\n[View workflow run](${runUrl})` : '',
    ]
      .filter(Boolean)
      .join('\n');
  }

  const report = JSON.parse(fs.readFileSync(resultsPath, 'utf8'));
  const stats = report.stats || {};
  const passed = stats.expected || 0;
  const failed = stats.unexpected || 0;
  const flaky = stats.flaky || 0;
  const skipped = stats.skipped || 0;
  const total = passed + failed + flaky + skipped;
  const duration = formatDuration(stats.duration || 0);

  const cases = [];
  for (const suite of report.suites || []) {
    collectSpecs(suite, [], cases);
  }

  const headerIcon = failed > 0 ? '❌' : '✅';
  const lines = [
    marker,
    `### ${headerIcon} WebUI Playwright Tests`,
    '',
    `| Passed | Failed | Flaky | Skipped | Total | Duration |`,
    `| :---: | :---: | :---: | :---: | :---: | :---: |`,
    `| ${passed} | ${failed} | ${flaky} | ${skipped} | ${total} | ${duration} |`,
    '',
    '<details>',
    `<summary>Test details (${cases.length} cases)</summary>`,
    '',
    '| Status | Test | Duration |',
    '| :---: | :--- | :---: |',
  ];

  for (const c of cases) {
    const safeTitle = c.title.replace(/\|/g, '\\|');
    const errSuffix = c.errorMsg ? `<br><sub>\`${c.errorMsg.replace(/`/g, "'").replace(/\|/g, '\\|')}\`</sub>` : '';
    lines.push(`| ${statusIcon(c.status)} | ${safeTitle}${errSuffix} | ${formatDuration(c.durationMs)} |`);
  }

  lines.push('', '</details>');

  if (runUrl) {
    lines.push('', `📊 [Workflow run & downloadable \`playwright-report\` artifact](${runUrl})`);
  }

  return lines.join('\n');
}

const md = buildMarkdown();
fs.mkdirSync(resultsDir, { recursive: true });
fs.writeFileSync(prCommentPath, md, 'utf8');

if (process.env.GITHUB_STEP_SUMMARY) {
  fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${md}\n`, 'utf8');
}
