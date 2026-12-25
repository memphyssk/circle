(() => {
  "use strict";
  const nativeStart = window.__circleNativeStart === true;
  async function send(op, values = {}) {
    try {
      return await window.webkit.messageHandlers.circle.postMessage({ op, ...values });
    } catch (reason) {
      throw reason instanceof Error ? reason : new Error(String(reason));
    }
  }
  Object.defineProperty(window, "circle", {
    value: Object.freeze({
      platform: "macOS",
      call: async (method, params = {}) => {
        if (!nativeStart) return send("call", { method, params });
        return JSON.parse(await send("callJSON", { method, params }));
      },
      initialWorkspace: () => send("initial"),
      confirmWorkspace: () => send("opened"),
      openExternal: url => send("openExternal", { url: String(url) }),
      openChrome: site => send("openChrome", { site: String(site) }),
      openExtensionFolder: () => send("extensionFolder"),
      voice: (action, ticket, language = "en") => send("voice", { action, ticket, language }),
      dictate: () => send("dictate"),
      pickFile: () => send("pickFile"),
      saveMedia: (name, base64) => send("saveMedia", { name:String(name),base64:String(base64) }),
      saveFile: (name, text) => send("saveFile", { name: String(name), text: String(text) }),
      getLoginEnabled: () => send("loginStatus"),
      setLoginEnabled: enabled => send("loginToggle", { enabled: !!enabled })
    }),
    writable: false,
    configurable: false
  });
})();
