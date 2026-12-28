'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "matches a nested reply on an unrelated public post with its own date and public parent",
  "modern comment byline and permalink can be separate from the text",
  "no guessed activity on private posts, conflicting identities, stale permalinks or mere mentions",
  "reactions require explicit attribution, and do not inherit the original author or post date",
  "mixed activity separates the subject’s writing from reposts and reactions",
  "reaction context is limited to the actor and event in a structured heading",
  "newly loaded rows are sampled, deduplicated and capped",
  "no results survive a route change after the first batch",
  "a hidden menu requires a managed tab and owner proof for this exact job",
  "a self link inside an activity card cannot attest the signed-in account"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
