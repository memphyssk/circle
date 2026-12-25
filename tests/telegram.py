"""Exercise the native Telegram setup UI without contacting Telegram."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]
script = """
window.calls=[];
window.synth={Live:true,Config:{},Day:"2026-07-07",Telegram:{}};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.op==="openExternal"){calls.push(msg.url);return true;}
 if(msg.method==="state")return structuredClone(synth);
 if(!msg.method?.startsWith("telegram"))return true;
 calls.push(msg.method);
 if(!msg.params.Live)throw Error("Personal workspace required");
 if(msg.method==="telegramConnect"){
   if(msg.params.Secret!=="my-test-token")throw Error("Wrong secret");
   synth.Telegram={Pending:true,Username:"TestBot",Expires:Date.now()+300000};
   return "https://t.me/TestBot?start=demo";
 }
 if(msg.method==="telegramConfirm"){
   if(msg.params.Secret!=="000042")throw Error("Wrong verification code");
   Object.assign(synth.Telegram,{Pending:false,Connected:true,ReviewTime:"10:30",Voice:true});
 }
 if(msg.method==="telegramPause")synth.Telegram.Paused=msg.params.Enabled;
 if(msg.method==="telegramQuiet")synth.Telegram.Quiet=msg.params.Enabled;
 if(msg.method==="telegramDisconnect")synth.Telegram={};
 return true;
}}}};
"""

with sync_playwright() as pw:
    browser = pw.webkit.launch(headless=True) if os.getenv('WEBKIT') else pw.chromium.launch(
        executable_path=os.getenv('CHROMIUM_PATH'), headless=True)
    page = browser.new_page(viewport={"width": 982, "height": 680})
    errors = []
    page.set_default_timeout(4500)
    page.on("pageerror", lambda err: errors.append(str(err)))
    page.route("http**/*", lambda route: route.abort())
    page.add_init_script(script + (base / 'Mac/Bridge.js').read_text())
    page.goto((base / 'web/index.html').as_uri())
    page.wait_for_selector("#rail .nav")
    page.evaluate("go('settings')")
    panel = page.locator("#telegram-review")
    def click(label):
        panel.get_by_role("button", name=label, exact=True).click()
    click("Set up Telegram")
    click("Open BotFather")
    panel.get_by_label("BotFather token").fill("my-test-token")
    assert panel.locator("input[type=password]").count() == 1
    assert not panel.locator(".cv-record,.pv-offer").count()
    click("Get pairing link")
    click("Open Telegram")
    assert "my-test-token" not in panel.inner_html()
    page.evaluate("async()=>{synth.Telegram.Owner=5000000123;await refresh(true);}")
    assert "start=demo" not in panel.inner_html()
    panel.get_by_label("Six-digit code from Telegram").fill("000042")
    click("Pair private chat")
    panel.get_by_text("Daily briefing at 10:30",exact=False).wait_for()
    panel.get_by_text("voice note up to 90 seconds",exact=False).wait_for()
    click("Mute new card alerts")
    panel.get_by_text("On demand",exact=False).wait_for()
    click("Pause Telegram")
    click("Resume Telegram")
    click("Disconnect Telegram")
    panel.get_by_text("Set up Telegram", exact=True).wait_for()
    assert page.evaluate("calls") == ["https://t.me/BotFather", "telegramConnect",
        "https://t.me/TestBot?start=demo", "telegramConfirm", "telegramQuiet",
        "telegramPause", "telegramPause", "telegramDisconnect"]
    assert not errors, errors
    print("Telegram pairing link, masked code, controls and disconnect passed")
    browser.close()
