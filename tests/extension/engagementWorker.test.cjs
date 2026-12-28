'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "engagementWorker.test legacy scenario 1 (site+' engagement is read-only and scoped to another public profile')",
  "LinkedIn replies stay distinct from reactions and mixed activity",
  "An X repost references a third party, never a status attributed to the member",
  "engagementWorker.test legacy scenario 4 (site+' model navigates the managed tab to the selected public activity')",
  "engagementWorker.test legacy scenario 5 (site+' activity stops cleanly on missing, stale and misattributed evidence')",
  "LinkedIn checks the activity document and reconfirms a hidden paired account"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
