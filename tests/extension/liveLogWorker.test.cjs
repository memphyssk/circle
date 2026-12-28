'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "same-page '+site+' feed streams only coarse milestones, scrolls and batch counts",
  "navigation and model-driven scroll report verified page category and step",
  "only the current managed document can emit typed telemetry and bad updates cannot abort a read",
  "a submit click is separate from permission and a verified receipt",
  "disconnect and cancellation discard subsequent progress"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
