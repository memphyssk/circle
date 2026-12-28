'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "X reads the agent-selected feed, expands only the safe inline control and samples links, counts, reshares and all visible images",
  "LinkedIn reads the selected recent sort, accepts modern cards and keeps nested comments and reshare text separate",
  "feed.test legacy scenario 3 (provider+' reader reports an unavailable view without clicking a tab, sort, or refresh')",
  "A managed reader cannot start without the agent’s scan decision",
  "Nested LinkedIn panel starts at top and tolerates a delayed lazy loader and repeated IDs",
  "X stops on sustained overlap but does not miss a fresh post after isolated known entries",
  "Stalled feeds report partial coverage and fallback without interacting with unsafe controls",
  "Visible video supports rendered captions, poster and validated cropped JPEG from worker",
  "Time budget preserves a partial sample, identity changes discard it",
  "Image-only posts retain their visible media description without turning it into authored prose",
  "Do not ask the worker to capture an obstructed video rectangle",
  "A provider resetting its selected lane stops the scan without mixing timelines",
  "Frame budget runs out before the feed budget, preserving later text",
  "LinkedIn recognizes only actor publication age and explicit first-degree membership, with absolute time taking priority",
  "A progressing deep sweep can read a new entry at 199 seconds before local timeout",
  "stalled feed uses only the chosen '+recovery+' recovery and then finds a fresh post",
  "the reader stops on the final block instead of asking the agent a seventh time",
  "X reader keeps a model-identified view separate across localized tab changes",
  "X '+(deep?'deep':'quick')+' sample closes on distinct verified post links while the feed still moves",
  "feed.test legacy scenario 20 ('Adaptive X '+label+' stops at '+limit+' with '+knownCount+' known links from index '+knownAt)",
  "An optional X block hitting the item limit preserves the completed sample"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
