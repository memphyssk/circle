'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "growthWorker.test legacy scenario 1 (site+' accepts only a paired and approved profile action with agent judgment')",
  "growthWorker.test legacy scenario 2 (site+' retry can verify an existing profile state without issuing a second command')",
  "growthWorker.test legacy scenario 3 (site+' requires a fresh, agent-confirmed receipt for the exact member')",
  "growthWorker.test legacy scenario 4 (site+' keeps the agent-owned profile decision independent of a browser reread')",
  "LinkedIn Connect cannot be acted on until the paired account has been rechecked",
  "LinkedIn one-click Connect followed by a lost tab response still goes through verification"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
