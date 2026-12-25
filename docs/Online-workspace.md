# Circle online workspace

Version 0.38.18 supports a private, single-owner service. It runs one engine on one Railway replica with one persistent volume. Only one Mac can control it at a time. This release has no public signup, team accounts or multi-tenant routing.

## What runs where

| Component | Responsibility |
| --- | --- |
| Railway service | Scheduling, account pairings, contact graph, reviews, revisions, jobs, approvals, delivery status and history, samples, saved analysis, imported records, provider settings, feed records and attachments |
| Mac app | WebKit UI, file selection and archive parsing, local Google sign-in callbacks, optional on-device browser choices, iPhone pairing |
| Chrome Bridge and native relay | Authenticated connection to Railway, signed-in tabs, account and destination checks, managed screenshots, page reads, one-use delivery permission, visible receipts |

The server uses the same Go application engine as local mode. Encrypted SQLite state and separate encrypted feed records live under the volume mount. Closing the window does not erase the board. The service ticks every ten seconds. The first tick starts opening a large feed archive. During startup the live post count can briefly show zero while the encrypted records load. Feed writes wait for this step. Chrome connects to Railway through its native relay, independently of the desktop window. Live reads and publishing require a running signed-in browser, a matching extension and a verified pairing. When that browser is on the Mac, the Mac must stay awake. A worker on another host can keep operating while the Mac is offline. On-device writing still needs the Mac. An interrupted submission must be reconciled before another attempt. After a connected session drops, the Mac retries after 2, 5, 10, 20 and 45 seconds. Each attempt requires the same service origin and valid credentials. Chrome may take another minute to reconnect. The client never replays requests after a disconnect. Check Activity and Done before approving a retry.

Circle stores committed work. Uncommitted archive previews, ephemeral UI selections, raw live log entries, temporary draft checks, pairing codes and transient browser observations follow their individual session lifetimes. Save the draft inspection before restarting the service when investigating a failure. Browser cookies stay in Chrome. A configured provider may receive selected content and permitted screenshots. The optional Apple browser model uses text and bounded choices. It handles navigation, approved one-to-one LinkedIn messages, and standard X image posts and replies on supported Macs. Automatic personalized drafting, research synthesis, vision interpretation and other publishing formats still need a configured provider. See [navigation and publishing](Navigation.md).

**Where imports go.** LinkedIn exports are parsed on the Mac before supported rows go to the server for preview. Calendar imports send the ICS text. Sources uploads the complete file to the server for parsing. Saved notebook entries and parsed messages are encrypted in your online workspace. [Sources](Sources.md) details the retention limits.

### Measuring published posts

Impact shows cumulative counts for LinkedIn posts checked in the last day, with one reading per post. The private analytics link must match the activity when the counter is beside the link. A missing reaction count stays unknown. A post with only a relative date can appear here. It cannot enter a fixed-age comparison without a precise publication time.

Where X omits views on the profile, an owner read can follow up on four public status links from the same verified profile read. Each detail page must show the same owner, status, exact time and view counter linked to that status. The browser never opens a private analytics page or edits a post. Circle can collect an early view count and a separate one at 24 to 48 hours. It preserves any likes or replies already measured. A page with an open draft or dialog stops the lookup.

### When Chrome stops responding

The independent relay connects to `/v1/browser`. Railway admits a single worker, checks its scoped credential, installation and version, and clears stale account observations on disconnect. The relay ends its session if Chrome is silent for 100 seconds. Chrome can create a fresh connection. A managed LinkedIn feed may refresh once for a missing identity marker. A sign-out, another account, or user takeover stops the read.

## Dedicated browser setup

A Mac already configured for Railway needs no additional credential. To move Chrome to a private Linux x86_64 desktop, use the matching worker archive. The archive contains the relay, installer and unpacked extension. Use a separate account and volume for each owner. Each owner needs independent Railway secrets, a distinct service origin, and their own Chrome profile.

