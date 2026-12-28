'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "discovery can open the account menu and wait for a rendered self link in a portal",
  "a profile heading is only a hint with private navigation, never an identity on its own",
  "discovery never clicks a lookalike link, form, post button or hidden control",
  "a clickable top-card heading and private controls support background profile reading",
  "a classless member card and a display-contents main can identify an owner",
  "private nav can expose profile hints even when routes use subpages or data markers",
  "a managed writing scan accepts a verified activity reference and rejects conflicting or quoted IDs",
  "managed background reads distinguish failed verification from user intervention",
  "managed:true never lifts visibility or identity checks for writes",
  "owner-only controls verify a redirected profile, never a link contributed in About",
  "modern owner profile plus a different Me identity creates a conflict",
  "analytics card and composer avatar are eligible self links, post links and logins are not",
  "visible profile can only be read with a valid worker attestation when its self link is absent",
  "attestation cannot read another profile, feed or write to a contact",
  "redirect normalization only accepts the owner profile and own activity routes",
  "a late owner control is verified before reading the hydrated card",
  "managed reader uses visible text in display-contents headings, nested headlines and sections",
  "a same-member SPA remount drops provisional text and reads the new main from scratch",
  "a managed owner scan tolerates cleanup of tracking parameters on the same profile",
  "linkedinIdentity.test legacy scenario 20 ('a managed owner read rejects navigation to '+mode)",
  "linkedinIdentity.test legacy scenario 21 ('a remounted main cannot authorize a '+mode)",
  "authored timeline verifies modern feed cards and rejects ambiguous activity IDs and bylines",
  "LinkedIn notification rows pair the visible name with a single member without treating it as public content",
  "a managed notification sample is returned before the transport deadline expires",
  "LinkedIn personal analytics sidebar needs multiple self links and both private routes",
  "compact personal analytics sidebar proves a rendered repeated owner only in private navigation",
  "personal menu with a name only trusts a profile from the open menu",
  "private activity proof requires two own analytics links and private navigation"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
