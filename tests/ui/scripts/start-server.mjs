import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..', '..', '..');

const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'opendraft-ui-test-'));
const cfgPath = path.join(tmpDir, 'config.json');
const webAddr = process.env.OPENDRAFT_WEB_ADDR || '127.0.0.1:18081';

const bin = process.env.OPENDRAFT_BIN;
const cmd = bin ? path.resolve(repoRoot, bin) : 'go';
const args = bin
  ? ['--mock', '--headless', '--web-addr', webAddr, '--config', cfgPath]
  : ['run', './cmd/opendraft', '--mock', '--headless', '--web-addr', webAddr, '--config', cfgPath];

const child = spawn(cmd, args, {
  cwd: repoRoot,
  stdio: 'inherit',
});

function cleanup() {
  try {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  } catch {
    // Ignore cleanup errors
  }
}

for (const sig of ['SIGINT', 'SIGTERM']) {
  process.on(sig, () => {
    child.kill(sig);
  });
}

child.on('exit', (code, signal) => {
  cleanup();
  if (signal) {
    process.kill(process.pid, signal);
  } else {
    process.exit(code ?? 0);
  }
});
