# My agent

Open **My agent** after pairing LinkedIn or X in **Settings → Accounts**. Circle automatically reads the paired accounts and uses your selected OpenAI connection to build writing profiles. **Ask Me** shows progress and recovery options.

![Starting with your own writing](images/interview-setup.png)

## Start with your evidence

The [Ask Me](Interview.md) screen explains the observations behind your writing profile. The LinkedIn interview is optional. Questions can refine a goal, priority or writing preference.

![Interview with a fictional owner](images/interview.png)

A private answer can guide planning. A connected planner can receive that answer. For an eligible answer, you can separately allow its use in public writing. A model’s guess about you is never treated as a saved answer. Deeper profile interpretation is optional.

## The daily plan

**Plan now** and the daily brief compare your goals with ranked [Opportunities](Opportunities.md) and cited research from the past week. A local pass can connect two items from different areas on a recognized subject. A connected [writer](OpenAI.md) can suggest up to three initiatives with two to four steps each. The plan gives a reason, a competing interpretation and an observable result to look for. Weak evidence can yield an empty plan.

![A plan connecting a public source and a draft](images/agent.png)

For example, you might see an engineer on X question the reliability of AI code review. You also have a LinkedIn draft praising faster code reviews. A plan might suggest comparing the failure described in the thread with the evidence in your draft. You could sharpen the post by asking which defects a human spotted. If an existing contact works on the same problem, open [Ideas](Ideas.md) to prepare a personal email with the source and your own take. Check the recipient, sender, wording and URL in Today before approving it.

- **Open** takes you to the source workflow. An unavailable step asks you to check the evidence again. **Mark checked** records your review of a supporting item.
- **Review card** opens that draft in Today. Changing the draft invalidates the old reference. A confirmed or closed card updates plan progress.
- **Redirect** pauses the initiative and saves a note for planning. The planner has room for six recent notes. **Pause**, **Resume**, **Finish** and **Dismiss** change the plan. Cancel any scheduled delivery separately in Today.
- Active plans expire after seven days. Circle retains up to 24 plans for 30 days. It suppresses repeat titles for a week.

Planning selects from available evidence and supported workflows. It cannot authorize a send, choose an arbitrary browser action or run generated code. Some steps require you to open a workflow and prepare a card. Daily posts, replies, eligible discovery drafts and other enabled routines can also generate review cards on their own. A plan, a research result and an interview prompt each use zero approval slots. Actions entering Today reserve one of 20 regular slots, except LinkedIn invitations and X follows, which have separate daily limits of 20 and 5. See [Discover](Discover.md) for these settings.

## Choosing daily posts

With a connected writer and the automatic mix enabled, the planner compares up to 36 eligible public stories, active network topics, recent public writing and earlier review decisions. It can assign each topic to an eligible platform with an original angle, or leave slots empty. Timing, account availability and daily limits still apply. The plan reserves no permission to send. Fixed mix and disconnected drafting keep their existing selection rules.

## From a conversation to a review card

At the daily check, a recent, confirmed conversation can lead to a private follow-up. For example, Casey asks about the timing of the GTA 6 release on your LinkedIn post, you approve a reply, and another developer publishes a new observation on X the next morning. Circle can prepare a short email to Casey with that link and a question. Your review shows the actual recipient, source and wording.

Circle looks for a specific shared subject between a recent exchange and a public source from the past 48 hours. The source must have appeared after the exchange. A follow-up waits at least 18 hours and expires after seven days from the exchange. Starred contacts, fresh exchanges and sources on a different platform get priority. Recent private sharing suggestions give the same person a 14-day break.

The daily planner needs a writing profile, a connected writer, an active relationships goal and enough review time. It can propose one follow-up per day. When there are several options, it presents up to 24 anonymous contact and story pairs for comparison, with at most three per contact. The model can choose one or skip them all. For a single match Circle goes straight to drafting. The writing request includes only the selected source, matching topic, recipient name and writing examples. The writer chooses an available delivery channel. It omits contact notes and the original private correspondence. The writer may skip a weak match. Circle checks for a newer response, a changed source or a different recipient before delivery.

A ready campaign can also enter review automatically. The agent considers ranked campaigns that you have not hidden or snoozed. It selects at most one per day within your existing platform post count, daily time budget and 20-card limit. Each draft needs approval. Declining a draft keeps its slot reserved for the day.

## What to review

| Workspace | What to inspect | What to do next |
| --- | --- | --- |
| [Strategy](Mission.md) | Progress on influence, business, relationships, expansion, intelligence and personal brand | Set targets, change the writing mix, adjust tone or pause one initiative |
| [Discover](Discover.md) | A public contribution by a potential contact and the reason it looks relevant | Watch the person, join the discussion, or ask a mutual contact whether an introduction might be welcome |
| [Business Radar](Radar.md) | Evidence for a lead, its freshness and what could invalidate it | Investigate a public topic, add a private note, watch, dismiss or prepare a question |
| [Research](Research-provider.md) | Numbered sources, dates and any failed refresh | Open the original, edit public search terms, or watch a search |
| [Briefing](Strategy.md) | A shift in a conversation, your past view and competing explanations | Check a prediction or continue a discussion |
| [Impact](Editorial.md) | Available outcomes of confirmed posts | Compare who joined the conversation and how your writing performed |

[Strategy preview](images/mission.png) · [Discover preview](images/scout.png) · [Business Radar preview](images/radar.png) · [Research preview](images/research.png)

## Challenge a draft

In **Today**, expand **Challenge my draft** on a post. The local check highlights a possible weakness, a counterargument and a suggested edit. With a connected writer, you can ask for a deeper critique. The daily plan can request one such review on an eligible draft. Its response belongs to the specific revision. Use **Adjust** to decide what changes. Circle returns the revision to you for approval.

![Editorial feedback in Today](images/critic.png)

## Automation and cost

Keep Circle running and enable the daily brief under **Settings → Daily routine**. Keep the signed-in tabs available for browser checks. The morning routine starts at or after 8 AM local time. An eligible planning stage that had to wait for an imminent delivery or missing profile evidence can resume later that day. **My agent → Preferences** controls daily planning and editorial challenges. **Pause agent** holds future deliveries across workflows.

- Automatic profile generation requires the selected OpenAI connection. Requests use its plan quota or project billing. Only your saved public answers may be used as explicit personal guidance in writing.
- **Research → Search preferences** controls daily topic checks and research for eligible drafts. With a connected writer, the agent can plan several searches and follow links across public HTTPS sites. Writer calls use your selected plan or API allowance. Hosted OpenAI search requires an API project and explicit opt-in. See [research limits and costs](Research-provider.md).
- A search can be incomplete. Failed refreshes keep the previous dated result, marked stale. Public discussion and business rankings depend on visible, dated evidence.
