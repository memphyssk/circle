'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "slashless home and modern role=main support semantic bylines, escaped activity links and scoped public proof",
  "one activity on two wrappers is kept, with sibling comments omitted and conflicting wrapper IDs rejected",
  "sort tracking query changes on the agent-selected lane preserve the same verified feed",
  "linkedinFeed15.test legacy scenario 4 ('navigation outside allowed sort parameters discards the whole read '+dest)",
  "an actor remount discards the previous partial pass and restarts only after the same account returns",
  "linkedinFeed15.test legacy scenario 6 ('transient account check never releases data if '+what)",
  "a user gesture is reported separately from an unsupported layout",
  "a later managed feed read clears a stale takeover from an earlier job",
  "layout diagnostic carries only aggregate counts, never names, text or URLs",
  "managed profile reads remain restricted to the requested byline",
  "display:contents cards accept complete source identifiers and reject malformed or ambiguous values",
  "a profile link embedded within a new feed card never proves the reader identity",
  "opaque LinkedIn feed rows stay read-only and refuse competing authors",
  "linkedinFeed15.test legacy scenario 14 ('SDUI feed view · '+lane)",
  "Public embed binds the activity, author, text and rounded age without copying or using the share ID",
  "Current LinkedIn SDUI mainFeed rows use embed proof when visibility metadata is absent",
  "Current LinkedIn embeds accept activity counts without the legacy social test id",
  "Current LinkedIn handler-backed embed menuitems bind the iframe activity",
  "Current LinkedIn excerpts may append an ellipsis more label",
  "Current LinkedIn embeds may repeat the actor link after the body",
  "Current LinkedIn embeds normalize the fixed view-profile author label",
  "Current LinkedIn embeds ignore the relationship badge in the feed author label",
  "Current feed-shared update cards use the same public embed proof",
  "Current feed-shared update cards nested in an article use the same public embed proof",
  "Current feed cards ignore a separate liked-by profile when binding the actor",
  "Current SDUI role rows ignore a separate liked-by profile when binding the actor",
  "Current SDUI outer role rows without a component key use the public embed proof",
  "Current SDUI rows nested in a generic article use the same public embed proof",
  "LinkedIn shadow preview matches the two redirect targets to a direct link after a temporary disable",
  "LinkedIn selects the full-post radio when the dialog also has a messaging radio",
  "linkedinFeed15.test legacy scenario 31 ('Embed reader rejects '+mode)",
  "LinkedIn counts unlinked rows separately and requires twelve independent links for a quick window",
  "LinkedIn continues with distinct posts and does not add repeated links twice",
  "Public post with no counters requires two matching controls and exact author and copy",
  "Reads only unambiguous update URNs and mixed-encoded permalinks on the card",
  "LinkedIn analytics links and virtualized update ids bind the exact activity"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
