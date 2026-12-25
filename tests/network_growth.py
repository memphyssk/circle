"""Offline Mac bridge checks for Discover, live settings and growth reviews."""
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

BASE = Path(__file__).resolve().parents[1]
MOCK = """
window.sent = [];
const linkedin = 'https://www.linkedin.com/in/sample/';
const profile = 'https://www.linkedin.com/in/fixture/';
const account = 'https://x.com/me';
const source = 'https://www.linkedin.com/feed/update/urn:li:activity:123456789';
const common = {Status:'review', Rev:1, Name:'Sam', Account:linkedin, Profile:profile, Target:'Testing failover on a real cluster.',
  Body:'Connect', Comment:'', URL:profile, Source:source, Reason:'Works on database replication and testing.',
  Scout:{Action:'connect', Growth:true, Automatic:false, URL:source, Topic:'Database replication'}};
window.fixture = {
  Live:true, Day:'2026-12-18', Jobs:[], Total:0,
  Config:{Account:linkedin, Connected:true, Write:true, XAccount:account, XConnected:true, XWrite:true, Auto:false},
  Scout:{Mode:'monitor', Growth:{LinkedIn:'auto', X:'auto', LinkedInLimit:20, XLimit:5, Note:false,
    LinkedInToday:3, XToday:1, LastRun:Date.now(), Status:'Checked profiles'},
    Rows:[{ID:'s', Active:true, Name:'Sam', Network:'', Stage:'invited', Profile:profile},
      {ID:'k', Active:true, Name:'Kit', Network:'x', Stage:'followed', Profile:'https://x.com/kit'}]},
  Cards:[{...common, ID:'a', Kind:'connect', Title:'Connect with Sam'},
    {...common, ID:'b', Name:'Kit', Kind:'follow', Title:'Follow Kit', Network:'x', Account:account,
      Profile:'https://x.com/kit', URL:'https://x.com/kit', Body:'Follow', Source:'https://x.com/kit/status/123',
      Scout:{Action:'follow', Growth:true, URL:'https://x.com/kit/status/123', Topic:'Database replication'}},
    {...common, ID:'c', Kind:'invitation', Title:'Connect with Lee', Body:'Hi Lee, how did the launch go?'},
    {...common, ID:'d', Kind:'connect', Title:'Connect with Kim', Status:'confirmed', Result:'Invitation verified',
      Scout:{Action:'connect', Growth:true, Automatic:true}}]
};
window.webkit = {messageHandlers:{circle:{postMessage:async msg=>{
  if(msg.method==='state')return structuredClone(fixture);
  if(msg.op==='loginStatus')return false;
  sent.push(msg);
  if(msg.method==='scoutGrowth'){
    if(window.rejectSetting)throw Error('Settings changed elsewhere');
    Object.assign(fixture.Scout.Growth,msg.params.Scout);
  }
  if(msg.method==='networkGrowth')fixture.Jobs=['networkGrowth'];
  return true;
}}}};
"""


