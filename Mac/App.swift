import AppKit
import SwiftUI
import UserNotifications
import WebKit

private struct LocalInterface: NSViewRepresentable {
    let webView: WKWebView
    func makeNSView(context: Context) -> WKWebView { webView }
    func updateNSView(_ nsView: WKWebView, context: Context) {}
}

@MainActor
private struct CircleWindow: View {
    @ObservedObject var session: CircleSession

    var body: some View {
        ZStack {
            if let message = session.failure {
                VStack(spacing: 16) {
                    Image(systemName: "arrow.triangle.2.circlepath").font(.largeTitle)
                    Text("Open Circle again").font(.title2.bold())
                    Text(message).multilineTextAlignment(.center).foregroundStyle(.secondary)
                        .frame(maxWidth: 380)
                    Button("Try Again") { session.retry() }
                        .buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                }
                .padding()
            } else {
                LocalInterface(webView: session.browser)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Keep a single review window and one agent throughout the application's life.
@main
@MainActor
final class CircleApp: NSObject, NSApplicationDelegate, NSMenuDelegate, UNUserNotificationCenterDelegate {
    private let session = CircleSession()
    private var notifications: UNUserNotificationCenter?
    private var window: NSWindow!
    private var statusItem: NSStatusItem!
    private let summary = NSMenuItem()
    private let pause = NSMenuItem()
    private let login = NSMenuItem()
    private let background = NSMenuItem()
    private var paused = false
    private var count = 0

    static func main() {
        let app = NSApplication.shared
        let delegate = CircleApp()
        app.delegate = delegate
        app.setActivationPolicy(.regular)
        withExtendedLifetime(delegate) { app.run() }
    }

    private var keepRunning: Bool {
        get { UserDefaults.standard.bool(forKey: "KeepRunning") }
        set { UserDefaults.standard.set(newValue, forKey: "KeepRunning") }
    }

    func applicationWillFinishLaunching(_ notification: Notification) {
        guard Bundle.main.bundleIdentifier?.isEmpty == false else { return }
        notifications = .current()
        notifications?.delegate = self
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        buildMenus()
        let content = NSHostingController(rootView: CircleWindow(session: session))
        window = NSWindow(contentViewController: content)
        window.title = "Circle"
        window.styleMask = [.titled, .closable, .miniaturizable, .resizable]
        window.isReleasedWhenClosed = false
        window.contentMinSize = NSSize(width: 940, height: 610)
        let bounds = NSScreen.main?.visibleFrame.size ?? NSSize(width: 1440, height: 900)
        window.setContentSize(NSSize(width: min(1320, bounds.width - 56), height: min(860, bounds.height - 70)))
        window.center()
        window.setFrameAutosaveName("Circle Main")
        session.onStatus = { [weak self] status in self?.updateStatus(status) }
        session.onLoginChange = { [weak self] in self?.refreshOptions() }
        session.onFeedAlert = { [weak self] id, title, body in
            Task { await self?.notifyFeed(id: id, title: title, body: body) }
        }
        session.start()
        present()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        !keepRunning
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        present()
        return true
    }

    func applicationWillTerminate(_ notification: Notification) {
        session.stop()
    }

    private func present() {
        if window?.isMiniaturized == true { window.deminiaturize(nil) }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate()
    }

    private func feedAttention() {
        if !NSApp.isActive { NSApp.requestUserAttention(.informationalRequest) }
    }

    // Permission is requested only when the agent has an actual opportunity.
    // The local WebKit event is independent of permission and scheduling.
    private func notifyFeed(id: String, title: String, body: String) async {
        guard let center = notifications else { return feedAttention() }
        do {
            let settings = await center.notificationSettings()
            switch settings.authorizationStatus {
            case .notDetermined:
                guard try await center.requestAuthorization(options: [.alert]) else { return feedAttention() }
            case .authorized, .provisional: break
            default: return feedAttention()
            }
            let content = UNMutableNotificationContent()
            content.title = title
            content.body = body
            let request = UNNotificationRequest(identifier: "feed." + id, content: content, trigger: nil)
            try await center.add(request)
        } catch { feedAttention() }
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            willPresent notification: UNNotification,
                                            withCompletionHandler done: @escaping (UNNotificationPresentationOptions) -> Void) {
        done([.banner, .list])
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            didReceive response: UNNotificationResponse,
                                            withCompletionHandler done: @escaping () -> Void) {
        guard response.actionIdentifier == UNNotificationDefaultActionIdentifier,
              response.notification.request.identifier.hasPrefix("feed.") else { return done() }
        DispatchQueue.main.async {
            self.present()
            self.session.emit("navigate", "feed")
            done()
        }
    }

    @objc private func openToday() { present(); session.emit("navigate", "today") }
    @objc private func openSettings() { present(); session.emit("navigate", "settings") }
    @objc private func togglePause() { session.emit("togglePause") }
    @objc private func toggleBackground() { keepRunning.toggle(); refreshOptions() }
    @objc private func toggleLogin() {
        do { try session.setLogin(!session.loginEnabled) }
        catch {
            let alert = NSAlert(error: error)
            alert.informativeText = "macOS could not update this login item. Move Circle to Applications and check Login Items in System Settings.\n\n" + error.localizedDescription
            alert.runModal()
        }
        refreshOptions()
    }

    private func updateStatus(_ status: [String: Any]) {
        count = max(0, status["pending"] as? Int ?? count)
        paused = status["paused"] as? Bool ?? paused
        statusItem.button?.title = paused ? " Ⅱ" : (count > 0 ? " \(count)" : "")
        statusItem.button?.toolTip = paused ? "Circle is paused" : "Circle · \(count) waiting"
        summary.title = paused ? "Paused · \(count) waiting" : "\(count) waiting for review"
        pause.title = paused ? "Resume" : "Pause"
    }

    func menuWillOpen(_ menu: NSMenu) { refreshOptions() }
    private func refreshOptions() {
        login.state = session.loginEnabled ? .on : .off
        background.state = keepRunning ? .on : .off
        pause.isEnabled = session.failure == nil
        if session.failure != nil { summary.title = "Local agent needs attention" }
        else { updateStatus([:]) }
    }

    private func buildMenus() {
        let bar = NSMenu()
        func menu(_ name: String) -> NSMenu {
            let item = NSMenuItem()
            let submenu = NSMenu(title: name)
            bar.addItem(item)
            item.submenu = submenu
            return submenu
        }
        @discardableResult
        func add(_ menu: NSMenu, _ title: String, _ action: Selector, _ key: String = "") -> NSMenuItem {
            menu.addItem(withTitle: title, action: action, keyEquivalent: key)
        }
        let app = menu("Circle")
        add(app, "About Circle", #selector(NSApplication.orderFrontStandardAboutPanel(_:)))
        app.addItem(.separator())
        add(app, "Settings…", #selector(openSettings), ",").target = self
        app.addItem(.separator())
        add(app, "Hide Circle", #selector(NSApplication.hide(_:)), "h")
        add(app, "Quit Circle", #selector(NSApplication.terminate(_:)), "q")
        let file = menu("File")
        add(file, "Today", #selector(openToday), "1").target = self
        add(file, "Close Window", #selector(NSWindow.performClose(_:)), "w")
        let edit = menu("Edit")
        add(edit, "Undo", Selector(("undo:")), "z")
        add(edit, "Redo", Selector(("redo:")), "Z")
        edit.addItem(.separator())
        add(edit, "Cut", #selector(NSText.cut(_:)), "x")
        add(edit, "Copy", #selector(NSText.copy(_:)), "c")
        add(edit, "Paste", #selector(NSText.paste(_:)), "v")
        add(edit, "Select All", #selector(NSText.selectAll(_:)), "a")
        let windows = menu("Window")
        add(windows, "Minimize", #selector(NSWindow.performMiniaturize(_:)), "m")
        add(windows, "Zoom", #selector(NSWindow.performZoom(_:)))
        NSApp.windowsMenu = windows
        NSApp.mainMenu = bar

        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        statusItem.button?.image = NSImage(systemSymbolName: "circle.hexagongrid", accessibilityDescription: "Circle")
            ?? NSImage(systemSymbolName: "circle", accessibilityDescription: "Circle")
        statusItem.button?.imagePosition = .imageLeading
        let status = NSMenu(title: "Circle")
        status.delegate = self
        status.autoenablesItems = false
        summary.isEnabled = false
        status.addItem(summary)
        add(status, "Open Today", #selector(openToday)).target = self
        pause.target = self
        pause.action = #selector(togglePause)
        status.addItem(pause)
        status.addItem(.separator())
        add(status, "Settings…", #selector(openSettings)).target = self
        background.title = "Keep Running When Closed"
        background.target = self
        background.action = #selector(toggleBackground)
        status.addItem(background)
        login.title = "Open at Login"
        login.target = self
        login.action = #selector(toggleLogin)
        status.addItem(login)
        status.addItem(.separator())
        add(status, "Quit Circle", #selector(NSApplication.terminate(_:)), "q").target = NSApp
        statusItem.menu = status
        refreshOptions()
    }
}
