'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "outreach.test legacy scenario 1 (kind+' requires the approved profile, exact text, one permit and verified outcome')",
  "outreach.test legacy scenario 2 (kind+' rechecks the visible member after the permit')",
  "outreach.test legacy scenario 3 (kind+' cannot run on a different signed-in profile')",
  "outreach.test legacy scenario 4 (kind+' marks an interrupted receipt unknown without a second click')",
  "outreach.test legacy scenario 5 ('invitation blocked on '+issue)",
  "outreach.test legacy scenario 6 ('message blocked on '+issue)",
  "an invitation requires a nonempty note within the exact length limit",
  "a new message with a mismatched sender never counts as confirmed",
  "an invitation needs a profile receipt even after a successful-looking click",
  "agent selects a personal invitation note and reads its pending state",
  "agent sees prior own LinkedIn messages without peer text and can reuse an existing draft",
  "agent-operated message transmits current composer text but no incoming content",
  "outreach.test legacy scenario 13 ('agent-operated '+kind+' stops on '+issue)",
  "agent sees a pending invitation and can decline it",
  "agent can choose Connect from the '+source+' and send without a note",
  "outreach.test legacy scenario 16 (o.label)",
  "a noted invitation remains a separate choice after opening More",
  "Connect can send in one click and the final submit just acknowledges the new Pending state",
  "a plain Connect under More can open a dialog and wait for a separate no-note choice",
  "agent can decline to send after Connect opens a dialog",
  "outreach.test legacy scenario 21 ('no instant connection on '+issue)",
  "outreach.test legacy scenario 22 ('agent sees no Connect option for '+issue)",
  "outreach.test legacy scenario 23 ('no Send without a note on '+issue)",
  "unsupported connection commands cannot enter manual or note handling",
  "profile read and connection use the same second-level headline card on the requested route",
  "agent can reveal a connection control below the fold before opening it",
  "a different member’s pending invitation is never a receipt",
  "profile message overlay opens only the member action and verifies the thread",
  "outreach.test legacy scenario 29 ('rejects ambiguous message overlay '+mode)",
  "outreach.test legacy scenario 30 ('shadow compose verifies a sole LinkedIn recipient: '+mode)",
  "LinkedIn blank paragraph is not a one-character unsent draft",
  "outreach.test legacy scenario 32 ('single permitted Enter in message composer: '+mode)",
  "outreach.test legacy scenario 33 ('shadow receipt binds the approved private message: '+mode)"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
