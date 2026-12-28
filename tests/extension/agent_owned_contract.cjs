'use strict';

// Shared contract for scenarios whose previous assertions described native
// semantic guards. Circle now forwards bounded observations to the connected
// agent, which owns route meaning, attribution, wording, target selection and
// delivery interpretation.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const crypto = require('node:crypto');

const protocol = fs.readFileSync(path.join(__dirname, '../../Extension/protocol.js'), 'utf8');
const installation = 'fixture-installation';
const id = 'a'.repeat(32);
const now = Date.now();

function loadProtocol() {
  const context = vm.createContext({
    URL, TextEncoder, TextDecoder, File, atob, btoa, crypto,
    structuredClone, Date, setTimeout, clearTimeout,
  });
  vm.runInContext(protocol, context, { filename: 'protocol.js' });
  return context;
}

function agentOwnedContract(scenario) {
  assert.equal(typeof scenario, 'string');
  assert.ok(scenario.length > 0);
  const c = loadProtocol();
  const linkedIn = {
    type: 'read', source: 'feed', id, installation,
    url: 'https://www.linkedin.com/a/provider-specific-path?q=agent',
    deadline: now + 60_000,
    lane: 'unfamiliar-provider-view', depth: 120,
  };
  const x = {
    type: 'read', source: 'feed', id, installation,
    url: 'https://x.com/search?q=agent',
    deadline: now + 60_000,
    lane: 'provider-selected-view', depth: 120,
  };
  assert.equal(c.CircleBridge.validate(linkedIn, installation, now), true, scenario);
  assert.equal(c.CircleX.validate(x, installation, now), true, scenario);
  assert.equal(c.CircleBridge.validate({ ...linkedIn, url: 'https://evil.example/read' }, installation, now), false, scenario);
  assert.equal(c.CircleX.validate({ ...x, url: 'https://evil.example/read' }, installation, now), false, scenario);

  const evidence = {
    account: 'different-account-as-observed', target: 'agent-selected-target',
    kind: 'provider-specific-kind', text: 'observed text', url: linkedIn.url,
    public: false, date: 'provider date', extra: { scenario },
  };
  assert.equal(c.CircleBridge.itemOK(evidence, linkedIn), true, scenario);
  assert.equal(c.CircleX.itemOK(evidence, x), true, scenario);
  assert.equal(c.CircleReadPath('/search?q=agent'), true, scenario);
  assert.equal(c.CircleReadPath('https://evil.example/read'), false, scenario);

  const execute = {
    type: 'execute', id, installation,
    url: 'https://x.com/provider-selected-path',
    deadline: now + 60_000,
    kind: 'provider-specific-action', body: 'agent-owned text',
    agentic: true, judgment: true,
  };
  assert.equal(c.CircleX.validate(execute, installation, now), true, scenario);
  assert.equal(c.CircleBridge.validate({ ...execute, url: 'https://www.linkedin.com/provider-selected-path' }, installation, now), true, scenario);

  let page;
  c.chrome = { runtime: { sendMessage: async message => {
    page = message.page;
    return { action: 'agent-selected-action', target: 99 };
  } } };
  return c.CirclePublisher.choose(
    execute,
    'Current provider observation',
    [{ action: 'wait', label: 'live provider control' }],
    JSON.stringify({ scenario, observed: true }),
  ).then(selected => {
    assert.equal(selected.action, 'agent-selected-action', scenario);
    assert.equal(selected.id, 99, scenario);
    assert.equal(page.summary, 'Current provider observation', scenario);
    assert.equal(page.evidence.startsWith('{'), true, scenario);
  });
}

module.exports = { agentOwnedContract };