1. In the source folder run `python3 tools/browser_worker.py --build /path/to/new-worker-directory` if building locally. Use Go and Python 3.9 or later. A prebuilt worker archive skips this step.
2. On the paired Mac run `python3 tools/browser_worker.py --issue "$HOME/circle-browser-grant.json"`. Deliver only this private file to the owner’s Linux account over a private authenticated channel. Never transfer browser storage or the desktop configuration. Keep the grant outside release archives. A worker can see assigned work and return observations. Treat its credential as sensitive.
3. On the Linux desktop extract the archive. Run `python3 install.py /path/to/circle-browser-grant.json` as the browser user. Add `--browser chromium` for Chromium. Use a private file with mode 0600. The installer refuses an existing installation. Remove the transfer copy once installed.
4. Finish any active work, then disconnect the previous worker. In the new browser enable Developer mode on the Extensions page, choose **Load unpacked** and select the printed Bridge directory. Sign in to both networks on that desktop. In Circle, verify the identities, pair the new installation, and check the screenshot settings. Do a read before approving new work. Leave the browser running and disable sleep on that host.
5. The desktop token also determines the browser grant. Rotating that token requires issuing a new grant. No remote browser control port is required.

## Operating checks

Run these commands from the paired Mac. Each uses the existing private workspace configuration. Reports exclude page text, names, credentials and URLs.

```sh
python3 -B tools/checks.py --start
python3 -B tools/checks.py --all
python3 -B tools/checks.py --rehearse
python3 -B tools/checks.py --followup --start
python3 -B tools/checks.py --followup --all
```

The first command starts a 72-hour window once. Railway saves encrypted samples roughly once a minute and keeps them across restarts. The operator can optionally start a separate validation after the queue is clear and both accounts are ready. A repeated start leaves an active window unchanged. The original report remains available. A report contains the current live status alongside historical counters. A completed run needs review for a gap over two minutes, more than two consecutive impaired samples, a failed scheduled read, unresolved partial coverage, missing scheduled lanes, or no observation with the desktop closed.

The rehearsal opens a temporary encrypted SQLite copy without a sender or scheduler. It checks database integrity, the newest journaled board against live state, feed rows, archived feed versions and health samples. It removes the temporary copy. Separately test recovery from a hosted volume backup before relying on disaster recovery. Keeping the encryption key is essential.

The journal deduplicates and encrypts the committed working board, starting with the board available at upgrade. Feed revisions survive updates and normal age-based pruning. Credential settings stay outside the board journal. Explicit owner removal can erase that owner’s archived feed. Data pruned before the upgrade cannot be reconstructed from this journal. The paired desktop credential can read a board revision at `/v1/history/board/ID` and an older feed record at `/v1/history/feed/ID`. These responses can contain personal details. Keep them out of logs.

## Verifying a restored backup

