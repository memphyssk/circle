'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "agent selects '+name+' on the intended LinkedIn post and verifier reads actual state",
  "selected '+name+' is visible to the agent and never toggled or replaced",
  "a change during permission invalidates the click and mismatched account invalidates evidence",
  "a picker reporting an active selection cannot override it via a stale neutral button"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
