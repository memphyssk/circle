# Telegram review

Use a private bot to review today’s Circle cards from Telegram. The workspace engine talks directly to Telegram over HTTPS. An [online workspace](Online-workspace.md) stores the bot token encrypted and runs the bot on your service. In local mode the Mac must stay awake with Circle open. Browser actions always require the paired Mac and Chrome.

## Pair one private chat

1. Open **Settings → Accounts → Telegram review → Set up Telegram**. If the agent is paused, resume it.
2. Select **Open BotFather**, send `/newbot` to [@BotFather](https://t.me/BotFather), and follow Telegram’s prompts. Use a dedicated bot. Another bot service or webhook can interfere with Circle’s polling.
3. Paste the token into **BotFather token** on the Mac. Select **Get pairing link**. Open Telegram and tap **Start** in the new bot chat. If Telegram is on a different device, expand the instructions and send the private command to your own bot there.
4. Enter the bot’s six digits **on your Mac** and select **Pair private chat**. The link works once, expires in five minutes and locks after five incorrect codes. If the chat ID is unfamiliar, cancel the pairing.
5. The bot confirms the connection. Send `/today` for queue counts or `/next` for a full preview.

## Review the daily briefing

At the review time set in Circle, the bot sends a private summary and the first complete draft. The summary counts posts, replies, emails, discussions and other decisions. The time estimate assumes 15 seconds per card. If the engine is offline or the queue is empty, the briefing waits for the next eligible check that day. Circle remembers that it sent a briefing across restarts.

- **Approve** accepts only the version shown. Sending can begin immediately or at the displayed time. The bot advances to the next card. Check Activity for delivery results.
- **Adjust** asks what should change. Reply directly to that prompt with up to 1,500 characters. For example, “Make it less formal, use a sharper opening and adapt this for X.” Circle treats your reply as instructions. The revised package returns for a fresh approval. If revision fails, the original stays available. Use `/cancel` to leave an unanswered adjustment prompt.
- **Voice** works through keyboard dictation in any text reply. When an OpenAI API project is selected for writing, you can also reply with a Telegram voice note up to 90 seconds and 4 MB. Circle sends the audio to OpenAI for transcription using that project. Charges may apply. The ChatGPT plan and image-only keys are separate. A failed transcription leaves the text prompt open.
- **Deny** removes the draft and advances automatically. **Next** leaves it pending. The closing summary lists decisions and known delivery issues.
- **Reddit and Threads discussion replies** clearly indicate manual posting. Approval unlocks a copyable reply and the original link. You submit the reply yourself.
- Standard LinkedIn and X cards, Gmail drafts and original Threads posts can appear here. Review specialized format packages on your Mac. The bot sends the image as a file before the text and includes thread posts, tags, image descriptions and follow-up comments where applicable. Long previews have buttons on the last message only.
- Each button applies to one preview. Buttons expire after 30 minutes or when the day, draft, connection or workspace changes. Use `/next` to refresh.

## Privacy and controls

Pairing authorizes the numeric Telegram account and its matching private chat. Circle ignores groups and forwarded messages. After the daily briefing, counts for new or revised cards are grouped over 90 seconds. **Mute new card alerts** pauses the automatic briefing and these alerts. On-demand review and responses to your instructions still work.

Automatic and requested previews share the destination, account, draft, relevant public context and attachments with Telegram. Bot chats are cloud chats. Circle requests forwarding protection for previews and private data. The approved text of a public discussion reply is sent separately so you can copy it. Circle omits original Gmail message bodies and account credentials. The bot token and owner ID stay in the encrypted local workspace and are excluded from portable Circle backups.

**Pause Telegram** ends the current session. **Disconnect Telegram** also removes the saved bot connection. Neither action cancels previously approved deliveries or deletes Telegram history. Revoke a leaked token with BotFather, then reconnect. After restarting Circle or resuming review, request fresh previews.

## Verification

Run `go test -race ./internal/app -run Telegram` and `python3 tests/telegram.py` from the Circle source directory. The tests simulate Telegram, the browser bridge and Mac controls. To verify a real pairing, start with `/today`, open a draft and choose **Next**.

Telegram’s [bot setup](https://core.telegram.org/bots/tutorial#obtain-your-bot-token), [deep links](https://core.telegram.org/bots/features#deep-linking), [Bot API](https://core.telegram.org/bots/api#getupdates) and [message limits](https://core.telegram.org/bots/faq#my-bot-is-hitting-limits-how-do-i-avoid-this) describe the underlying service.

Voice notes use [Telegram file retrieval](https://core.telegram.org/bots/api#getfile) and the [OpenAI audio transcription API](https://developers.openai.com/api/reference/resources/audio/subresources/transcriptions/methods/create/).