def main():
    with sync_playwright() as pw:
        browser = (pw.webkit.launch() if os.getenv("WEBKIT") else
                   pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH")))
        p = browser.new_page(viewport={"width": 1090, "height": 750})
        p.set_default_timeout(4000)
        errors = []
        p.on("pageerror", lambda exc: errors.append(str(exc)))
        p.route("http**/*", lambda route: route.abort())
        p.add_init_script(MOCK + (BASE / "Mac/Bridge.js").read_text())
        p.goto((BASE / "web/index.html").as_uri())
        p.locator(".item.active").wait_for()
        assert p.locator(".brief-summary").inner_text() == "2 invitations · 1 follow"
        assert p.locator(".review-count").inner_text() == "0 of 20 regular cards"
        assert p.locator(".growth-count").inner_text() == "LinkedIn invites 3/20 · X follows 1/5"
        p.locator(".growth-count").click()
        panel = p.locator(".scout-growth")
        run = panel.get_by_role("button", name="Find matches")
        li = panel.get_by_label("LinkedIn invitations")
        x = panel.get_by_label("X follows")
        li_limit = panel.get_by_label("LinkedIn daily limit")
        limit = panel.get_by_label("X daily limit")
        note = panel.get_by_label("Allow a LinkedIn note")
        assert run.is_enabled() and li.input_value() == x.input_value() == "auto"
        assert "Checked profiles" in panel.inner_text() and "3 of 20 used today" in panel.inner_text()
        assert "1 of 5 used today" in panel.inner_text() and "separate" in panel.inner_text()
        assert p.locator(".scout-state").all_inner_texts() == ["Invitation sent", "Following"]
        assert p.evaluate("!sent.length")
        for width in (1140, 1024, 940):
            p.set_viewport_size({"width": width, "height": 710})
            assert p.evaluate("main.scrollWidth<=main.clientWidth")
            if os.getenv("SNAPS"):
                p.screenshot(path=str(Path(os.getenv("SNAPS")) / f"growth-{width}.png"))
        assert li_limit.locator("option").count() == 20 and li_limit.input_value() == "20"
        assert limit.locator("option").count() == 5 and limit.input_value() == "5"
        p.evaluate("fixture.Total=20;fixture.Scout.Growth.LinkedInToday=20;refresh(true)")
        assert run.is_enabled() and "20 of 20 used today" in panel.inner_text()
        p.evaluate("fixture.Scout.Growth.XToday=5;refresh(true)")
        assert run.is_disabled() and "Network growth limit reached" in panel.inner_text()
        p.evaluate("fixture.Scout.Growth.LinkedInToday=3;refresh(true)")
        assert run.is_enabled()
        p.evaluate("fixture.Scout.Growth.XToday=1;refresh(true)")
        x.select_option("review")
        assert p.evaluate("sent.at(-1).method") == "scoutGrowth"
        assert p.evaluate("sent.at(-1).params") == dict(Live=True, Scout=dict(
            LinkedIn="auto", X="review", LinkedInLimit=20, XLimit=5, Note=False))
        limit.select_option("4")
        li_limit.select_option("6")
        note.check()
        assert p.evaluate("sent.at(-1).params.Scout") == dict(
            LinkedIn="auto", X="review", LinkedInLimit=6, XLimit=4, Note=True)
        p.evaluate("window.rejectSetting=true")
        li.select_option("off")
        p.get_by_text("Settings changed elsewhere").wait_for()
        assert li.input_value() == "auto"
        p.evaluate("window.rejectSetting=false")
        li.select_option("off")
        x.select_option("off")
        assert run.is_disabled() and note.is_disabled() and limit.is_disabled()
        li.select_option("auto")
        run.click()
        assert p.evaluate("sent.at(-1).method") == "networkGrowth"
        assert p.evaluate("sent.at(-1).params") == {"Live": True}
        assert run.is_disabled() and "Looking for matches" in panel.inner_text()
        p.evaluate("fixture.Jobs=[];fixture.Paused=true;refresh(true)")
        assert run.is_disabled() and "Agent paused" in panel.inner_text()
        p.evaluate("fixture.Paused=false;fixture.Total=20;refresh(true)")
        assert run.is_enabled() and "Daily card limit" not in panel.inner_text()
        p.evaluate("fixture.Total=0;fixture.Config.NavigatorEnabled=false;refresh(true)")
        assert run.is_disabled() and "Check Chrome and OpenAI" in panel.inner_text()
        p.evaluate("fixture.Config.NavigatorEnabled=true;fixture.Config.Write=false;refresh(true)")
        assert run.is_disabled()
        panel.get_by_role("button", name="Enable actions").click()
        assert p.locator("#cs-write-LinkedIn").is_visible()
        p.get_by_role("button", name="Manage network growth").click()
        assert panel.is_visible()
        p.evaluate("fixture.Config.Write=true;fixture.Scout.Growth.LinkedInToday=6;refresh(true)")
        assert run.is_disabled() and "Network growth limit reached" in panel.inner_text()
        p.evaluate("openAccounts('linkedin')")
        assert "6 LinkedIn invitations with an optional note per day without review" in p.locator('[data-site="linkedin"]').inner_text()
        assert "without review" not in p.locator('[data-site="x"]').inner_text()
        for card, label in (("a", "Without a note"), ("b", "On X")):
            p.evaluate("id=>reviewCard(id)", card)
            paper = p.locator(".paper")
            assert label in paper.inner_text() and "replication" in paper.inner_text()
            assert "280" not in paper.inner_text() and not paper.locator(".postbody").count()
            assert "https://" not in p.locator(".item.active").inner_text()
            assert paper.locator('[data-a="url"]').evaluate_all("els=>els.map(e=>e.dataset.val)") == p.evaluate(
                "[current().Profile,current().Scout.URL]")
            paper.get_by_text("Post behind this match").click()
            assert "Testing failover" in paper.inner_text()
            if os.getenv("SNAPS"):
                p.screenshot(path=str(Path(os.getenv("SNAPS")) / f"growth-{card}.png"))
            assert not p.locator('[data-a="edit"],[data-a="copy"]').count()
            assert p.locator('.foot [data-a="approve"]').is_enabled()
            p.locator('.foot [data-a="pick"]').click()
        p.locator('[data-a="batch"]').click()
        assert p.locator(".batchDetail").count() == 2
        assert "https://x.com/kit" in p.locator(".batchDetail").last.text_content()
        p.locator("#modal [data-a=close]").first.click()
        p.evaluate("reviewCard('c')")
        assert p.locator('.foot [data-a="edit"]').is_enabled()
        assert "Hi Lee" in p.locator(".postbody").inner_text()
        p.evaluate("reviewCard('d')")
        assert "Automatic" in p.locator(".paper").inner_text()
        assert "Verified" in p.locator(".paper").inner_text()
        p.evaluate("""Object.assign(fixture.Cards[1], {Status:'failed',Result:'Page unavailable',CanRetry:true});
          refresh(true)""")
        p.evaluate("reviewCard('b')")
        p.get_by_role("button", name="Retry follow").click()
        assert p.evaluate("sent.at(-1).method") == "retryDelivery"
        assert p.evaluate("sent.at(-1).params.ID") == "b"
        p.evaluate("""()=>{
          const [invite,follow]=fixture.Cards;
          fixture.Total=20;
          Object.assign(fixture.Scout.Growth,{LinkedIn:'review', X:'review', LinkedInLimit:20,
            XLimit:5, LinkedInToday:20, XToday:5});
          fixture.Cards=Array.from({length:45},(_,i)=>({
            ...(i<20?{...invite,Kind:'message',Scout:null,Body:'Hi'}:i<40?invite:follow),
            ID:'batch'+i, Status:'review'}));
          return refresh(true)
        }""")
        assert "20 of 20 regular cards" in p.locator(".review-count").inner_text()
        assert p.locator(".growth-count").inner_text() == "LinkedIn invites 20/20 · X follows 5/5"
        assert p.evaluate("main.scrollWidth<=main.clientWidth")
        p.evaluate("s.Cards.forEach(c=>picked.set(c.ID,c.Rev));today()")
        p.locator('[data-a="batch"]').click()
        assert p.locator(".batchDetail").count() == 45
        p.locator("#modal [data-a=close]").first.click()
        p.evaluate("fixture.Live=false;refresh(true)")
        p.evaluate("go('scout')")
        assert not panel.count()
        assert not errors, errors
        print("Network growth modes, limits, live controls, review and verified actions passed.")
        browser.close()


if __name__ == "__main__":
    main()
