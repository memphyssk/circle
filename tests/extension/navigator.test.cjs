'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "unknown menu label exposes a fresh account link without executing the link",
  "X treats primary Profile as self, ignoring tweets and switcher rows",
  "summary includes viewport text, breadcrumbs and activity while excluding forms, hidden text and URL parameters",
  "outbound, encoded, composer, login, write controls and arbitrary buttons are unavailable",
  "an arbitrary already open menu cannot claim account ownership",
  "conflicting own links are blocked",
  "only worker messages can read or move the page",
  "credentials, challenge pages, and private text produce no partial frame",
  "empty X search and composer have safe pixels; drafts, queries and dialogs stay out of captures",
  "checkImage rechecks privacy, screenshot context and the exact unspent token",
  "fresh token cannot be applied to a replaced, retargeted or moved node, URL or new observation",
  "trusted interaction blocks even a current action; synthetic activity does not",
  "scrolling is bounded to the nearest visible viewport and consumes the snapshot",
  "bounds and priority survive a dense page",
  "navigator.test legacy scenario 15 (c.label)",
  "LinkedIn activity, navigation and post links remain distinguishable on a feed task",
  "the verifier can inspect Replies, status links, searches and new X layout paths on any readable view",
  "LinkedIn comment identifiers and search filters survive a link observation while credentials stay out",
  "LinkedIn feed only opens a sort menu, changes order or refreshes after each explicit choice",
  "X feed exposes only current same-page timeline tabs and binds every decision to the current selection",
  "LinkedIn feed ignores unrelated menus, posts, forms and editor controls",
  "X feed rejects false tabs, click overlays, remounted controls and spent observations",
  "inspection reads only current, displayed accessibility context without activating buttons",
  "targeted scrolling moves the chosen panel without scrolling the article or the page",
  "an unfamiliar X timeline uses the visible selected tab and ignores unrelated widgets",
  "localized LinkedIn sort exposes only choices in its bound listbox",
  "unrelated listboxes and share widgets are excluded from feed choices",
  "LinkedIn Select feed view keeps the settings link separate from the current sort",
  "a LinkedIn feed navigation request returns to the picker after a long scan",
  "the LinkedIn ordering list item is separate from controls embedded in cards"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
