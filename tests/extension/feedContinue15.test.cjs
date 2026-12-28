'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "resumed X pass crosses 391 known posts, samples changing counts and ends on later sustained overlap",
  "ordinary deep scans retain the original known-post stop rule",
  "new arrivals at the head do not shorten the overlap needed to reach the unfinished section",
  "old entries remain outside the lookback even on a resumed scan",
  "new posts displace revisits when item slots run out",
  "resuming respects the deep clock budget and preserves a verified sample",
  "account changes during resumed scrolling discard all accumulated posts",
  "modern LinkedIn body links count as evidence and post controls cannot switch sort or reload the feed",
  "both protocols require bounded continuation hints on deep reads",
  "a '+action+' decision at a moving feed checkpoint never reads the next block",
  "the agent can continue across a locally detected overlap to find a fresh post",
  "account swap while the agent thinks invalidates even a done decision"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
