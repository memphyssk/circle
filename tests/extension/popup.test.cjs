'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "popup distinguishes Mac connectivity, profile detection and pairing",
  "screenshots require explicit authorization, storage opt-in and an active permission",
  "denying the screenshot prompt leaves text navigation available",
  "a permission grant by itself never enables screenshots and can be removed",
  "a revoked permission clears the previous opt-in without requesting new access",
  "failed permission removal disables capture and keeps the remaining grant visible",
  "a failed storage write releases the unused permission",
  "popup sends only site-specific tab operations and never asks to pair or execute",
  "popup clears stale profile information after a worker error and can retry",
  "Debug this tab binds the popup selection without forwarding a page path or arguments",
  "first grant survives a popup closing by using a persistent extension page"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
