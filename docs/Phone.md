# iPhone review

Circle serves a temporary Safari review page directly from your Mac. Your phone and Mac need to be on the same trusted private IPv4 network. The Mac must be awake with Circle running. There is no public relay, permanent web address, push notification service or separate iOS installation.

In an [online workspace](Online-workspace.md), the Mac forwards confirmed review requests to the service and returns the limited queue to your phone. The temporary certificate, pairing code and session cookie stay between your phone and Mac. Browser delivery still requires Chrome on the Mac.

## Connect

1. In your personal workspace, open **Settings → This Mac → iPhone review**. Resume the agent if paused. Choose the Mac’s private Wi-Fi address and select **Connect iPhone**. Allow local networking on the Mac if prompted.
2. In Safari on your phone, enter the full temporary HTTPS address shown on the Mac, including the port. The certificate is temporary and self-signed. Before sharing the code, inspect the certificate details and match the entire SHA-256 fingerprint to Circle’s display, ignoring spaces and separators. If it differs or you cannot inspect it, stop pairing and use the Mac. Do not install a trust profile or change system-wide trust settings.
3. Enter the 10-digit code on the phone. Check that both screens show the same six digits and that the requesting device address is yours. Click **Confirm matching digits** on the Mac only if they match. The code works once, expires after three minutes and locks after five incorrect attempts.
4. Tap a card. Inspect the account, destination, actual text, attachment, tags, thread, link comment and schedule where applicable. **Approve** can trigger live delivery immediately or schedule it for the displayed time. Check **Activity** on the Mac for delivery results, especially after a connection error.
5. **Deny** rejects a draft. **Adjust** opens one empty field for instructions. Type or use the microphone on your iPhone keyboard, then tap **Request revision**. Try “Turn this into an X thread and make the opening funnier” or “Schedule this for 5 PM.” The Mac interprets the direction against the saved draft. The queue checks for the result and marks the new version for review. Approval always requires a separate tap.
6. **Disconnect iPhone** on the Mac ends access. Pausing the agent or switching workspaces also revokes access. Close the Safari tab when finished. Disconnecting does not cancel an already approved delivery.

## Giving directions

Your iPhone handles keyboard dictation. The page sends only the resulting instructions, up to 1,500 characters, to the Mac alongside the card ID, date and revision. The page does not record audio. The connected writer handles creative changes. Offline, you can still ask to shorten supported drafts, remove a closing question or change the schedule. Times use the Mac’s local clock.

Check the destination, schedule and any new artwork on the revised preview. Private drafts stay with the original recipient. A failed request leaves the original in review. Open **Activity** on the Mac for details.

## Scope and troubleshooting

One paired phone can review today's eligible pending cards, including new arrivals, for up to 30 minutes after confirmation. The Mac checks the session, workspace, date and revision for each decision. Review Formats packages individually on the Mac to see all attachments and poll choices. The page cannot change accounts, export the database or access provider credentials. The review text and images themselves may be sensitive. Keep the tab private.

If the address is unreachable, verify the selected Wi-Fi address, local network permissions, firewall and network isolation. Avoid guest Wi-Fi and public hotspots. Never forward the port to the Internet. If either device changes networks, stop the session on the Mac and start a fresh one.

## Offline development checks

Run these from the Circle source directory with Go and Python Playwright installed. The browser test accepts a Chromium executable via `CHROMIUM_PATH`.

```sh
go test -race ./internal/companion
go test -race ./internal/app -run '^TestPhone'
python internal/companion/test_mobile.py
```

The tests use in-memory TLS, a simulated browser bridge and intercepted mobile Chromium requests. Verify real macOS local-network access, Safari certificate presentation and pairing on your own trusted network before approving a live action.
