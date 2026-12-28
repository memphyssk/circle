'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "X identity and status normalization reject offsite, reserved and confusing routes",
  "X view measurement only accepts one canonical owned public status",
  "X reads are bound to exactly one account and source route",
  "X posts and comments honor the conservative weight, approval and body boundaries",
  "Only a URL-only source reply to the paired account may contain a link",
  "One native installation reports both managed accounts even with only LinkedIn selected",
  "Ambiguous managed X identity leaves LinkedIn paired and blocks both X reads and writes",
  "A managed LinkedIn identity conflict leaves the X session usable",
  "Ignore personal pages, incognito and identities reported on the wrong site",
  "A personal account cannot substitute for a different managed X account",
  "The native welcome is required before any reads, writes or navigation",
  "X '+source+' admits only expected evidence and reuses its managed reader tab",
  "X reads reject wrong-source, unrelated or malformed evidence",
  "X publication requires intact media for the same account and approval",
  "X '+build.name+' binds the new receipt, owner and exact parent once across restarts",
  "Grant one X permit only to the assigned origin, live status, frame and tab",
  "Changed X account, interrupted approval or redirect cannot confirm",
  "Wrong owner, old status, wrong parent and ambiguous receipts require inspection",
  "X thread continuations require the explicit flag and a plain approved reply on the paired account",
  "the thread flag is specific to X continuation replies",
  "X thread source comment follows the last verified continuation, not the opening status",
  "X '+kind+' forwards the exact metadata and ordered bytes once under its own receipt",
  "X poll needs the approved question, zero attached bytes and a current approval",
  "X gallery refuses changed sizes and unsupported packages before navigating",
  "X gallery never confirms a receipt on another profile, network or noncanonical route"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
