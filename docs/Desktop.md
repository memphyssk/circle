# Finding your way around Circle

Press **⌘K** or choose **Search**. Enter a tool name or a contact’s name, company, role, email or handle. Use **↑** and **↓** to move through matches, **Return** to open one and **Esc** to close search. The search runs against this workspace and never sends anything. In the personal workspace, entering **Telegram**, **Threads**, **Gmail**, **LinkedIn**, **X** or **OpenAI** jumps to that account’s settings.

![Quick search in the demo workspace](images/quick-find.png)

## The four screens

| Shortcut | Screen | What’s inside |
| --- | --- | --- |
| ⌘1 | Today | Daily review, then Brief & tools for Opportunities, [Discussions](Discussions.md), Studio, Formats, Ideas and Amplify |
| ⌘2 | People | Calendar, Contacts, Relationships, Memory, Discover and Business Radar |
| ⌘3 | Intelligence | Overview, Feed, Topics, Research, Sources, Briefing and Impact |
| ⌘4 | Agent | Plan, Ask Me, Strategy, Activity and Log |

**Settings** is at the bottom of the sidebar. **⌘,** opens it. Choose **Accounts**, **Daily routine**, **Cloud** or **This Mac**. In the demo, Settings lets you switch back to the personal workspace.

## Watching the agent

Open **Agent → Log** or press **⌘K** and search for **Log**. During a scan you can see which page is active, how far Chrome scrolled, whether it stalled and how many new items arrived. During publication, look for the model’s choice, the browser click and the confirmation. A click alone does not establish delivery. A confirmed original and a failed follow-up appear separately.

![Example session with synthetic events](images/live-log.png)

Use the source and status filters or type a search term. **Pause view** holds the display while the agent keeps working. **Copy log** copies the filtered rows. **Clear log** clears the session display and leaves delivery history in **Activity** intact.

Circle keeps up to 800 events in memory in the personal workspace. The log shows page categories and action names. It omits the page address, post text and account names. It is excluded from backups and Railway. Closing the app ends the session.

## Reviewing the day

When you first open Circle, **Today** shows your profile setup. Once drafts arrive, you see the top three pending cards. Expand the list to see the rest. The order considers urgency, recent conversations, starred contacts and feedback. The daily total includes cards you’ve already handled. A post with tags and a follow-up comment uses one of the 20 regular daily slots. LinkedIn invitations and X follows have separate counters for up to 20 and 5 per day respectively.

- **↑** and **↓** move between cards.
- **E** opens Adjust. Give a direction by voice or text.
- **S** toggles selection for cards that support batch approval. Choose **Review selected** to inspect the group before approving. A changed revision drops out of the selection.
- **⌘Return** approves the displayed card. **⌘Delete** denies it. An approval can send immediately.
- **Review** contains drafts, scheduled and in-progress actions, and unsuccessful deliveries. Earlier unresolved attempts appear here as well. **Done** contains today’s verified deliveries. **Agent → Activity** keeps the history, including denied and dismissed cards.

To add a source, use **Intelligence → Sources**. To prepare a post yourself, press **⌘N** or search for **Studio** with **⌘K**.

## Retrying a delivery

Open **Today → Review**. The card shows the delivery result and any reason the action is waiting. A failed reply has a **Retry reply** button. Selecting it authorizes the agent to look for an earlier delivery first and retry the approved action if appropriate. No extra card is created. If the original was from another day, it counts toward today’s limits.

![Retry an X reply from Review](images/failed-x.png)

If the original was confirmed, the card offers only the missing follow-up. **Resume thread** starts from the last verified X entry. A failed source link uses **Retry link reply** on X or **Retry link comment** on LinkedIn. An X or LinkedIn retry uses the agent to compare the visible evidence and the approved action. Other services can still request confirmation of an uncertain delivery.

![A verified original with its link reply still to send](images/retry-link.png)

**Dismiss** removes the item from Review and leaves its history in Activity. Only verified deliveries move to Done. No retry is initiated by installing the update.

## Giving directions

1. Choose **Adjust**. Type your request or choose **Record direction** to speak for up to 55 seconds. Allow microphone and speech recognition when prompted. Stop and choose **Use direction** to insert the transcript.
2. Choose **Revise draft**. Circle treats the instruction as feedback, even if it is only a few words. The previous version cannot be approved while the rewrite runs. If the rewrite fails, it remains available.
3. Review the new card, including its destination, media, mentions, follow-up and timing. Approve, adjust again or deny. Each revision uses the same daily slot.

![Voice feedback in Adjust](images/adjust.png)

Try “Challenge the premise and make the illustration drier,” “Turn this into a three-part X thread,” or “Make it a warmer email and send it at 4 pm today.” A connected writer is required for substantive rewrites. Basic changes such as shortening and scheduling can work offline.

A public reply with suitable evidence can become a standalone post on a connected account. Private conversations stay private. Attributed and specialized packages keep their original destination. Use **View package** for precise format controls. For a discussion marked **Finish on site**, approval opens the original thread and you submit the reply there.

## Setting the daily routine

Open **Settings → Daily routine** or click the review time estimate. Choose an objective, planning mode, time budget and local briefing time. **Autonomous** lets Circle plan, look for new ideas and search discussions. **Focused** keeps routine checks and scheduled posts. **Keep individual settings** preserves your current mix. The daily checks switch controls scheduled runs.

![Daily routine settings](images/review-options.png)

One minute allows up to four automatically prepared cards. The default five minutes allows up to 20. This is a planning estimate. Shortening it leaves existing cards intact. You can use spare slots manually up to the daily limit. [Telegram](Telegram.md) uses the same order and defaults to 9 am local time. For a scheduled briefing, keep Circle open on an awake, connected Mac.
