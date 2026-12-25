# Check the live public news stream

Run this optional check in the extracted Circle folder after building the app. Python 3.9 or newer is sufficient. The check uses the installed helper and a temporary empty workspace.

```sh
python3 tests/live_news.py
```

The check asks the same Circle agent used by the Mac window to refresh TechCrunch, VentureBeat and Hacker News. It makes public network requests, takes the first suitable ranked story, prepares different English drafts for LinkedIn and X, and confirms that the original URL goes into the author’s comment or reply. It checks the weighted length of the X text as well as both illustrations and their alt text. It restarts the helper and compares both saved cards and images with the originals. It exits without approval or publication and removes the temporary workspace.

**What a pass means**  
Two complete review packages survived a restart using real, recent public input. This checks the service independently of Chrome, Gmail, cloud AI, the Mac window and the signed-in user’s Keychain. Those integrations require separate checks.

**Read the coverage line**  
Circle merges duplicate links and filters out stories older than 48 hours or dated in the future. A publisher can have zero distinct stories even when it responded normally. Source warnings identify unavailable feeds, stale results or missing Hacker News submissions. For a stricter run, add `--require-all` to require one distinct recent story from each provider.

When a publisher returns HTTP 429, the running agent skips additional requests to that publisher until its retry time. If the publisher gives no usable delay, Circle waits 15 minutes. Other sources remain available. The pause lives in memory. Wait for the indicated retry time before repeating the standalone check because each run starts a fresh agent.

In the 16 December 2026 check for Circle 0.10.0, the service returned 20 TechCrunch stories and 20 Hacker News stories. VentureBeat returned HTTP 429. The first suitable story produced distinct LinkedIn and X cards. Both included a 1320 × 640 PNG and alt text. The X body used 169 of 280 weighted units, with the source in its own URL-only reply. Both cards and images survived the restart. No account was connected and no content was sent. Future results will vary.

## Developer workflow

To test the current host architecture directly, build a temporary service binary and pass its path explicitly.

```sh
mkdir -p dist
go build -buildvcs=false -o dist/live-check ./cmd/circle
python3 tests/live_news.py --agent dist/live-check
```

Use `go test -race ./internal/editor` to exercise source failures, retry times and writing with simulated responses and no publisher requests.
