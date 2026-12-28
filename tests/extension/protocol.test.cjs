'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "manifest and native allowlist agree",
  "canonical identities and activity links reject off-site or ambiguous destinations",
  "reject stale, unpaired and incomplete approval, never downgrade media",
  "a recommended member is separate from the reply destination and always matches one approved inline mention",
  "read targets are constrained by purpose and account",
  "worker spends an approval before dispatch, repeated IDs cannot navigate a second time",
  "media refuses bad sequence, changed account, expiry and incomplete transfer",
  "LinkedIn evidence accepts a numeric second degree only on public posts",
  "a LinkedIn comment cannot use the X thread flag",
  "approved publication kinds and metadata are specific to the destination and revision",
  "poll questions and unique choices are validated with no attachment permitted",
  "asset count, size, filename, alt text and raw-data restrictions apply before dispatch",
  "decoder binds ordered raw bytes, file boundaries, digest and MIME to approved assets",
  "correct hashes alone do not validate the wrong container, PNG dimensions or incomplete files",
  "worker streams up to twelve MiB, rejects one byte over and drops the buffered package",
  "legacy single-image dispatch retains its eight MiB ceiling",
  "owner profile read uses the canonical paired account exclusively",
  "adaptive feed reads constrain each lane and history to the paired site",
  "read paths can be unfamiliar and searchable, without changing service or issuing an action"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
