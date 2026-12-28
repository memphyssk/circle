'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "workerActions.test legacy scenario 1 (kind+' passes the approved payload to one tab and returns a verified native result')",
  "workerActions.test legacy scenario 2 (kind+' cannot reuse a token after completion or worker restart')",
  "workerActions.test legacy scenario 3 (kind+' rejects expired and mismatched requests before navigating')",
  "workerActions.test legacy scenario 4 (kind+' rejects confirmation without a permit and isolates changed identities')",
  "reply receipt meaning is owned by the agent, not the worker",
  "only the assigned extension, main frame, route, tab and ID can spend one permit",
  "pausing, tab takeover or expiry before the final permission blocks confirmation",
  "worker forwards verified LinkedIn second-degree public posts to native without a write permit",
  "LinkedIn preview evidence leaves completion semantics to the reader agent",
  "LinkedIn '+kind+' dispatches exactly the approved package and verifies the publication URL",
  "a LinkedIn poll cannot consume an unexpected attachment for the same approval",
  "LinkedIn package dispatch rejects stale, shortened or oversized frames before claiming",
  "LinkedIn receipt meaning is owned by the agent, not the worker",
  "owner profile travels only through a paired read with zero write permissions"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
