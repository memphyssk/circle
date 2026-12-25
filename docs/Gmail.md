# Connect Gmail or Google Workspace

Circle uses Google's hosted Gmail MCP service. The Mac opens your normal browser for consent. In an [online workspace](Online-workspace.md) the Mac returns the approved grant to your service, which connects to Gmail and stores credentials and synced records encrypted. In local mode the engine runs on your Mac. This build has no bundled Google credentials.

**Test status**  
The adapter has been tested with simulated Google responses, including one-time Google confirmations for both replies and new messages. No live mailbox has been read and no message has been sent during development. Verify your project and account with a test conversation before relying on scheduled actions.

## Set up one account

1. Follow [Google’s Gmail MCP setup guide](https://developers.google.com/workspace/gmail/api/guides/configure-mcp-server). For your own Google Account, choose **Personal mode** and **Desktop app**. Personal mode is limited to the project creator's account. Use a separate project for other users. A managed Workspace account may require administrator approval.
2. Check that the **Gmail API** and **Gmail MCP API** are both enabled in that project. In Google Auth Platform, choose a desktop OAuth client and select **Use this client for an AI-powered agent**. If an old client does not offer that choice, create a new one. Use the desktop flow with a loopback redirect. Do not configure a web callback or provide a service account file.
3. In Circle's personal workspace, open Settings and enter the Google **client ID** and **client secret** from that desktop client. Keep these out of chat, issue reports and source control. Sending access starts selected for a new account. Leave it selected for live replies and new messages or clear it for reading only. Each message still requires a card approval.
4. Sign in through the browser with the intended mailbox and review the requested scopes. Return to Circle and confirm the email address. A temporary listener on 127.0.0.1 handles the return for up to four minutes. Leave Circle open until it finishes.
5. Refresh Gmail. Open an original conversation and check the matching sender before starring the person. A Circle star belongs to the contact. It does not change a Gmail label or star.
6. If you connected for reading only and want to send mail, reconnect the **same account** with sending enabled. Verify the destination and text in Circle. If Google shows an additional prompt, check it separately. The adapter only requests approval for this one operation.

| Permission | Purpose |
| --- | --- |
| `openid` and `email` | Check the verified Google email address and stable account identifier during connection and after token refresh. |
| `gmail.readonly` | Search threads and fetch plain text. The grant covers the mailbox. The app narrows each request through Gmail queries. |
| `gmail.send` | Optional. Send an approved reply or start a new message to one recipient. |

Changing the local sending option prevents dispatch from Circle. To withdraw Google's grant, disconnect in Circle and remove the app under [Google Account connections](https://myaccount.google.com/connections). Revoke with care if you reused a project for other clients. Google can revoke the project's grants together.

## What happens during a check

The adapter paginates a Gmail query, fetches each matching thread and selects its latest incoming message. It deduplicates thread and message IDs within the check. A thread may match an older message from another sender, so use the sender on the returned message to identify the person. Circle checks up to 24 recent inbox threads from the past 14 days, excluding social and promotional categories. Star a sender in People and refresh Gmail to see eligible replies.

Gmail may filter protected, confidential or suspicious mail before returning results. A zero omission count cannot establish complete coverage. A refresh also has a caller-selected thread limit of up to 200. Additional pages and interrupted refreshes are flagged separately. A mail thread can contain quoted text from other people. Verify any claimed commitment against the linked message.

Circle can propose a reply only to a direct, unambiguous inbound message with text. Group addresses, CC lists, BCC-only deliveries, delivery to a different alias, and messages already followed by a sent reply are ineligible. Gmail's thread service excludes unsent drafts. Check for any unfinished draft if composing outside Circle.

## Starting a new email

Circle can draft a new message even when there is no unanswered Gmail conversation.

1. In **People**, check the contact's email address. Add a note about their interests if it would help Circle choose a relevant article.
2. In **Ideas**, select **Email** under **Send via**. Pick a recipient and a public source or let Circle suggest a match. Choose **Find opportunities**.
3. In **Today**, check the sending account, full destination address, subject and body. Keep the original source link on its own line after a blank line at the end. Adjust the draft or approve it. If Google requests additional confirmation, only approve a prompt that matches the card.

If no draft appears, check that sending is enabled and the contact has an email address. Recently suggested contacts have a 14-day break between suggestions. If a source becomes unavailable or the recipient changes before dispatch, prepare a fresh suggestion.

- Use a single plain email address without a display name, address list or group syntax. Circle rejects the connected mailbox and common self-address variants, including plus tags and dotted versions of personal Gmail addresses. It cannot identify every alternate mailbox, forwarding rule or distribution list behind a single address.
- Enter a single-line subject up to 240 Unicode characters and a plain-text message up to 3,000 characters. Line breaks are supported in the message. The adapter preserves the reviewed text and does not append a signature.
- Circle uses Google's `send_message` operation with a single To address and empty CC and BCC lists. It supplies no custom headers, HTML, attachment, existing draft ID, message ID or conversation ID. Gmail decides how accepted messages appear in conversation view.

## Sending and recovery

Circle checks the verified account address and Google identity with a refreshed token before sending. It rechecks the card immediately before each write, including after a Google confirmation prompt.

For a **reply**, the adapter fetches the latest thread before each attempted send and again after any provider approval. A changed subject, different sender, missing or different last message, incomplete thread, or intervening manual reply stops the operation. Google receives the selected message ID, one explicit recipient, empty CC and BCC lists, and the reviewed plain text. No automatic signature, attachments or reply-all are added.

A successful receipt confirms Gmail accepted the message. New mail requires both a message ID and a thread ID. A reply must also match its original thread. Delivery can still fail. Google has no atomic check-and-send operation here, so a reply arriving between the last check and the write remains possible. An interrupted or unrecognized response after dispatch has an **unknown** outcome. Check Sent for the exact recipient, subject and text. For a reply, also check the original conversation before deciding what to do. The adapter does not automatically retry uncertain writes.

| Symptom | Action |
| --- | --- |
| Consent fails or a grant expires | Verify the OAuth client type, project, permissions and selected account. Reconnect in Circle. |
| Google requests confirmation | Review Google's prompt in the app. If the check was unattended, rerun it while present. Refusing ends the attempt. |
| An administrator blocks an operation | Ask the administrator whether the app is approved for the organization. Circle cannot override the policy. |
| The original message changes | Review the current conversation and create a fresh suggestion. |
| The refresh stops or hits a quota | Treat coverage as partial. Refresh after the limit clears. Do not infer inactivity from missing mail. |

## Developer notes

Keep the entire returned `gmail.Config` in protected storage. Bind the account, destination, subject, message body, expiry and any original-message evidence to the approved revision. Call `ValidateNew` on new messages before approval. Persist dispatch intent before calling `Send` for a reply or `SendNew` for new mail. Both use the app's `WithSendGuard` callback to check that the approval is still valid immediately before a write. Treat `ErrUnknown` as a request for manual reconciliation. `WithConfirm` receives plain display text for a user decision. Never pass that question to an AI model to answer. With no callback, an additional confirmation stops the operation.

If Google rotates the refresh token, `WithTokenUpdate` receives the updated configuration. Save it atomically only if the expected account and original grant are still current. Without a successful save, the operation stops and reconnection is required. Never log the credentials, authentication URL, approval state, or original message bodies.

An AI service that processes Gmail content must meet Google's applicable use, transfer, storage and model rules. Check data isolation and retention before enabling private correspondence in a cloud model. Keep public writing and image prompts independent of private mail. For broader distribution review OAuth verification, restricted scopes and assessment requirements separately. Google has announced new external agent requirements from 1 February 2027. This adapter already uses the hosted MCP path.

Run the fixture tests from the project root with `go test -race ./internal/gmail`. They use a loopback OAuth callback and a fake HTTP transport for Google. No live credentials are needed.

## Google references

- [Desktop OAuth, PKCE and token revocation](https://developers.google.com/identity/protocols/oauth2/native-app)
- [Personal mode and verification exceptions](https://support.google.com/cloud/answer/13464323)
- [Plus addresses](https://support.google.com/mail/answer/22370) and [dots in personal Gmail addresses](https://support.google.com/mail/answer/7436150)
- [Gmail scopes and verification](https://developers.google.com/workspace/gmail/api/auth/scopes)
- [MCP confirmation and admin controls](https://developers.google.com/workspace/guides/mcp-elicitation)
- [Thread search](https://developers.google.com/workspace/gmail/api/reference/mcp/tools_list/search_threads), [thread retrieval](https://developers.google.com/workspace/gmail/api/reference/mcp/tools_list/get_thread), [reply](https://developers.google.com/workspace/gmail/api/reference/mcp/tools_list/reply) and [new messages](https://developers.google.com/workspace/gmail/api/reference/mcp/tools_list/send_message)
- [User data policy](https://developers.google.com/workspace/workspace-api-user-data-developer-policy), [AI and limited use](https://support.google.com/cloud/answer/13463817?hl=en) and [Workspace agent requirements](https://developers.google.com/workspace/guides/quota-usage-tiers)
