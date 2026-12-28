'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "liveContent.test legacy scenario 1 (site+' reports real scroll distance, stalls and distinct batch counts with no text')",
  "X profile batches and scrolls are logged even if the logger rejects",
  "unmanaged and legacy read commands cannot emit progress",
  "logger is bounded, ignores invalid actions and survives disconnected worker",
  "agent actions precede the real click and a denied permit never produces a click ('+allowed+')",
  "the model navigator returns measured movement on requested managed scrolls only"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
