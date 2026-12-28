'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "xJudgment.test legacy scenario 1 (e.target.innerText)",
  "X referral preserves the approved handle without changing the original reply destination",
  "X referral rejects unapproved, mixed or extra mentions before touching the editor",
  "X gives the agent an unapproved mention in a '+(saved?'saved':'site-modified')+' reply draft",
  "X referral blocks the changed draft '+replacement+' before the final click",
  "xJudgment.test legacy scenario 6 ('X gives the agent saved draft link evidence for '+path)",
  "X referral evidence requires a linked mention in the published reply itself",
  "xJudgment.test legacy scenario 8 ('X reply surfaces the right reason on step 3 for '+name)",
  "X step 3 can decline an available submit without a click",
  "X step 3 inspection separates the reply heading, signed-in avatar and nearby links before one submit",
  "a visible duplicate goes to the model before a reply decision",
  "agent can '+action+' on the same saved draft with different displayed spacing",
  "model sees a site-modified draft on the next step and can decline it",
  "X distinguishes an unavailable editor from an empty draft",
  "X re-reads visible Draft.js blocks after a wait without retyping or replacing the draft with approval text",
  "X keeps the source comment label and link destination separate for agent review",
  "X lets the model read a restored thread entry with nested paragraphs and an image emoji",
  "a stale decision cannot click after the draft changes while waiting for permission",
  "the click waits for independent verification, which can read the original and the displayed reply",
  "a visible status from an unrelated thread is only a lead, and account mismatch yields no evidence",
  "agent can inspect leads on '+path+' then obtain a receipt on the chosen permalink",
  "a continuation can be found through the author’s Replies tab without mistaking the preceding status for it",
  "a truncated matching reply is a lead only, even beneath the approved parent",
  "quoted, promoted, protected or conflicting authorship cannot create own leads",
  "an unrelated section after the conversation is never evidence of a direct reply",
  "a conflicting parent author or a timestamp link in a post body cannot attest to the parent",
  "scrolling changes leads even when X keeps earlier statuses in the document",
  "profile can supply a View link, then a status page can prove its parent",
  "original composer gives the model both existing posts and the actual draft, with no automatic receipt",
  "a late visible reply invalidates a decision made before that evidence appeared",
  "verification reports rendered media and wording independently from the approved card",
  "X step four uses complete text leaves without labels, invisible twins or a second rendering of one emoji",
  "X preserves '+label+' in a restored draft",
  "X rechecks one insertion after a remount without clipped labels or hidden clones in either reading",
  "X removes one stable, exact extra copy from its own '+(rich?'editable text':'textarea')+' without retyping",
  "X never removes an inherited double draft",
  "a placeholder line break is an empty editor in both X readings",
  "X never deletes a '+variant+' second copy after the reread",
  "xJudgment.test legacy scenario 39 ('Draft.js paste uses one plain event, '+(accepted?'preserving blank lines':'no fallback insertion when ignored'))",
  "block placeholders never remove actual repeated words or extra blank lines"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
