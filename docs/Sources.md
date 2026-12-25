# Sources

Open **Intelligence → Sources** in the Mac app. Search covers note text, document text, chat messages, sender labels and feed entries in the current workspace. Use **Notebook**, **Chats** or **Feeds** to narrow the results.

In an [online workspace](Online-workspace.md), **Import file** sends the entire selected file to the service for parsing. This includes any additional material inside an archive. Export only the conversation or document you intend to share with your workspace. Chat imports store parsed messages immediately. Document text enters the notebook when you select **Save note**. When the engine runs locally these files are parsed on the Mac.

## Bring in a conversation

1. In [Telegram Desktop](https://telegram.org/blog/export-and-more), open a single chat. In its menu choose **Export chat history**, select the machine-readable [JSON format](https://core.telegram.org/import-export), and skip media. Choose the resulting `result.json`. Whole-account exports and HTML are unsupported.
2. For [WhatsApp](https://faq.whatsapp.com/1180414079177245/), open the chat information or the chat menu, choose **Export chat** and **Without media**. Save the UTF-8 text file or the ZIP containing one TXT file to your Mac. Check the dates in the export to determine whether the month or day comes first.
3. In **Sources → Import file**, select the corresponding chat type and file. Give each WhatsApp chat a unique name and select its date order. Timestamps without time zones use the workspace time zone. Check the newest messages before linking.
4. Set **I am** to your own sender label. Link each relevant sender to a saved contact. If a contact is missing, add them in **People** and reopen the chat. Linked messages appear in relationship history. Circle attributes your outgoing messages to a contact only if there are exactly two senders in the saved history. Skip linking if unrelated people share a label or a group export is incomplete.
5. For updates, export again and repeat the import. Telegram matches chat and message IDs when available. WhatsApp matches the original chat title and requires overlapping messages. It merges exact matches by timestamp, sender and text. Edited messages or a different export format may appear as new entries. Messages missing from a later export stay in Circle until the import is removed or older history rolls off.

Chat access is manual. Circle does not log into either messenger, monitor future messages or send messages through these imports. Media files are ignored. Circle keeps recent text from up to 24 chats, with at most 80 senders per chat, 2,000 messages or about 1.2 MB per chat and about 6 MB total. Individual messages are limited to 3,200 characters. Localized date formats, system notices and media-only messages may be skipped or misread. Use a shorter export if the file exceeds 24 MB.

## Use your own writing

Select **New note**, or **Import file → Document or presentation**. Review the extracted text before choosing **Save note**. Circle accepts UTF-8 TXT or Markdown, DOCX body text and PPTX slide text. It does not extract images, speaker notes, scanned pages or PDFs. Limits are 24 MB per file, 100,000 characters per saved entry, 75 entries and 4 MB total text.

Open a saved note, highlight up to 3,000 characters, and choose **Use selection**. Your connected writer can use this excerpt to suggest two public headlines. Pick or write a headline and choose **Review in Studio** to carry the selected passage into the brief. You still review the post and approve it separately. Notes and chat text never enter the public feed ranking.

## Automatic discovery

Circle discovers sources during the daily brief and when paired accounts catch up. Choose **Discover feeds** or **Refresh feeds** in **Intelligence → Sources** for an immediate pass. No initial subscription list is required.

Circle considers links in public LinkedIn and X posts from the past week, plus TechCrunch, VentureBeat and Hacker News stories from the past 48 hours. It favors sources shared by multiple people, then starred contacts and recent links. It ignores muted authors, private messages, notebooks and imported chats. Disabling feed analysis or external link reading excludes social posts from discovery.

A YouTube channel link, handle or video with readable publisher metadata can identify a channel. Substack discovery recognizes standard publication pages and issue links under `*.substack.com`. Custom domains can be added manually. Discovery strips tracking parameters, checks canonical public feeds and skips unavailable feeds or those without an entry in the past four weeks. Circle reads metadata without following the publisher on your account. If you enabled cloud reading for subscriptions, eligible discoveries enter that list as well.

Circle adds up to three trials each day, with up to eight automatic subscriptions among 20 feeds. A trial lasts one week. When you approve a draft linked to one of its stories, Circle retains the source for four weeks after the draft was made. Retired feeds rest for 30 days. Manual subscriptions take priority and never expire automatically.

- Open an automatic source and select **Keep permanently** to make it a regular subscription.
- Choose **Mute** beside the source to remove it and block rediscovery. Unsubscribing from a YouTube or Substack feed also blocks rediscovery.
- Open **Muted sources** to unmute a publication or channel. You can also subscribe manually to restore it.

## Follow public sources

In your personal workspace, select a platform in the **Follow** row, enter the address and choose **Subscribe**. You can save up to 20 feeds across all platforms.

| Platform | What to enter | What you’ll see |
| --- | --- | --- |
| [YouTube](https://developers.google.com/youtube/v3/guides/push_notifications) | An `@handle`, a channel page, a channel ID beginning with `UC` or its Atom feed URL | Uploads and Shorts with titles, descriptions and video links |
| [Substack](https://support.substack.com/hc/en-us/articles/360038239391-Is-there-an-RSS-feed-for-my-publication) | A publication slug, `publication.substack.com` or its public custom HTTPS home page | Newsletter issues and excerpts from the publication’s `/feed` |
| Reddit | A single public community, such as `r/programming`, or its community URL | Recent discussion titles, excerpts where available and links to the threads |
| Podcast | A public HTTPS RSS or Atom feed URL | Episode titles, descriptions and links |

Circle resolves a YouTube handle at setup and follows the resulting channel ID. If YouTube withholds metadata, use the channel ID or its `/channel/` link. A video page alone won’t identify a subscription. Substack requires a publication address, which may differ from a writer’s profile. Use public URLs without private tokens or affiliate parameters. Circle reads publicly available metadata and text. Audio, video, transcripts and subscriber-only content stay with the publisher.

**Daily checks** on your active Mac refresh all subscriptions. Enable automatic checks for hands-off updates. For an immediate check choose **Refresh feeds**. Each feed holds up to 20 dated entries from a response up to 5 MB. Only items from the last 48 hours enter automatic ranking alongside the built-in news feeds. Identical URLs appear once. Open a subscription, select **View source** or use **Prepare post** to start a draft with the title, evidence and original URL. Older items are available for manual drafting except on Reddit. Editing or publishing a draft follows the usual approval process.

For each subscription, the date shows the latest check. An error means the check did not complete. Circle retains the previous entries for YouTube, podcasts and Substack. Reddit discussion entries expire after 48 hours, are replaced on refresh and clear after a failed check. Removing a subscription removes its items from the active local story list.

### Reddit access on the Mac

Open **Today → [Discussions](Discussions.md)** for discovery without a subscription. Saved communities are optional. [Reddit retired RSS in November 2026](https://support.reddithelp.com/hc/en-us/articles/55472297340308-Changelog-November-10-2026). Circle Bridge opens temporary Chrome tabs and reads public Reddit pages. If you have [Reddit API approval](https://support.reddithelp.com/hc/en-us/articles/16160319875092-Reddit-Data-API-Wiki), you can enable the [installed application OAuth flow](https://github.com/reddit-archive/reddit/wiki/OAuth2#application-only-oauth).

1. Under **Follow → Reddit**, choose **Set up Reddit API access**. The same control appears inside an existing Reddit subscription.
2. Enter your approved installed application’s public client ID and its developer username. Select **Save access**. Neither a Reddit password nor a client secret is required.
3. Subscribe or refresh. Circle uses the app’s identity to request public listings for all your saved communities on this Mac. The temporary access token stays in memory for one refresh. If Reddit declines access, the subscription shows the issue. To switch back, choose **Manage Reddit API access → Use Chrome**.

This integration reads public discussions. Circle uses Chrome’s normal browsing session or the configured read-only API grant. It does not join communities or submit Reddit posts.

## Removing a source

To remove a source, open it and choose **Remove**, **Remove import** or **Unsubscribe**. Existing contacts, drafts and previous decisions remain. Removing a local entry cannot retract text already sent to a provider or published.
