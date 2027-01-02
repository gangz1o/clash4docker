import assert from 'node:assert/strict';
import test from 'node:test';
import { normalizeFlowStyleGroupYAML } from '@/features/proxies/groupFlowYaml';
import {
  detectAdvancedGroupFields,
  extractGroupStrategy,
  patchGroupYAML,
} from '@/features/proxies/groupYaml';
import type { VisualGroupFields } from '@/features/proxies/groupYaml';

const FLOW_AUTO = "{name: 自动选择, type: url-test, proxies: ['HK 01', 'JP 01'], url: 'https://www.gstatic.com/generate_204', interval: 86400, tolerance: 50}";

const AUTO_FIELDS: VisualGroupFields = {
  name: '自动选择',
  type: 'url-test',
  strategy: '',
  members: ['HK 01', 'JP 01'],
  url: 'https://www.gstatic.com/generate_204',
  interval: 601,
  tolerance: 50,
  useProviders: [],
};

test('normalizeFlowStyleGroupYAML converts a root flow mapping into block lines', () => {
  assert.equal(
    normalizeFlowStyleGroupYAML(FLOW_AUTO),
    [
      'name: 自动选择',
      'type: url-test',
      'proxies:',
      "  - 'HK 01'",
      "  - 'JP 01'",
      "url: 'https://www.gstatic.com/generate_204'",
      'interval: 86400',
      'tolerance: 50',
    ].join('\n'),
  );
});

test('patchGroupYAML updates flow-style group fields without appending duplicate blocks', () => {
  const out = patchGroupYAML(FLOW_AUTO, AUTO_FIELDS);
  assert.equal(out.trim().startsWith('{'), false);
  assert.equal(out.split('\n').filter((line) => /^interval\s*:/.test(line)).length, 1);
  assert.match(out, /^name: "自动选择"$/m);
  assert.match(out, /^type: url-test$/m);
  assert.match(out, /^proxies:\n  - "HK 01"\n  - "JP 01"$/m);
  assert.match(out, /^url: "https:\/\/www\.gstatic\.com\/generate_204"$/m);
  assert.match(out, /^interval: 601$/m);
  assert.match(out, /^tolerance: 50$/m);
});

test('patchGroupYAML keeps advanced fields when the source group is flow-style', () => {
  const flow = `{name: 自动选择, type: url-test, proxies: ['HK 01'], url: 'https://www.gstatic.com/generate_204', interval: 86400, extra: {foo: [1, 2], bar: 'x, y'}, note: "a \\"b\\" c"}`;
  const out = patchGroupYAML(flow, { ...AUTO_FIELDS, members: ['HK 01'] });
  assert.match(out, /^extra: \{foo: \[1, 2\], bar: 'x, y'\}$/m);
  assert.match(out, /^note: "a \\"b\\" c"$/m);
  assert.match(out, /^interval: 601$/m);
  assert.equal(out.split('\n').filter((line) => /^extra\s*:/.test(line)).length, 1);
});

test('extractGroupStrategy and detectAdvancedGroupFields read flow-style groups', () => {
  const flow = `{'name': '均衡', 'type': load-balance, 'strategy': 'consistent-hashing', proxies: ['HK 01', 'JP 01'], url: https://www.gstatic.com/generate_204, interval: 300, extra: {foo: [1, 2], bar: 'x, y'}, note: "a \\"b\\" c"}`;
  assert.equal(extractGroupStrategy(flow), 'consistent-hashing');
  assert.deepEqual(detectAdvancedGroupFields(flow), ['extra', 'note']);
});

test('flow conversion handles quoted commas/colons/brackets, escapes and nested collections', () => {
  const flow = `{name: '组, A:1', type: fallback, proxies: ['a,b', 'c:d', 'it''s', 'x]y'], url: 'http://example.com/a,b', interval: 7200, extra: {foo: [1, 2], bar: 'x, y'}, note: "a \\"b\\" c", 'quoted-key': "value:with,stuff"}`;
  assert.equal(
    normalizeFlowStyleGroupYAML(flow),
    [
      "name: '组, A:1'",
      'type: fallback',
      'proxies:',
      "  - 'a,b'",
      "  - 'c:d'",
      "  - 'it''s'",
      "  - 'x]y'",
      "url: 'http://example.com/a,b'",
      'interval: 7200',
      "extra: {foo: [1, 2], bar: 'x, y'}",
      'note: "a \\"b\\" c"',
      'quoted-key: "value:with,stuff"',
    ].join('\n'),
  );
  const flowWithComments = `{a: 1, # comma, ] and '\n b: 2}`;
  assert.equal(normalizeFlowStyleGroupYAML(flowWithComments), 'a: 1\nb: 2');
});

test('flow conversion handles empty values, multiline mappings and BOM/CRLF', () => {
  assert.equal(normalizeFlowStyleGroupYAML('{}'), '');
  assert.equal(
    normalizeFlowStyleGroupYAML('{name: x, proxies: [], empty:}'),
    'name: x\nproxies: []\nempty:',
  );
  const multiline = '{\r\n  name: 自动选择,\r\n  type: url-test,\r\n  proxies: [\r\n    "HK 01",\r\n    "JP 01"\r\n  ],\r\n  interval: 86400\r\n}';
  assert.equal(
    normalizeFlowStyleGroupYAML(multiline),
    'name: 自动选择\ntype: url-test\nproxies:\n  - "HK 01"\n  - "JP 01"\ninterval: 86400',
  );
  assert.equal(
    normalizeFlowStyleGroupYAML('\uFEFF{name: 自动选择, interval: 86400}'),
    'name: 自动选择\ninterval: 86400',
  );
});

test('flow conversion falls back unchanged for invalid keys or malformed syntax', () => {
  const invalid = [
    "{'my key': 1}",
    '{my.key: 1}',
    '{a: 1} {b: 2}',
    "{name: 'unterminated}",
    '{name: "unterminated}',
    '{a: [1, 2}',
    '{a: 1, b: 2}}',
    '{a:b}',
  ];
  for (const input of invalid) {
    assert.equal(normalizeFlowStyleGroupYAML(input), input);
  }
  assert.equal(extractGroupStrategy("{name: 'unterminated}"), '');
  assert.deepEqual(detectAdvancedGroupFields('{a: [1, 2}'), []);
  const block = 'name: 故障转移\ntype: fallback\nproxies:\n  - DIRECT\ninterval: 7200\n';
  assert.equal(normalizeFlowStyleGroupYAML(block), block);
  assert.deepEqual(detectAdvancedGroupFields(block), []);
});

test('block-style group YAML patching remains stable', () => {
  const block = "name: 故障转移\ntype: fallback\nproxies:\n  - 'HK 01'\n  - 'JP 01'\nurl: 'https://www.gstatic.com/generate_204'\ninterval: 7200\n";
  const fields: VisualGroupFields = {
    name: '故障转移',
    type: 'fallback',
    strategy: '',
    members: ['HK 01', 'JP 01'],
    url: 'https://www.gstatic.com/generate_204',
    interval: 600,
    tolerance: 50,
    useProviders: [],
  };
  const out = patchGroupYAML(block, fields);
  assert.match(out, /^interval: 600$/m);
  assert.equal(out.split('\n').filter((line) => /^interval\s*:/.test(line)).length, 1);
  const out2 = patchGroupYAML(out, { ...fields, interval: 7200 });
  assert.match(out2, /^interval: 7200$/m);
  assert.equal(out2.trim().startsWith('{'), false);
});
