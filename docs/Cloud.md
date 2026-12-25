# Circle Cloud

One private Railway service holds the five latest encrypted copies of your Circle workspace and accepts scan diagnostics. It can also read public feeds while the Mac sleeps. Use one service per personal workspace. The Mac remains the active writer. Chrome, agent scheduling, account connections, approvals and publishing continue on your Mac.

## Deploy from a Mac

Unzip the release and open **Set up Circle Cloud.command**. The script uses the [Railway CLI](https://docs.railway.com/cli) and opens Railway sign-in if needed. If the CLI is missing, the script can install it with Homebrew after you agree. Select your workspace if prompted. The script creates a project, service, persistent volume and domain, sets separate random service tokens, uploads the server and checks the deployment. No account token goes into Circle.

After a successful check Finder reveals **Circle-Setup.json**. Keep this file private. The deployment folder and setup file are under `~/Library/Application Support/Circle Cloud Setup/`. If setup stops midway, inspect the project before creating another one. The script never deletes a project or volume. For later updates use the existing linked service folder, retaining the existing volume, address and secrets.

## Start the first backup

1. Open **Set up Circle Cloud.command** and sign in to Railway in your browser. The script creates the service and a volume, then reveals **Circle-Setup.json** in Finder. See manual setup below if needed. Running the service and volume incurs Railway charges.
2. On the Mac that already has your data, open **Settings → Cloud → Connect or restore**. Choose the setup file or enter the HTTPS service address and backup token. Enter the separate diagnostics token to enable scan reports too.
3. Choose **Check connection**. An unused service has no saved versions. Select **Save recovery file & back up** and save **Circle-Recovery.json** in a private location. Keep a second copy off this Mac, ideally in a password manager.
4. Wait for **Backed up** and check the timestamp and size. Circle checks for changes every 15 minutes while the personal workspace is open. Use **Back up now** before switching Macs or after major changes.
5. Review the volume capacity and enable daily volume backups in Railway. For a recovery drill, open Circle under a separate, fresh macOS user account and follow the restore steps. Pause automatic backups on the test installation.

**Protect the recovery file.** It contains the private decryption key, service address and access tokens in plain text. Anyone with the file could recover your data. A Railway account, setup file or service token alone cannot decrypt it. Keep the recovery file out of source control, the service build directory, Railway, logs, screenshots and support conversations.

## Restore on a new Mac

1. Close Circle on the old Mac if available. On a fresh Circle installation, open **Settings → Cloud → Connect or restore** before connecting accounts, importing contacts or creating any data.
2. Choose **Circle-Recovery.json**, select **Check connection** and choose a saved version by date and size. Select **Restore selected version**. A failed authentication or integrity check leaves the destination workspace unchanged.
3. Verify contacts, drafts, writing profile and feed history. Reconnect Google, OpenAI and the Chrome extension as needed. Pending approvals return to review. Deliveries in progress at backup time have unknown status.
4. An older version opens with automatic backups paused. Keep it paused until you decide which installation should write future copies. Multiple writers can cause a version conflict. Circle stops conflicting uploads to protect the latest saved data.

Only completed copies can be recovered. The Mac must be running to back up changes. Pausing backups leaves scan reporting independent. Disconnecting from the Mac leaves the remote volume in place. Keep your recovery file until you have a verified replacement.

## Manual deployment

1. In a private Railway project, create one service from the directory containing this Dockerfile, go.mod and Go files. Keep credentials, Circle app files and recovery material outside this directory. Use one Linux replica with the Dockerfile and the included railway.toml.
2. Attach a [persistent volume](https://docs.railway.com/volumes) at `/data`. Allow space for five versions and one in progress. For this release 4 GB gives room for the maximum sizes. The service checks Railway’s injected `RAILWAY_VOLUME_MOUNT_PATH` and the actual writable mount. Leave the image's root startup unchanged. The process prepares `/data/circle-cloud` and switches to UID and GID 65532 before listening.
3. Generate two independent 32-byte random secrets, for example by running `openssl rand -hex 32` twice locally. Store each in your password manager and set the service variables below. Keep the Railway account token and recovery key out of these variables.
4. Deploy and [generate a public HTTPS domain](https://docs.railway.com/networking/public-networking) ending in `.up.railway.app`. The service listens on Railway’s `PORT` or 8080. Open the domain followed by `/healthz`. HTTP 200 confirms startup. In Circle use only the HTTPS origin, without the path.
5. In Railway, enable [daily volume backups](https://docs.railway.com/volumes/backups) for recovery beyond the five recent versions. These have separate storage costs. At one backup every 15 minutes the five most recent copies span one hour. Manual backups can shorten that span. Deleting the volume can remove its backups too.
6. Connect the Mac as described above. After a successful backup, verify a version remains available after redeployment. The health endpoint alone cannot confirm that any data has arrived.

| Variable | Use |
| --- | --- |
| `CIRCLE_BACKUP_TOKEN` | Access to encrypted copies, their metadata and the public reading worker. Use 32–256 characters from A–Z, a–z, digits, hyphen or underscore. |
| `CIRCLE_DIAGNOSTICS_TOKEN` | Accepts new feed reports only. Use a separate random secret. |

Keep both variables private. A leaked backup token permits ciphertext downloads and uploads that could displace good versions. Restrict Railway access and keep volume backups enabled. To rotate a token, change the relevant service variable and redeploy. Update the corresponding token in your private setup and recovery files. Preserve the decryption key. Disconnect Circle on the original Mac, then choose the updated recovery file in **Connect or restore**. If the versions match, select **Reconnect this Mac**.

## Storage protocol

The Mac compresses the personal workspace and feed history, then encrypts the archive using AES-256-GCM and a fresh random nonce. The server sees ciphertext, SHA-256 identifiers, sizes and timestamps. The Mac verifies the identifier, byte count and authentication tag before restoring. The server does not hold your recovery key. Changes to live login and sending credentials stay device-local.

Authenticated requests use `Authorization: Bearer <backup token>` over HTTPS. There is no public file browser, backup deletion endpoint or remote command channel.

| Route | Behavior |
| --- | --- |
| `GET /v1/backups` | Lists up to five versions newest first, with `id`, `size` in bytes and `created` in Unix milliseconds. |
| `GET /v1/backups/<id>` | Verifies the stored ciphertext against its digest before returning the bytes. |
| `PUT /v1/backups` | Accepts 40 bytes to 256 MiB as `application/octet-stream`. `X-Circle-Parent` must match the latest ID, or `empty` on first upload. Returns 201 on commit and 200 on an identical retry. |

Uploads stream to a private temporary file. The service verifies the stored data, commits the index by atomic rename and retires old ciphertext only after the new index has been flushed to the volume. It checks all retained versions before rotating. An interrupted or failed write cannot replace the last complete copy with a partial upload.

| HTTP status | Next step |
| --- | --- |
| 401 | Check the service address and matching token. |
| 409 | Another version is current. Resolve the writer conflict before continuing. |
| 413 | The encrypted snapshot exceeds 256 MiB. The Mac also caps uncompressed data at 1 GiB. |
| 429 | Wait for the retry interval before sending another request. |
| 503 | Check the volume and storage integrity. An unaffected earlier version may still be recoverable. |
| 507 | Increase the Railway volume capacity. |

## Public reading worker

This release adds `/v1/brief`. The Mac uses the existing backup bearer token. A diagnostics-only token has no access. The worker keeps its encrypted state in a separate `monitor.v1` file with a service-derived key. The service can see reading settings, public stories and matching scores. The worker cannot open private workspace backups. Rotation of the backup bearer token resets worker state. Reconnecting a Mac can recreate it.

- `POST /v1/brief` with `Content-Type: application/json` and `{"Feeds":[],"Terms":{}}` starts or renews the three built-in public news feeds. It returns the current reading. The service checks feeds asynchronously, approximately every 30 minutes. The first response can be empty.
- Optional feeds must be canonical public YouTube channel feeds or substack.com publication feeds. Up to 20 are allowed. Optional interest matching uses up to 96 weighted HMACs. The Mac derives the weights from recent public posts and notes for starred contacts. The service can infer terms by testing likely words. Both additions require selecting them in Cloud settings.
- `GET /v1/brief` returns the most recent results without renewing. `Checked` is the time of the last check in Unix milliseconds. `Failed` counts feeds unavailable in that pass. Results include up to 72 recent stories. Only the last 48 hours are eligible.
- `DELETE /v1/brief` stops the job and clears the reading file. The Mac requests it when you turn off **Read public news** and save. It does not delete backups. The job expires seven days after the last successful renewal. The service checks for expiry after restarts.

For an existing deployment, update the existing service with the new Dockerfile, go.mod and server Go files, including monitor.go. Preserve the existing volume and secrets. **Set up Circle Cloud.command** creates a separate project and is for first setup only.

## Scan diagnostics

Run a feed scan. Inspect service logs for a JSON record with the message `circle_feed`. A partial result uses level `warn` and a failed pass uses `error`. Read `code` to distinguish layout or identity problems from an ordinary reading limit. For example, `time_limit` indicates the end of one reading window. You can manage reports in **Feed → Settings** independently.

### LinkedIn layout failures

| Code | Where to investigate |
| --- | --- |
| `layout_root` | Main feed container |
| `layout_cards` | Candidate post cards |
| `layout_bylines` | Author identification |
| `layout_permalinks` | Stable links to post details |
| `layout_posts` | Final post extraction or validation |
| `layout` | General layout or reader issue |

### Diagnostic data

The receiver accepts one flat JSON object, validates every key, type, range and category, and writes the validated fields with a fixed message and level to standard output. It does not record free-form errors, post text, screenshots, names, account IDs, links, browser cookies, IP addresses or the authentication header. Log timestamps and counts can still reveal activity patterns. The hosting platform may separately collect traffic metadata, including source addresses and paths. Check the project's access controls, retention and hosting costs before enabling reporting.

The service cannot inspect a signed-in browser or fix the client by itself. A reviewer needs separate access to the project logs. Changes to the app or extension still need to reach the Mac through your release process.

### Feed report protocol

Send one `POST /v1/feed` request with `Content-Type: application/json` and `Authorization: Bearer <secret>`. The service requires a 32–256 character bearer-safe token. Use HTTPS at the public edge. Keep the token out of query strings. The receiver accepts up to 2,048 uncompressed bytes per request. It allows a burst of 20 authenticated requests, then replenishes one request per second per service process.

All fields are required. The following example is synthetic.

```json
{"version":"0.14.1","site":"linkedin","lane":"recent","actual":"home","tab":"ready","code":"fallback","deep":true,"partial":true,"failed":false,"resumed":false,"elapsedMs":55000,"readMs":52000,"seen":240,"known":120,"fresh":115,"skipped":5,"returned":236,"eligible":219,"new":104,"batches":50}
```

| HTTP status | Meaning |
| --- | --- |
| 204 | Valid summary written to standard output |
| 400 | Incorrect schema, invalid field value or malformed JSON |
| 401 | Missing or incorrect bearer token |
| 404 or 405 | Incorrect path or method |
| 413 or 415 | Oversized request or unsupported media type or encoding |
| 429 | Rate limit reached. Wait at least one second. |
| 503 | The process could not write the event |

## Offline checks

Run these commands from this directory with Go 1.23 or later. Only the standard library is needed.

```sh
go test ./...
go test -race ./...
go vet ./...
```

The tests use in-memory requests and temporary storage directories. They require no credentials, running service, browser or external account.
