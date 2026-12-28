'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "X activity recognizes replies to other people and keeps public reposts apart from authored writing",
  "X activity attaches parent text only for an explicit readable status link",
  "X activity ignores other authors, name collisions, recommendations, protected and quoted material",
  "X activity never reads an inaccessible member or a different route, owner or tab",
  "X activity waits for the selected profile and scrolls a managed tab for third-party conversations",
  "X activity discards earlier observations when the selected tab changes mid-read",
  "X activity keeps a response to a third party when original posts fill the requested sample"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
