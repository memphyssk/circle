# Publishing to Threads

In Circle, press **⌘K**, choose **Threads**, then open **Connect Threads**. The workspace engine connects to Meta directly. It runs on your service in [online mode](Online-workspace.md) or on the Mac in local mode. The Chrome extension can continue handling LinkedIn and X.

## Connect once

1. In the [Meta developer dashboard](https://developers.facebook.com/apps/), use an app with the Threads use case. For a personal app in testing, add your Threads profile as a tester and accept the invitation in Threads.
2. Generate a **Threads user access token** with `threads_basic` and `threads_content_publish`. A long-lived token reduces how often you have to reconnect.
3. Paste the token and choose **Verify & connect**. Check the displayed handle. The connection test reads your identity only. Meta checks publishing permission when you first send a post.
4. When the token expires, open **Manage connection** and choose **Verify & replace**. Circle stores the token in the encrypted workspace. Reconnect after restoring an export that excludes credentials.

## Prepare and approve posts

- **Today → Studio → Threads** lets you prepare a post from a topic or write your own text. A connected AI writer can use your existing short-form or LinkedIn examples.
- **Adapt for Threads** on a LinkedIn or X draft creates a separate review card. With no AI writer connected, a short draft can keep its original wording. For longer posts, connect a writer or edit the text in Studio.
- **One Threads draft in the daily brief** is enabled when you connect. Enable **Run daily checks** under **Daily routine** for automatic preparation, or run a brief manually. A fresh eligible topic and free review slot are required. The limit is 20 cards across all channels, including up to four Threads originals.
- Threads supports one English text post per card, up to 500 weighted characters. Emoji can count as multiple characters. Artwork, tags and follow-up links stay off Threads. A source may appear as background in the review.
- Review the exact wording and handle. **Adjust** can revise the wording or schedule a time today. **Approve** publishes using the account's visibility setting. Keep the workspace engine running for scheduled delivery.
- **Activity** records the publication ID and a link when available. If delivery is uncertain, check the profile. Circle will not repeat the publish request. Weekly and 28-day reports count confirmed posts separately from LinkedIn or X engagement.

See Meta's [setup guide](https://developers.facebook.com/documentation/threads/get-started), [publishing reference](https://developers.facebook.com/documentation/threads/posts) and [container statuses](https://developers.facebook.com/documentation/threads/troubleshooting).

## Discover discussions

A connected account automatically participates in [Discussions](Discussions.md) scans, independently of the daily posting setting. Circle selects the keywords and filters out your own posts. Meta controls public search access. You can review an idea for a comment, then copy and open the thread. The existing approved publishing flow for original Threads posts is unchanged.
