"""Offline shell checks with a synthetic workspace and no delivery transport."""
import os
from pathlib import Path

from playwright.sync_api import sync_playwright


def main():
    with sync_playwright() as pw:
        browser = pw.webkit.launch() if os.getenv("WEBKIT") else pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM_PATH"))
        page = browser.new_page(viewport={"width": 940, "height": 610})
        page.set_default_timeout(4000)
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.route("http**/*", lambda route: route.abort())
        page.add_init_script("""
          const baseCard={Kind:'reply',Name:'Robin',Rev:1,Comment:'',Body:'A reply',
            Title:'Reply to Robin',Status:'review',Day:'2026-12-16',Account:'https://x.com/example'};
          window.sent=[];
          window.fixture={Live:true,Day:'2026-12-16',Config:{},Agent:{},Mission:{},Interview:{Stage:'waiting'},
            Astra:{Enabled:false},Telegram:{},Total:2,Cards:[
              {...baseCard,ID:'1'},{...baseCard,ID:'2',Kind:'message'},
              {...baseCard,ID:'3',Day:'2026-12-15',Status:'partial'},
              {...baseCard,ID:'4',Day:'2026-12-15',Status:'unknown'}],
            People:[{ID:'p',Name:'<b>Robin</b>',Email:'robin@example.org',Export:{Company:'Example'}}]};
          window.circle={call:async(method,params)=>{
            if(method==='state')return structuredClone(fixture);
            sent.push(method);
          },getLoginEnabled:async()=>false};
        """)
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        rail = page.locator("#rail nav button")
        rail.first.wait_for()
        assert rail.evaluate_all("els=>els.map(b=>b.dataset.val)") == [
            "today", "people", "intel", "agent"]
        assert page.evaluate("""()=>{
          const routes=Object.values(sections).flat().concat("settings");
          return new Set(routes).size===routes.length &&
            Object.keys(tabs).every(key=>routes.includes(key));
        }""")
        assert page.locator(".brief-summary").inner_text() == "2 incomplete · 1 reply · 1 message"
        assert page.locator(".qhead .row .small").inner_text() == "2 of 20 cards"
        assert page.locator(".nav.current .count").inner_text() == "4"
        assert page.locator(".filter button").all_text_contents() == ["Review (4)", "Done (0)"]
        assert page.locator(".item.active").get_attribute("data-val") == "3"
        assert page.locator(".foot [data-a=reconcile]").count() == 1
        assert page.locator(".foot [data-a=approve]").count() == 0
        page.locator('[data-a=remaining]').click()
        page.locator('.item[data-val="1"]').click()
        page.keyboard.press("s")
        page.keyboard.press("ArrowDown")
        assert page.locator(".item.active").get_attribute("data-val") == "2"
        page.keyboard.press("s")
        assert "2 selected" in page.locator(".batchHead").inner_text()
        page.locator('[data-a=filter][data-val=done]').click()
        assert page.locator(".queue .item").count() == 0
        assert page.locator(".batchHead").count() == 0
        assert "No verified deliveries" in page.locator(".focus").inner_text()

        def fits():
            assert page.evaluate("""()=>{
              const bar=document.querySelector(".tool-nav");
              return document.body.scrollWidth<=innerWidth &&
                main.scrollWidth<=main.clientWidth+1 &&
                (!bar || (bar.scrollWidth<=bar.clientWidth+1 &&
                   bar.getBoundingClientRect().bottom<=main.getBoundingClientRect().top+1));
            }""")

        fits()
        page.keyboard.press("Meta+2")
        assert page.locator(".tool-nav [aria-current]").inner_text() == "Contacts"
        fits()
        page.keyboard.press("Meta+1")
        page.locator('[data-a=filter][data-val=review]').click()
        assert "2 selected" in page.locator(".batchHead").inner_text()
        page.evaluate("""()=>{
          fixture.Cards[1].Rev=2;
          applyWorkspace(structuredClone(fixture),true);
        }""")
        assert "1 selected" in page.locator(".batchHead").inner_text()

        box = page.locator("#switcher")
        field = box.locator("input")
        page.keyboard.press("Meta+k")
        field.wait_for()
        assert box.locator('[data-route="studio"]').count() == 1
        field.fill("Robin example")
        assert not box.locator("b").count()
        assert "<b>Robin</b>" in box.inner_text()
        page.keyboard.press("Enter")
        assert page.locator("#modal #email").input_value() == "robin@example.org"
        page.keyboard.press("Meta+k")
        assert not box.is_visible()
        page.keyboard.press("Escape")
        page.locator("#rail [data-a=jump]").click()
        field.fill("not-a-tool-or-a-contact")
        page.keyboard.press("Enter")
        assert box.is_visible()
        page.keyboard.press("Escape")

        for query, expected in [("Telegram", "Accounts"), ("Threads", "Accounts"),
                                ("Gmail", "Accounts"), ("daily routine", "Daily routine"),
                                ("Railway", "Cloud"), ("This Mac", "This Mac")]:
            page.keyboard.press("Meta+k")
            field.fill(query)
            page.keyboard.press("Enter")
            assert page.locator(".cs-tab[aria-pressed=true]").inner_text() == expected
            panel = {"Telegram": "#telegram-review", "Threads": "#threads-settings",
                     "Gmail": "#gmail-settings"}.get(query)
            if panel:
                assert page.locator(panel).evaluate(
                    "el=>el.getBoundingClientRect().top<innerHeight && el.getBoundingClientRect().bottom>0")
            fits()
        page.evaluate("go('network')")
        assert page.locator("#rail .current").get_attribute("data-val") == "people"
        page.keyboard.press("Meta+k")
        field.fill("settings")
        page.keyboard.press("ArrowDown")
        assert field.get_attribute("aria-activedescendant") == "quick-1"
        page.keyboard.press("Meta+1")
        assert not box.is_visible()
        assert page.locator("#rail .current").get_attribute("data-val") == "today"
        assert page.evaluate("sent") == []
        assert not errors, errors
        print("Navigation, settings search, partial deliveries, shortcuts and selections passed.")
        browser.close()


if __name__ == "__main__":
    main()
