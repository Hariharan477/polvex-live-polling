import assert from 'node:assert/strict';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendRoot = path.resolve(__dirname, '..');

async function loadEnvAndPollService(envDefines) {
  const result = await build({
    stdin: {
      contents: `
        export { getAppEnvironment } from '@/utils/env';
        export { buildPollWebSocketUrl } from '@/services/pollService';
      `,
      resolveDir: frontendRoot,
      loader: 'ts',
    },
    bundle: true,
    write: false,
    format: 'esm',
    platform: 'browser',
    alias: {
      '@': path.join(frontendRoot, 'src'),
    },
    define: {
      'import.meta.env.DEV': JSON.stringify(Boolean(envDefines.DEV)),
      'import.meta.env.VITE_API_BASE_URL': JSON.stringify(
        envDefines.VITE_API_BASE_URL ?? '',
      ),
      'import.meta.env.VITE_WS_BASE_URL': JSON.stringify(
        envDefines.VITE_WS_BASE_URL ?? '',
      ),
      'import.meta.env.VITE_GOOGLE_CLIENT_ID': JSON.stringify(
        envDefines.VITE_GOOGLE_CLIENT_ID ?? '',
      ),
    },
  });

  const code = result.outputFiles[0].text;
  const dataUrl = `data:text/javascript;base64,${Buffer.from(code, 'utf8').toString('base64')}`;
  return import(dataUrl);
}

test('development defaults use ws://localhost:8080/api/v1 and http://localhost:8080/api/v1', async () => {
  const { getAppEnvironment, buildPollWebSocketUrl } =
    await loadEnvAndPollService({ DEV: true });

  const env = getAppEnvironment();
  assert.equal(env.apiBaseUrl, 'http://localhost:8080/api/v1');
  assert.equal(env.webSocketBaseUrl, 'ws://localhost:8080/api/v1');
  assert.equal(
    buildPollWebSocketUrl('poll_abc'),
    'ws://localhost:8080/api/v1/polls/share/poll_abc/ws',
  );
});

test('production defaults keep /api/v1 HTTP proxy and route WebSocket directly to Render wss://', async () => {
  const { getAppEnvironment, buildPollWebSocketUrl } =
    await loadEnvAndPollService({ DEV: false });

  const env = getAppEnvironment();
  assert.equal(env.apiBaseUrl, '/api/v1');
  assert.equal(env.webSocketBaseUrl, 'wss://polvex-api.onrender.com/api/v1');
  assert.equal(
    buildPollWebSocketUrl('share123'),
    'wss://polvex-api.onrender.com/api/v1/polls/share/share123/ws',
  );
});

test('VITE_WS_BASE_URL overrides default and preserves shareId URL encoding', async () => {
  const { getAppEnvironment, buildPollWebSocketUrl } =
    await loadEnvAndPollService({
      DEV: false,
      VITE_API_BASE_URL: '/api/v1',
      VITE_WS_BASE_URL: 'wss://ws.example.com/api/v1/',
    });

  const env = getAppEnvironment();
  assert.equal(env.apiBaseUrl, '/api/v1');
  assert.equal(env.webSocketBaseUrl, 'wss://ws.example.com/api/v1');
  assert.equal(
    buildPollWebSocketUrl('share id/1?a=b'),
    'wss://ws.example.com/api/v1/polls/share/share%20id%2F1%3Fa%3Db/ws',
  );
});
