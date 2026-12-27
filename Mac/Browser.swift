import AppKit
import Darwin
import ServiceManagement
import SwiftUI
import WebKit

/// Serve only files from the signed app's web directory. The web view never
/// needs file:// access, an HTTP server, browser login credentials, or remote JS.
@MainActor
private final class BundlePages: NSObject, WKURLSchemeHandler {
    static let home = URL(string: "circle-local://bundle/index.html")!
    private static let types: [String: String] = [
        "html": "text/html", "css": "text/css", "js": "text/javascript",
        "json": "application/json", "woff": "font/woff", "woff2": "font/woff2",
        "svg": "image/svg+xml", "png": "image/png", "webp": "image/webp",
        "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif"
    ]
    private static let policy = """
    default-src 'none'; base-uri 'none'; form-action 'none'; object-src 'none'; \
    frame-src 'none'; worker-src 'none'; script-src 'self' circle-local://bundle; \
    style-src 'self' circle-local://bundle 'unsafe-inline'; font-src 'self' circle-local://bundle data:; \
    media-src blob: data:; connect-src 'self' circle-local://bundle; img-src 'self' circle-local://bundle data: blob:
    """
    static func local(_ url: URL?) -> Bool {
        guard let url else { return false }
        return url.scheme == home.scheme && url.host == home.host && url.user == nil &&
            url.password == nil && url.port == nil
    }
    static func isHome(_ url: URL?) -> Bool { local(url) && url?.path == home.path }

    func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
        guard let url = task.request.url, Self.local(url), task.request.httpMethod == "GET",
              let type = Self.types[url.pathExtension.lowercased()],
              let root = Bundle.main.resourceURL?.appendingPathComponent("web").resolvingSymlinksInPath()
        else { task.didFailWithError(URLError(.unsupportedURL)); return }
        let file = root.appendingPathComponent(String(url.path.dropFirst()))
            .standardizedFileURL.resolvingSymlinksInPath()
        guard file.path.hasPrefix(root.path + "/"), var data = try? Data(contentsOf: file) else {
            task.didFailWithError(URLError(.fileDoesNotExist))
            return
        }
        if type == "text/html" {
            guard Self.isHome(url), var html = String(data: data, encoding: .utf8),
                  let head = html.range(of: "<head>", options: .caseInsensitive) else {
                task.didFailWithError(URLError(.cannotDecodeContentData))
                return
            }
            // Inject before any markup supplied by the UI. The inline script
            // bridge comes from a native main-frame-only WKUserScript.
            html.insert(contentsOf: "<meta http-equiv=\"Content-Security-Policy\" content=\"\(Self.policy)\">", at: head.upperBound)
            data = Data(html.utf8)
        }
        let encoding = type.hasPrefix("text/") ? "utf-8" : nil
        task.didReceive(URLResponse(url: url, mimeType: type, expectedContentLength: data.count,
                                    textEncodingName: encoding))
        task.didReceive(data)
        task.didFinish()
    }

    // Reads finish synchronously before returning to the main event loop.
    func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) {}
}

@MainActor
final class CircleSession: NSObject, ObservableObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandlerWithReply {
    @Published private(set) var failure: String?
    var onStatus: (([String: Any]) -> Void)?
    var onLoginChange: (() -> Void)?
    var onFeedAlert: ((String, String, String) -> Void)?
    private let pipe = AgentPipe()
    private let speech = CircleSpeech()
    private var ready = false
    private var hostedOrigin: String?
    private var retryAttempt = 0
    private var retryTask: Task<Void, Never>?
    private var reconnecting = false
    private var pendingNavigation: String?
    private var pendingFeedAlert: [String: Any]?

    private(set) lazy var browser: WKWebView = {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.setURLSchemeHandler(BundlePages(), forURLScheme: "circle-local")
        config.userContentController.addScriptMessageHandler(self, contentWorld: .page, name: "circle")
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = self
        view.uiDelegate = self
        view.allowsBackForwardNavigationGestures = false
        return view
    }()

