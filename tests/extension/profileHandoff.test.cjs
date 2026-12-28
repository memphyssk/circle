'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "profileHandoff.test legacy scenario 1 ('LinkedIn owner handoff · '+mode)",
  "profileHandoff.test legacy scenario 2 ('LinkedIn '+source+' reaches reader after '+mode)",
  "LinkedIn surfaces '+issue+' without saving unverified owner evidence"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
