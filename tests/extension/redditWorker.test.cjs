'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "Reddit search opens a new non-selected regular tab, sends only a search, drops private fields and closes its own tab",
  "Reddit inspection accepts only the matching canonical slug and can return top replies",
  "with neither social tab running, Reddit uses only its own unfocused temporary window",
  "subreddit filters return only the requested community",
  "no arbitrary URL, account, action, private query, ambiguous request or stale authorization reaches Chrome",
  "no read or removal after unrelated redirects, private windows or tabs activated during navigation",
  "takeover, switch back, pin, navigation or detachment permanently ends the Reddit lease",
  "pause and disconnect interrupt a pending read without waiting for a page response",
  "point inspection propagates closed discussions and rejects off-target or oversized output",
  "roam has no public runtime command, no permit path, and one in-flight job",
  "Reddit native commands round trip through the real worker and isolated reader in an offline Chromium fixture"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