    func start() {
        cancelRecovery()
        hostedOrigin = nil
        ready = false
        failure = nil
        // Refresh the installed unpacked Bridge on every app start. Chrome
        // keeps the versioned folder, so a same-version rebuild otherwise
        // leaves live tabs running an older content script until the user
        // manually opens the extension-folder action.
        _ = try? extensionCopy()
        guard let file = Bundle.main.url(forResource: "Bridge", withExtension: "js"),
              let js = try? String(contentsOf: file, encoding: .utf8) else {
            failure = "Circle’s native bridge is missing. Rebuild the app and reopen it."
            return
        }
        let scripts = browser.configuration.userContentController
        scripts.removeAllUserScripts()
        scripts.addUserScript(WKUserScript(source: js, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        pipe.onFailure = { [weak self] reason in
            guard let self else { return }
            self.ready = false
            // A connected online session can lose only the native helper when
            // Railway restarts or the local pipe closes. Reuse the existing
            // workspace origin and the bounded recovery schedule instead of
            // leaving Circle behind a manual Try Again screen. Pending calls
            // are already failed by AgentPipe and are never replayed.
            if self.hostedOrigin != nil {
                self.recoverWorkspace()
            } else if self.failure == nil {
                self.failure = reason
            }
        }
        pipe.onEvent = { [weak self] name, data in
            if name == "workspaceOnline", let origin = data as? String {
                self?.connected(to: origin)
                return
            }
            if name == "fatal" {
                if data as? String == "workspace-offline" {
                    if self?.hostedOrigin != nil {
                        self?.recoverWorkspace()
                        return
                    }
                    self?.halt("Circle lost its workspace connection. Check your network and close other Circle sessions, then try again. Review Activity before retrying a delivery.")
                    return
                }
                // Storage can fail before the window is ready. Keep raw
                // paths and provider details out of the recovery screen.
                self?.halt("Circle could not open its workspace. Close any other running copy and check access to your login Keychain. Keep the existing database and key together.")
                return
            }
            if name == "feedAlert" {
                guard let info = data as? [String: Any],
                      let id = info["id"] as? String, !id.isEmpty,
                      let title = info["title"] as? String, !title.isEmpty,
                      let body = info["body"] as? String, !body.isEmpty else { return }
                self?.onFeedAlert?(id, title, body)
            }
            if name == "status", let info = data as? [String: Any] { self?.onStatus?(info) }
            self?.emit(name, data)
        }
        do {
            try pipe.start()
            browser.load(URLRequest(url: BundlePages.home))
        } catch {
            failure = "Circle could not launch its local agent. Check the app’s installation and try again."
        }
    }

    // Stop the failed helper and fail all outstanding requests. A new
    // helper can fetch state, but it never inherits the previous requests.
    private func recoverWorkspace() {
        guard let origin = hostedOrigin else { return }
        speech.cancel()
        reconnecting = true
        pipe.stop()
        let delays: [UInt64] = [2, 5, 10, 20, 45]
        guard retryAttempt < delays.count else {
            halt("Circle couldn’t reconnect. Check your network and close other Circle sessions, then try again. Review Activity before repeating a delivery.")
            return
        }
        let delay = delays[retryAttempt]
        retryAttempt += 1
        failure = "Reconnecting to your online workspace. Circle will try again in \(delay) seconds. Check Activity before repeating an action."
        retryTask?.cancel()
        retryTask = Task { [weak self] in
            do { try await Task.sleep(nanoseconds: delay * 1_000_000_000) } catch { return }
            guard let self, self.reconnecting, !Task.isCancelled else { return }
            self.failure = "Reconnecting to your online workspace…"
            do { try self.pipe.start(reconnectingTo: origin) }
            catch { self.halt("Circle couldn’t restart the desktop connection.") }
        }
    }

    private func connected(to origin: String) {
        hostedOrigin = origin
        guard reconnecting else { return }
        cancelRecovery()
        failure = nil
        if ready {
            emit("workspaceRestored")
        } else {
            browser.load(URLRequest(url: BundlePages.home))
        }
    }

    private func cancelRecovery() {
        retryTask?.cancel()
        retryTask = nil
        retryAttempt = 0
        reconnecting = false
    }

    func retry() {
        if let origin = hostedOrigin {
            reconnecting = true
            retryTask?.cancel()
            failure = "Reconnecting to your online workspace…"
            do { try pipe.start(reconnectingTo: origin) }
            catch { halt("Circle couldn’t restart the desktop connection.") }
        } else {
            start()
        }
    }

    func stop() {
        cancelRecovery()
        speech.cancel()
        pipe.stop()
        browser.configuration.userContentController.removeScriptMessageHandler(forName: "circle", contentWorld: .page)
    }

    // Keep the scheduler alive through a transient desktop connection failure.
    // Keep the script message handler for a subsequent Try Again.
    private func halt(_ reason: String) {
        cancelRecovery()
        speech.cancel()
        ready = false
        failure = reason
        pipe.stop()
    }

    func emit(_ name: String, _ data: Any = NSNull()) {
        guard ready, failure == nil else {
            if name == "navigate" { pendingNavigation = data as? String }
            if name == "feedAlert" { pendingFeedAlert = data as? [String: Any] }
            return
        }
        // Keep event data outside the script source, including arbitrary user text.
        browser.callAsyncJavaScript(
            "window.dispatchEvent(new CustomEvent('circle-event', {detail: {event: name, data: payload}}))",
            arguments: ["name": name, "payload": data], in: nil, in: .page, completionHandler: nil
        )
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        ready = BundlePages.isHome(webView.url)
        if let page = pendingNavigation {
            pendingNavigation = nil
            emit("navigate", page)
        }
        if let alert = pendingFeedAlert {
            pendingFeedAlert = nil
            emit("feedAlert", alert)
        }
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        if (error as NSError).code != NSURLErrorCancelled {
            halt("Circle could not load its bundled interface. The local agent stopped.")
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        self.webView(webView, didFailProvisionalNavigation: navigation, withError: error)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        halt("The window stopped responding. The local agent stopped too. Check Activity after reopening before repeating a decision.")
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        let url = action.request.url
        if BundlePages.isHome(url) && action.targetFrame?.isMainFrame == true {
            decisionHandler(.allow)
            return
        }
        decisionHandler(.cancel)
        if action.navigationType == .linkActivated, action.sourceFrame.isMainFrame,
           BundlePages.isHome(webView.url), let url {
            openExternal(url)
        }
    }

    @discardableResult private func openExternal(_ url: URL) -> Bool {
        guard url.scheme?.lowercased() == "https", let host = url.host, !host.isEmpty,
              url.user == nil, url.password == nil else { return false }
        let alert = NSAlert()
        alert.messageText = "Open \(host) in your browser?"
        // A sign-in URL may contain a private authorization parameter.
        let port = url.port.map { ":\($0)" } ?? ""
        alert.informativeText = "Circle will open this page outside the app.\n\nhttps://\(host)\(port)\(url.path.prefix(240))"
        alert.addButton(withTitle: "Open in Browser")
        alert.addButton(withTitle: "Cancel")
        return alert.runModal() == .alertFirstButtonReturn && NSWorkspace.shared.open(url)
    }

    var loginEnabled: Bool { SMAppService.mainApp.status == .enabled }

    // Chrome may create its own metadata. Give it a writable copy outside
    // the signed .app. Only reuse a copy whose code exactly matches this build.
    private func extensionCopy() throws -> URL {
        let fm = FileManager.default
        let invalid = CocoaError(.fileReadCorruptFile)
        guard let source = Bundle.main.resourceURL?.appendingPathComponent("Extension"),
              let manifest = try? Data(contentsOf: source.appendingPathComponent("manifest.json")),
              let metadata = (try? JSONSerialization.jsonObject(with: manifest)) as? [String: Any],
              let version = metadata["version"] as? String,
              let appVersion = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String,
              version == appVersion,
              version.range(of: #"^[0-9]+\.[0-9]+\.[0-9]+$"#, options: .regularExpression) != nil,
              let support = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
        else { throw invalid }
        let root = support.appendingPathComponent("Circle", isDirectory: true)
        let destination = root.appendingPathComponent("Extension-\(version)", isDirectory: true)
        // lstat checks the actual entry, without following a final symlink.
        func privateDirectory(_ url: URL) -> Bool {
            var info = stat()
            let path = url.path.hasSuffix("/") ? String(url.path.dropLast()) : url.path
            return lstat(path, &info) == 0 && info.st_uid == geteuid() &&
                (info.st_mode & mode_t(S_IFMT)) == mode_t(S_IFDIR) && (info.st_mode & 0o7777) == 0o700
        }
        // The Go store creates and checks this private directory at launch.
        guard privateDirectory(root) else { throw invalid }
        let names = ["cdp-dom.js", "cdp-events.js", "cdp-view.js", "cdp-worker.js", "cdp.css", "cdp.html", "cdp.js", "circle-128.png", "circle-16.png", "circle-32.png", "circle-64.png", "feed.js", "linkedin.js", "manifest.json", "navigator-worker.js", "navigator.js", "outreach.js", "popup.css", "popup.html", "popup.js", "protocol.js", "reddit-worker.js", "reddit.js", "thread.js", "worker.js", "x.js"]
        func matchesSource(_ directory: URL) -> Bool {
            guard privateDirectory(directory),
                  let entries = try? fm.contentsOfDirectory(atPath: directory.path),
                  Set(entries).subtracting(["_metadata", ".DS_Store"]) == Set(names),
                  entries.filter({ !names.contains($0) }).allSatisfy({
                      (try? fm.attributesOfItem(atPath: directory.appendingPathComponent($0).path)[.type] as? FileAttributeType) == .typeDirectory
                  }) else { return false }
            for name in names {
                let file = directory.appendingPathComponent(name)
                guard let expected = try? Data(contentsOf: source.appendingPathComponent(name)),
                      let actual = try? Data(contentsOf: file), expected == actual else { return false }
            }
            return true
        }
        // Keep the Chrome copy synchronized with the signed app bundle. The
        // previous implementation reused an existing versioned folder forever,
        // so a same-version rebuild left Chrome running stale worker code.
        if !matchesSource(destination) {
            let stage = root.appendingPathComponent(".extension-\(UUID().uuidString)", isDirectory: true)
            try fm.createDirectory(at: stage, withIntermediateDirectories: false,
                                   attributes: [.posixPermissions: 0o700])
            defer { try? fm.removeItem(at: stage) }
            guard privateDirectory(stage) else { throw invalid }
            for name in names {
                let contents = try Data(contentsOf: source.appendingPathComponent(name))
                try contents.write(to: stage.appendingPathComponent(name), options: .withoutOverwriting)
            }
            if fm.fileExists(atPath: destination.path) {
                let backup = root.appendingPathComponent(".extension-old-\(UUID().uuidString)", isDirectory: true)
                try fm.moveItem(at: destination, to: backup)
                do {
                    try fm.moveItem(at: stage, to: destination)
                    try? fm.removeItem(at: backup)
                } catch {
                    try? fm.removeItem(at: destination)
                    try? fm.moveItem(at: backup, to: destination)
                    throw error
                }
            } else {
                try fm.moveItem(at: stage, to: destination)
            }
        }
        guard matchesSource(destination) else { throw invalid }
        return destination
    }

    func setLogin(_ enabled: Bool) throws {
        if enabled {
            if SMAppService.mainApp.status == .notRegistered { try SMAppService.mainApp.register() }
            if SMAppService.mainApp.status == .requiresApproval {
                SMAppService.openSystemSettingsLoginItems()
            }
        } else if SMAppService.mainApp.status != .notRegistered {
            try SMAppService.mainApp.unregister()
        }
        onLoginChange?()
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage,
                               replyHandler: @escaping (Any?, String?) -> Void) {
        guard message.webView === browser, message.frameInfo.isMainFrame,
              BundlePages.isHome(message.frameInfo.request.url), BundlePages.isHome(browser.url),
              let body = message.body as? [String: Any], let op = body["op"] as? String else {
            replyHandler(nil, "Request blocked outside the bundled Circle window.")
            return
        }
        guard !reconnecting else {
            replyHandler(nil, "Circle is reconnecting. Check Activity before trying again.")
            return
        }
        switch op {
        case "call":
            guard let method = body["method"] as? String, let params = body["params"] as? [String: Any] else {
                replyHandler(nil, "Expected a method and a dictionary of parameters.")
                return
            }
            pipe.call(method, params: params, reply: replyHandler)
        case "voice":
            replyHandler(speech.command(body, in: browser.window), nil)
        case "dictate":
            // Fallback to the system text responder if Apple Speech is unavailable.
            replyHandler(NSApp.sendAction(NSSelectorFromString("startDictation:"), to: nil, from: nil), nil)
        case "openExternal":
            guard let text = body["url"] as? String, let url = URL(string: text), url.scheme?.lowercased() == "https" else {
                replyHandler(nil, "Only HTTPS links can open in a browser.")
                return
            }
            replyHandler(openExternal(url), nil)
        case "openChrome":
            guard let site = body["site"] as? String, ["linkedin","x"].contains(site) else {
                replyHandler(nil, "Choose LinkedIn or X.")
                return
            }
            guard let chrome = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.google.Chrome") else {
                replyHandler(nil, "Install Google Chrome to connect LinkedIn and X.")
                return
            }
            // Let the extension open each destination inside Circle's window.
            let config = NSWorkspace.OpenConfiguration()
            config.activates = false
            NSWorkspace.shared.openApplication(at: chrome, configuration: config) { app, error in
                DispatchQueue.main.async {
                    if error != nil || app == nil {
                        replyHandler(nil, "Could not open Google Chrome. Start it and try again.")
                    } else {
                        replyHandler(true, nil)
                    }
                }
            }
        case "extensionFolder":
            do {
                let folder = try extensionCopy()
                NSWorkspace.shared.activateFileViewerSelecting([folder])
                replyHandler(folder.path, nil)
            } catch {
                replyHandler(nil, "Check ~/Library/Application Support/Circle. If the versioned Extension folder was changed, move that folder aside and choose Show extension again.")
            }
        case "loginStatus":
            replyHandler(loginEnabled, nil)
        case "loginToggle":
            guard let value = body["enabled"] as? Bool else {
                replyHandler(nil, "Choose whether to open Circle at login.")
                return
            }
            do { try setLogin(value); replyHandler(loginEnabled, nil) }
            catch { replyHandler(nil, error.localizedDescription) }
        case "pickFile":
            let panel = NSOpenPanel()
            panel.canChooseDirectories = false
            panel.allowsMultipleSelection = false
            if panel.runModal() == .OK, let url = panel.url { replyHandler(url.path, nil) }
            else { replyHandler(NSNull(), nil) }
        case "saveMedia":
            guard let raw = body["base64"] as? String, raw.utf8.count <= 45_000_000,
                  let data = Data(base64Encoded: raw), !data.isEmpty, data.count <= 32 * 1024 * 1024,
                  let name = body["name"] as? String,
                  ["mp4","webm","mov","png","jpg","jpeg","zip","pdf","gif"].contains((name as NSString).pathExtension.lowercased()) else {
                replyHandler(nil, "Choose a supported export of at most 32 MB.")
                return
            }
            let panel = NSSavePanel()
            panel.nameFieldStringValue = (name as NSString).lastPathComponent
            guard panel.runModal() == .OK, let url = panel.url else {
                replyHandler(false, nil)
                return
            }
            do {
                try data.write(to: url, options: .atomic)
                replyHandler(true, nil)
            } catch { replyHandler(nil, "Could not save this export.") }
        case "saveFile":
            guard let text = body["text"] as? String, let name = body["name"] as? String else {
                replyHandler(nil, "Choose a name and a text file.")
                return
            }
            let panel = NSSavePanel()
            panel.nameFieldStringValue = (name as NSString).lastPathComponent
            guard panel.runModal() == .OK, let url = panel.url else {
                replyHandler(false, nil)
                return
            }
            do {
                if name == "Circle-Recovery.json" {
                    let bytes = Data(text.utf8)
                    let fd = Darwin.open(url.path, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW, 0o600)
                    guard fd >= 0 else {
                        replyHandler(nil, "Save the recovery file under a new name in a private folder.")
                        return
                    }
                    let n = bytes.withUnsafeBytes { Darwin.write(fd, $0.baseAddress, $0.count) }
                    let ok = n == bytes.count && Darwin.fsync(fd) == 0
                    guard Darwin.close(fd) == 0, ok else {
                        replyHandler(nil, "Could not save your recovery file. Choose a new location.")
                        return
                    }
                } else {
                    try text.write(to: url, atomically: true, encoding: .utf8)
                }
                replyHandler(true, nil)
            } catch { replyHandler(nil, error.localizedDescription) }
        default: replyHandler(nil, "Unsupported native request.")
        }
    }

    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        guard webView === browser, frame.isMainFrame, BundlePages.isHome(webView.url) else {
            completionHandler(nil)
            return
        }
        let panel = NSOpenPanel()
        panel.canChooseDirectories = false
        panel.canChooseFiles = true
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        completionHandler(panel.runModal() == .OK ? panel.urls : nil)
    }

    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let alert = NSAlert()
        alert.messageText = "Circle"
        alert.informativeText = message
        alert.addButton(withTitle: "Continue")
        alert.addButton(withTitle: "Cancel")
        completionHandler(alert.runModal() == .alertFirstButtonReturn)
    }

    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let alert = NSAlert()
        alert.messageText = "Circle"
        alert.informativeText = message
        alert.runModal()
        completionHandler()
    }
}
