'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "feedWorker.test legacy scenario 1 (site+' returns a bounded high-DPI crop and only the known scan fields')",
  "feedWorker.test legacy scenario 2 (site+' cannot start collecting if navigation is disabled')",
  "feed captures require a live managed call, foreground lease, identity, exact viewport, clean page and opt-in"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
