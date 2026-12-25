# Discover

Use **Discover** to find people worth talking to through the public discussions Circle has collected. In demo, open Inez Bloom to see a possible introduction and its supporting comment. The demo uses fictional people and simulated approvals.

## Network growth

In **People → Discover → Network growth**, choose **Automatic**, **Review first** or **Off** for each network. The default is Automatic for both. With the Mac awake, Circle running, the matching Bridge connected, OpenAI available and live actions enabled, Circle checks for people when idle, roughly every two hours from 8 AM to 9 PM local time. It uses posts already collected by Circle. It runs independently of the daily conversation draft setting. Pausing Circle pauses this work too.

**Find matches** runs a check now using the selected modes. In Automatic it can send invitations and follow people immediately. To inspect the choices before anything happens, first choose Review first for both networks. Switching from Automatic to Review first or Off returns pending automatic cards for that platform to Review. It cannot undo a click already made. Turning Automatic back on only applies to new matches.

- **20 LinkedIn invitations**, **5 X follows** and **20 regular cards** have separate daily limits. LinkedIn invitations with and without notes share the same 20 invitations. Manual and automatic cards count in the same category. A full review queue leaves both growth limits available. These are maximums. The agent can skip weak matches.
- **Today** shows all three counters. Each card reserves one slot, even if denied. Same-day retries use the same slot. Retrying on another day requires room in the corresponding category. The counters reset at local midnight on the Mac.
- Version 0.32.1 sets the two growth limits to 20 and 5 on upgrade. Your existing Automatic, Review first or Off settings and invitation note preference stay in place. You can lower either limit in Discover and the new choices persist across restarts.
- The agent looks for recent public work by people outside your existing connections on that service. It considers posts from the last 14 days. Each pass can read up to four additional profiles per network and evaluate up to 25 people including recent saved profile observations. The owner’s paired profile analysis, interests and public writing provide the comparison. The model sees the role or bio and up to five posts per person. It can select nobody. Seniority, popularity or a general interest in tech alone is insufficient.
- For example, a lead engineer who published first-hand measurements on a particular inference optimization you work on can qualify. An impressive job title and an unrelated product announcement would give the agent little reason to reach out. The model can still misjudge a match.
- On **LinkedIn** the agent can choose Connect from the main profile or its More menu. The default request goes without a note. With **Allow a LinkedIn note** enabled, the model may add a short note about the person’s public work. If it supplies no note Circle uses the plain request. A selected note needs a dialog where the note can be entered. Circle records a verified pending invitation separately from an accepted connection.
- On **X** the agent follows the chosen public profile and checks for Following. Incoming followers can qualify even if you have never spoken. Protected accounts, pending requests and already-followed accounts are skipped at the profile controls.
- **Today** shows the person, the reason and the source. **Agent → Log** shows profile reads, decisions and verification. An unconfirmed attempt returns to Review. A retry is a separate choice and begins by checking the live relationship. There is no automatic resend.

The model and profile checks consume your existing OpenAI allowance. Profile visits can be visible on the service. When the evidence is missing, a post is private, or the account changes, the agent can skip the person. The app cannot guarantee that it will see every eligible person in a personalized feed.

## What the recommendations mean

Circle checks dated public posts and comments from the past 30 days. A LinkedIn comment must have a visible, public parent post. X authors must match the author of the status URL. The service filters out muted or ambiguous profiles, expired observations, known connections without a tracking record and sources with uncertain attribution. A missing connection badge does not establish someone’s relationship to you.

Discover alternates four groups to avoid filling the list with just one kind of prospect.

- **Influence** means at least two distinct people replied in the author’s observed public threads.
- **Emerging** highlights writers with less evidence in this sample. It makes no claim about follower growth.
- **Commercial** identifies public statements about hiring, launches, fundraising or buying needs.
- **Connector** highlights organizers and people contributing to conversations started by several authors.

Your saved Ask Me preferences and public writing can improve relevance. A related industry story can provide context for a topic. It cannot identify a person or establish a relationship. Research topic passes the professional subject to Research. Direct questions and invitation drafts use public subject labels. No private conversation history is needed for discovery.

## Growing the relationship

Watch a person for later, hold them for 14 days, or skip them until you restore them. Discover keeps a short activity history. A hold or skip closes pending Discover cards for that candidate. Other parts of Circle can still suggest unrelated actions. Mute the contact in People to stop contact-specific suggestions more broadly.

Start with a public comment or reply. In this conversation workflow a LinkedIn invitation suggestion requires a second-degree connection and a previous discussion or a manually confirmed conversation. The separate Network growth setting can identify exceptional matches before a conversation. Choose **We’ve spoken** only after an actual exchange. After a connection is accepted, use **Already connected** to prepare a private follow-up. An imported connection can also establish this stage. X supports replies and profile follows.

An introduction route requires a public interaction with an identifiable LinkedIn connection. Circle shows the exact evidence. Ask that contact privately if they know the person and can check whether an introduction is welcome. The message requests permission. It never introduces the two people automatically.

## Automation and approval

**Daily suggestions** can queue one Discover card per day during a daily brief or monitor run. It rotates groups, prefers relevant recent evidence and keeps four slots free in the shared daily budget. A discussion can progress to an invitation suggestion when the person later joins one of your public threads or you record a conversation. Conversation drafts require approval in Today. **Monitor only** keeps this ranking available and turns off daily conversation drafts. Network growth has separate controls above.

A changed source, withdrawn public visibility, changed recipient or expired proof can invalidate a draft at approval or delivery. Use Discover to check the new evidence. The app cannot establish a complete picture of a person’s network from a sampled feed.
