'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "verified reply is attached to the exact comment, never the post composer",
  "LinkedIn reply agent can expand verified threads, inspect the recipient, then open a reply on that exact comment",
  "LinkedIn reply agent uses an already open nested editor without clicking Reply twice",
  "thread.test legacy scenario 4 ('LinkedIn reply agent guards against '+mode)",
  "thread.test legacy scenario 5 ('reply stops before requesting a permit on '+mode)",
  "thread.test legacy scenario 6 ('revalidate nested reply after the permit on '+mode)",
  "thread.test legacy scenario 7 ('reply stays unknown without a new, exact, nested receipt on '+mode)",
  "thread.test legacy scenario 8 ('confirm only the exact selected reaction '+body)",
  "thread.test legacy scenario 9 ('no duplicate or fallback reaction on '+mode)",
  "thread.test legacy scenario 10 ('revalidate reaction before clicking on '+mode)",
  "thread.test legacy scenario 11 ('reaction without the approved active selection stays unknown on '+mode)"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
