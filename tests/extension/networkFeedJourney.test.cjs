'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "networkFeedJourney.test legacy scenario 1 (localized ?\n  'agent inspects an unfamiliar listbox and identifies its selected view to the network feed reader' :\n  'network scan from personal activity uses a)"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
