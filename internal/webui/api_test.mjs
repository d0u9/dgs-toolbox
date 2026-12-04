import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const source = readFileSync(new URL('./assets/api.js', import.meta.url), 'utf8').replace(/^export /gm, '');

test('JSON transport preserves a structured rejection and an abort signal', async () => {
  const { signal } = new AbortController();
  const body = { reuse: { item: 'ITEM-001' }, error: 'Reuse available' };
  let reads = 0;
  const context = vm.createContext({ fetch: async (url, options) => {
    assert.equal(url, '/api/import');
    assert.equal(options.signal, signal);
    assert.equal(options.headers['Content-Type'], 'application/json');
    assert.equal(options.body, '{"name":"synthetic"}');
    return { ok: false, status: 409, json: async () => { reads++; return body; } };
  } });
  const postJSON = vm.runInContext(source + '\npostJSON', context);
  await assert.rejects(postJSON('/api/import', { name: 'synthetic' }, { signal }), error =>
    error.message === body.error && error.status === 409 && error.body === body);
  assert.equal(reads, 1);
});
