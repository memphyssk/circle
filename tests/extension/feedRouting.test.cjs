'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "feedRouting.test legacy scenario 1 ('retry an archived short feed sample · '+mode)",
  "agent starts on an already verified feed, including tracking query changes and slow controls",
  "LinkedIn '+lane+' scan leaves paired '+filter+' activity and reads only the network feed",
  "the agent can choose Home when the navigation link is missing",
  "X agent chooses arbitrary public paths, a visible link, a search and multiple Back steps before scan",
  "LinkedIn agent can explore other profiles and return to the timeline without changing the paired reader",
  "a generated navigation step cannot use another site, script, private or mutating path, or a button ID",
  "an intermediate read loses authority on account change and cannot be scanned as Home",
  "LinkedIn agent selects Most recent on the network feed after leaving personal activity",
  "feedRouting.test legacy scenario 10 ('no automatic navigation or reading after '+mode)",
  "arrival alone cannot start the feed when the agent stops there",
  "without an agent, even an open network feed cannot start a scan",
  "LinkedIn feed cannot leave an unpaired, unrelated or interrupted activity page without identity",
  "LinkedIn feed after activity rejects '+mode+' before reading",
  "guided routing rejects stale account, login, lease and takeover before dispatch",
  "the managed feed reader can request '+action+' from the agent at a progress checkpoint",
  "feed checkpoints are bound to the current job, top frame and live managed tab",
  "checkpoint decisions use counts and history, reject repeats and end after done",
  "LinkedIn checkpoints keep the bound feed document when the sidebar identity is virtualized",
  "stale or unverified receipts cannot forward content after scan",
  "unknown scan properties, invalid stats and failed items stay in Chrome",
  "an agent scan cannot identify a feed by an arbitrary button or previous navigation link",
  "read-only exploration can use the task time beyond sixteen decisions",
  "feedRouting.test legacy scenario 24 ('LinkedIn loading during a feed choice · '+variant)",
  "one rehydration of a signed-in LinkedIn Home still requires fresh actor proof",
  "feedRouting.test legacy scenario 26 ('X owner measurement · '+mode)",
  "feedRouting.test legacy scenario 27 ('X navigation waits for a dialog without interacting · transient='+transient)",
  "feedRouting.test legacy scenario 28 ('X navigation recovery · '+mode)"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
