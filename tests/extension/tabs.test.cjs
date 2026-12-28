'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "only an acknowledged native connection receives the local heartbeat",
  "the Mac must acknowledge a port before reporting connected or accepting tab controls",
  "only the extension popup can issue UI commands, including while the Mac is offline",
  "startup, install and concurrent alarms open one unfocused normal window and two tabs",
  "opening a feed reconnects a previously offline browser without waiting for the alarm",
  "existing user tabs with stale scripts never become the working tabs or block pairing",
  "worker restart keeps dedicated tabs, per-site settings, and avoids duplicate windows",
  "hidden URLs during first navigation and withheld site access never multiply tabs",
  "both sites automatically retry a missing receiver once in the same tab, then back off",
  "X missing actor refreshes once, then recovers after late SPA hydration without a click",
  "each site can discover an account via its own navigation when identity is initially empty",
  "LinkedIn uses its own /in/me/ redirect and matching signed-in heading to find the profile",
  "a LinkedIn URL, unmatched hint, or interrupted self-redirect never identifies the owner",
  "a signed-out or conflicting managed page stops discovery without touching the other site",
  "a sign-in restores pairing without a new tab or accepting the signed-out URL as evidence",
  "managed profile and activity scans reuse the two tabs and never focus or close a user tab",
  "tabs.test legacy scenario 17 ('profile reads never substitute a direct URL when the agent is '+readAgent)",
  "unrelated Chrome tab switches do not interrupt a read and popup cannot steal a busy tab",
  "LinkedIn can verify an actorless owner page by returning to the account controls in that tab",
  "no LinkedIn evidence is returned after failed revalidation, even with a matching personal tab",
  "post-read identity changes discard both LinkedIn and X profile evidence",
  "off-target owner redirects and sign-in challenges never start a read or pause all automation",
  "LinkedIn can refresh a missing receiver and follow the self redirect in a single attempt",
  "a discarded managed tab recovers in place and a tab moved to a personal window is released",
  "external redirects are left alone and automatic replacement is bounded",
  "a managed write selects its working tab, needs its own single-use permit, and never focuses the window",
  "read and write both reject the wrong actor before navigation and on arrival",
  "a personal tab in the agent window sends publishing and reads to a fresh, separate window",
  "an unmarked legacy pair or a stale window key never proves ownership, even on the right sites",
  "a background tab joining during a write cancels before the click and the next probe restores isolation",
  "closing the entire agent window restores one pair in a new window with personal browsing unaffected",
  "a real takeover of the managed tab cancels its pending job and withholds evidence",
  "LinkedIn writing requires a direct actor on the target, never a self-profile hint or read proof",
  "vision requires specific opt-in, a complete agent window and an unchanged, non-private page",
  "disabling AI during an outstanding request makes even the matching decision inert"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