Use Railway’s [restore to a new service](https://docs.railway.com/volumes/backups) option. Check that the only pending change is the new service with a separate volume. Commit the attachment with deployment skipped. Never start the normal Circle process against the clone. The restored settings can include working provider grants.

Build the separate verifier in a clean staging directory. Set `RESTORE_SERVICE_ID` to the new service identifier. Use a staging path outside the project.

```sh
stage=$(mktemp -d)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false \
  -ldflags="-s -w -X main.target=${RESTORE_SERVICE_ID}" -o "$stage/check-restore" ./cmd/recovery
chmod 0755 "$stage/check-restore"
printf '%s\n' 'FROM alpine:3.23' 'COPY check-restore /check-restore' 'USER 65532:65532' 'ENTRYPOINT ["/check-restore"]' > "$stage/Dockerfile"
```

Deploy only that staging directory to the new service. The verifier checks the service ID, copies the restored database and its write-ahead log to private temporary storage, verifies the copy with the original storage key and reports aggregate counts in the logs. It exposes only `/healthz`. Compare the counts to the backup time. Remove the temporary service and its restored volume after the exercise. Verify that the production service still owns its original volume.

## Connect a Mac

The optional **Rewrite on Mac** editor in Mac build 45 also works without a cloud writing provider. It uses platform-specific style descriptors for an on-device wording preview. Saving sends the revision to your workspace. See [what the local editor can change](Editorial.md#rewrite-on-mac).

1. Install the matching macOS app and Bridge. Put a private file named `workspace.json` in `~/Library/Application Support/Circle/`. The file must have mode 0600 and be a regular file. It contains the keys `URL` (an HTTPS origin without a trailing slash), `Token` (the workspace desktop secret) and optionally `OnDevice` (a Boolean).
2. Keep the token out of source, builds, screenshots, logs and support tickets. It grants access to the entire workspace. Never put a Railway account token or the data encryption key in the desktop file.
3. Reopen Circle. Check **Settings → Cloud** for the online workspace address and **Accounts** for both paired identities. A missing file starts the separate local workspace. Invalid settings or an unreachable service should show a connection failure. Reconnect and inspect Activity before retrying any action. Configuring a server does not merge an older local database.
4. For personal, self-hosted use, select **Accounts → OpenAI → Continue with ChatGPT**. Review the selected identity and grant. The Mac completes the local callback and transfers the selected registration over the authenticated connection. The workspace stores it encrypted and owns refreshes. See [account setup](OpenAI.md). An API key remains optional. Gmail, Calendar, Telegram and Threads each have separate connections.
5. For [iPhone review](Phone.md), select the Mac’s private Wi-Fi address. The Mac serves the temporary page, validates the one-time pairing and forwards only requests from a confirmed session. Pause, workspace change, expiry and desktop disconnection end access. No public phone endpoint is created.

## Operate the service

Build in a fresh directory outside the checkout with `bash tools/build-workspace.sh "$stage"`. Upload that directory only. It contains the Linux binary, startup script and Dockerfile. Never upload the source workspace or private desktop settings as a deployment context. The existing Circle Cloud backup client is a separate optional integration.

- Mount a persistent volume at `/data`. The start script checks the mount and runs the service as an unprivileged user. Use one replica. Rolling a volume-backed instance can briefly disconnect the desktop. Match the workspace time zone to the owner's scheduler with `TZ`.
- Set `PORT` to 8080 and use Railway HTTPS termination. Configure separate, independently random 32-byte secrets in lower-case hex as `CIRCLE_STORAGE_KEY` and `CIRCLE_DESKTOP_TOKEN`. Preserve the storage key separately from the volume in a secure recovery store. Losing it prevents recovery. Changing it in place does not re-encrypt existing data.
- `GET /healthz` reports version and readiness. `/v1/desktop` requires a WebSocket upgrade, matching version, application origin and a bearer credential. No user data is served by the health check. Update both sides together.
- To revoke Mac access, replace the desktop token in Railway, deploy and update the private Mac file. Keep the storage key unchanged. Rotate Railway administration tokens separately through [Railway account settings](https://railway.com/account/tokens). The running service has no need for a Railway administration token.
- Persistent storage is distinct from a recovery backup. Enable [daily volume backups](https://docs.railway.com/volumes/backups) and prove recovery with an isolated clone and the original storage key. Disable all outbound jobs in the recovery environment. Check the service and volume bill in Railway.
- For rollback, retain the matching binaries, configuration and a compatible volume snapshot. A local app launched without its workspace file has a different ledger. Never use that separate ledger to retry an online submission.

## Developer checks

For an optional live public feed check, run `python3 -B tests/live_subscriptions.py` against the built helper. Run `CIRCLE_TEST_PUBLIC_FEEDS=1 go test -race -count=1 -v -run '^TestHostedPublicSubscriptions$' ./internal/workspace` to check the same feeds through the service. They use independent temporary directories and fetch YouTube, Substack and podcast metadata. The service test generates three illustrated, unsent drafts and verifies their recovery after restart. External availability and feed sizes affect these checks.

The hosted adjustment check uses a synthetic card, a temporary encrypted database and a loopback WebSocket server. Set `CIRCLE_TEST_PYTHON`, `CHROMIUM_PATH` and `CIRCLE_TEST_CHOICE` as described below, then run `go test -race -count=2 -v -run TestHostedAdjustment ./internal/workspace`. The real Apple model must be available. The test verifies a single edit, no approval, the original image, schedule and source, and the saved revision after restart.

Run `go vet ./...`, `go test -count=1 ./...`, and `go test -race ./internal/workspace ./internal/bridge ./internal/storage`. The workspace tests use temporary directories, ephemeral sockets and synthetic records. They exercise authentication, exclusive sessions, encrypted restart, Chrome disconnect, private configuration, Google reply correlation, archive staging and phone session revocation. They do not authenticate a real Google account or pair a physical phone.

For the optional isolated X integration, set `CIRCLE_TEST_PYTHON` to a Python executable with Playwright, `CHROMIUM_PATH` to Chrome, and `CIRCLE_TEST_CHOICE` to the installed `Circle.app/Contents/Helpers/choice` executable. Run `go test -count=2 -v -run TestXApprovalBridge ./internal/app`. Without the choice executable, a deterministic test selector handles browser decisions. Chromium uses synthetic pages and an isolated profile. No personal account is opened.
