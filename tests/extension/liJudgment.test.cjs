'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "LinkedIn exposes a matching existing comment to the model even without a permalink",
  "LinkedIn lets the model assess an existing draft and visible author comments",
  "LinkedIn presents platform-modified text as observed and can decline it",
  "LinkedIn keeps unrelated drafts intact when the model declines",
  "liJudgment.test legacy scenario 5 ('LinkedIn rejects stale send context on '+mode)",
  "LinkedIn nested replies carry only the approved conversation and own response IDs",
  "LinkedIn top-level comment verification includes link destinations and excludes replies",
  "LinkedIn original post lets the model review visible duplicates with '+(open?'existing':'fresh')+' draft",
  "LinkedIn verification prioritizes newly visible posts after scrolling",
  "LinkedIn own activity exposes only paired posts plus visible publication leads",
  "LinkedIn transports JSON evidence through the real composer protocol without truncating the draft",
  "liJudgment.test legacy scenario 12 ('LinkedIn resolves a recommended member by profile for an approved '+(nested?'nested reply':'comment'))",
  "LinkedIn resolves the current button-based member picker after incremental typing",
  "liJudgment.test legacy scenario 14 ('LinkedIn gives the agent recommendation evidence for '+mode)",
  "LinkedIn agent receives rich editor lines and a genuine new reading after wait without a second paste",
  "LinkedIn agent sees the image description that was actually retained",
  "LinkedIn never sends a transparent duplicate or clipped label as draft wording",
  "liJudgment.test legacy scenario 18 ('LinkedIn share route · '+variant)",
  "liJudgment.test legacy scenario 19 ('LinkedIn share media · '+variant)",
  "LinkedIn receipt includes the SDUI member activity with a native permalink",
  "liJudgment.test legacy scenario 21 ('LinkedIn SDUI source · '+variant)",
  "liJudgment.test legacy scenario 22 ('LinkedIn SDUI receipt · '+variant)",
  "liJudgment.test legacy scenario 23 ('SDUI member comment · '+variant)",
  "liJudgment.test legacy scenario 24 ('LinkedIn SDUI movie · '+mode)"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
