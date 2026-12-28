'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "X profile read includes the matching member’s professional category, bio and public writing",
  "X Discover waits for the profile bio and category when a status arrives first",
  "X Discover reads a bio without requiring a category or a Follow button, ignoring recommendations",
  "X Discover skips '+mode+' even when a status is visible",
  "X Discover skips an existing relationship that loads just after the bio",
  "the model can choose Follow only on this profile and the click does not count as verification",
  "the model may stop without following, or wait for a profile to hydrate",
  "the agent can scroll a profile action into view before choosing submit",
  "X tracked header toggle works for both submission and verification",
  "a follow back in the profile header works even when the timeline wraps the profile",
  "xFollow.test legacy scenario 11 ('no follow or unfollow on '+mode)",
  "follow rechecks '+mode+' at permit time",
  "a different account, timeline, user cell or another member cannot verify a follow",
  "no follow in personal tabs or with a different target, absent judgment or changed action"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
