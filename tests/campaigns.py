"""Synthetic campaign and identity reviews without accounts or network calls."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

web = Path(__file__).resolve().parents[1] / "web"


def main():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True)
        page = browser.new_page(viewport={"width": 1200, "height": 820})
        page.route("**/*", lambda r: r.abort())
        page.set_default_timeout(3000)
        errors = []
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.set_content('<div id="panel"></div><dialog id="modal"></dialog>')
        for name in ["style", "contacts", "opportunities"]:
            page.add_style_tag(path=str(web / (name + ".css")))
        for name in ["contacts", "opportunities"]:
            page.add_script_tag(path=str(web / (name + ".js")))
        page.evaluate("""() => {
          window.calls=[];
          window.go=route=>calls.push(route);
          window.reviewCard=id=>calls.push(id);
          window.openIdeas=id=>calls.push(id);
          window.refresh=async()=>true;
          window.toast=text=>calls.push(text);
          window.circle={
            call:async(method,p)=>{calls.push([method,p]);return 'review-id'},
            openExternal:url=>calls.push(url)
          };
          const draft={Network:'LinkedIn',Objective:'business',Body:'What is predictable billing worth to you?',
            Caption:'Invoice surprises are a feature.',FollowUp:'Compare the examples.',Measure:'Three replies in five days.',
            Sources:[{ID:'source-one',Title:'Cloud costs',Channel:'X',URL:'https://example.org/costs'},
            {Title:'Recent post',Channel:'Substack',URL:'https://example.org/pricing'}]};
          window.state={Live:true,Config:{AI:true},Ideas:{Writer:true,People:[{}]},Hub:{Items:[{ID:'proposal',Key:'key',Title:'The invoice swap',
            Score:91,Area:'campaigns',Why:'An argument about flat fees.',Label:'Add draft to Today',Campaign:draft}]}};
          renderHub(panel,state);
        }""")
        assert page.locator(".oh-copy").inner_text().startswith("What is predictable")
        assert page.locator(".oh-detail .oh-actions .oh-link").count() == 2
        assert not page.evaluate("calls")
        page.get_by_text("Substack", exact=True).click()
        page.get_by_text("Find someone to ask about this", exact=True).click()
        page.locator(".oh-launch").click()
        page.wait_for_function("calls.at(-1)==='review-id'")
        assert page.evaluate("calls") == [
            "https://example.org/pricing",
            "source-one",
            ["hubCampaign", {"Live": True, "ID": "proposal"}],
            "review-id",
        ]
        page.evaluate("""() => {
          calls.length=0;
          const People=[
            {ID:'one',Name:'Jules Green',Profile:'https://www.linkedin.com/in/julesgreen/'},
            {ID:'two',Name:'JULES    GREEN',Email:'jules@example.org'},
            {ID:'three',Name:'Alex Lee',XProfile:'https://x.com/a'},
            {ID:'four',Name:'Alex Lee',XProfile:'https://x.com/b'},
            {ID:'five',Name:'Sam',Profile:'https://www.linkedin.com/in/sam/'},
            {ID:'six',Name:'Sam',Email:'sam@example.org'}
          ];
          panel.innerHTML=contactMatches({People});
          modal.innerHTML=contactOptions(People[0],{People});
          bindContactOptions(People[0],{People});
          modal.showModal();
        }""")
        assert page.locator(".cc-candidate").count() == 1
        assert page.locator(".cc-candidate").get_attribute("data-val") == "one"
        page.locator("#modal summary").filter(has_text="Merge contacts").click()
        assert page.locator("#cc-other").input_value() == ""
        assert page.locator("#cc-other optgroup").first.locator("option").count() == 1
        assert page.locator("#cc-merge").is_disabled()
        page.locator("#cc-other").select_option("two")
        assert "jules@example.org" in page.locator("#cc-match").inner_text()
        assert page.locator("#cc-merge").is_enabled()
        page.locator("#cc-merge").click()  # the default Playwright dialog handler declines
        assert not page.evaluate("calls")
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    main()
