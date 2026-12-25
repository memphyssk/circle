"""Private research activity, source navigation and review with synthetic public records."""
from pathlib import Path
import os

from playwright.sync_api import sync_playwright


def main():
    with sync_playwright() as pw:
        browser = (pw.webkit.launch() if os.getenv("WEBKIT") else
                   pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH")))
        page = browser.new_page(viewport={"width": 1150, "height": 880})
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.route("http**/*", lambda route: route.abort())
        page.set_default_timeout(4000)
        page.add_init_script("""
          window.links = [];
          window.circle = {
            call: async method => {
              if(method==="state")return {Live:true,Day:"2026-12-18",Config:{},Agent:{},
                Mission:{},Radar:{},Scout:{},Research:{},Interview:{Stage:"waiting"},Astra:{Enabled:false},Total:0};
              if(method==="image")return "";
              throw new Error(method)
            },
            getLoginEnabled:async()=>false,
            openExternal:url=>links.push(url)
          };
        """)
        page.goto((Path(__file__).resolve().parents[1]/"web/index.html").as_uri())
        page.locator(".start").wait_for()
        page.evaluate("""() => {
         const Profile="https://www.linkedin.com/in/alex-lee/";
         const li="https://www.linkedin.com/feed/update/urn:li:activity:123/";
         const x="https://x.com/alex/status/";
         const Activity=[
          {Kind:"reaction",Profile,Text:"We measured feed throughput on warm starts.",URL:li,Date:"2026-12-11"},
          {Kind:"repost",Profile:"https://x.com/alex",Text:"New tests are out.",URL:"https://x.com/other/status/222",Date:""},
          {Kind:"post",Profile:"https://x.com/alex",Text:"Our benchmark setup. "+"An extended technical detail. ".repeat(25)+"Last word",URL:x+"123",Date:"2026-12-13"},
          {Kind:"reply",Profile:"https://x.com/alex",Text:"Did you measure the cold start?",URL:x+"111",Date:"2026-12-10T14:11:10Z"},
          {Kind:"reply",Profile,Text:"How many workers were running?",Parent:"We cut latency in half.",URL:li+"?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A123%2C124%29",Date:"2026-12-12T11:00:00Z"},
          {Kind:"reply",Profile,Text:"Unverified",URL:"javascript:alert('wrong')"},
          {Kind:"unknown",Profile,Text:"Missing metadata",URL:li}
         ];
         const ActivityInsights=[
          {Text:"Alex tests the conditions behind benchmark results.",Rows:[4,5,4]},
          {Text:"Bad URL",Rows:[4,6]},{Text:"Out of range",Rows:[99]},
          {Text:"No sources",Rows:[]},{Text:"Invalid number",Rows:["4"]}
         ];
         const base={At:Date.now(),Attempt:Date.now(),Title:"Alex Lee",Profile,Activity,ActivityInsights,Status:"ready"};
         s.Research.Items=[
          {...base,Key:"tag",Kind:"activity",Query:"Alex Lee"},
          {...base,Key:"person",Kind:"person",Sources:[{URL:li,Title:"Public thread"}],
           Findings:[{Kind:"engagement",Text:"Alex asked about importer parallelism.",Sources:[1]}]},
          {Key:"topic",Kind:"post",Title:"Startup times",At:Date.now(),Attempt:Date.now(),
           Sources:[{Title:"Tests",URL:"https://example.org/test"}],Summary:"Measured after startup [1]"}
         ];
         const post={Kind:"post",Network:"",Account:"",Day:s.Day,Rev:1,Title:"Latency",Name:"Me",Status:"review",
          Body:"The stopwatch starts late.",Reason:"",At:0,URL:"",Comment:"",Source:"",Alt:"",Target:"",
          MentionName:"Alex Lee",MentionURL:Profile,TagResearchKey:"tag",ResearchKey:"topic"};
         s.Cards=[{...post,ID:"first"},{...post,ID:"second",Body:"When did you start the clock?"}];
         reviewCard("second");
        }""")

        def button(label):
            return page.get_by_role("button", name=label, exact=True)

        assert button("View research").count()==1
        button("Tag research").click()
        article=page.locator(".rs-article")
        text=article.inner_text()
        assert "PRIVATE RESEARCH" in text.upper() and "0 sources" not in text
        assert "Unverified" not in text and "Missing metadata" not in text
        assert "Conversation patterns" not in text
        for label in ["Watch","Search again","Research again","Draft from source"]:
            assert button(label).count()==0
        entries=article.locator(".rs-entry")
        assert entries.count()==5
        assert entries.first.locator("strong").first.inner_text()=="Their reply"
        assert entries.first.locator("time").inner_text()=="Dec 12, 2026"
        assert entries.first.locator(".rs-parent").inner_text().endswith("We cut latency in half.")
        assert entries.first.locator(".rs-entry-text").inner_text()=="How many workers were running?"
        assert "Post they reacted to" in entries.nth(3).inner_text()
        assert "Post they reposted" in entries.nth(4).inner_text()
        assert "Last word" not in entries.nth(2).inner_text()
        button("Show more").click()
        assert "Last word" in entries.nth(2).inner_text()
        button("Show less").click()
        entries.nth(1).locator("button").click()
        assert page.evaluate("links")==["https://x.com/alex/status/111"]
        if os.getenv("SNAPS"):
            article.locator(".rs-activity summary").evaluate('e => e.scrollIntoView({block:"start"})')
            page.screenshot(path=str(Path(os.getenv("SNAPS"))/"activity-research.png"))
        for width in [960,1320]:
            page.set_viewport_size({"width":width, "height":860})
            assert page.evaluate('view.scrollWidth<=view.clientWidth+1')
        button("Back to draft").click()
        assert page.locator(".paper .postbody").inner_text()=="When did you start the clock?"
        button("View research").click()
        assert "Startup times" in article.inner_text()
        page.evaluate('openResearch("person")')
        assert "Public conversations" in article.inner_text()
        assert "Alex asked about importer parallelism." in article.inner_text()
        assert button("Draft from source").count()==0
        assert not article.locator(".rs-entry").first.is_visible()
        article.locator(".rs-activity summary").click()
        assert article.locator(".rs-entry").first.is_visible()
        article.locator(".rs-cite").first.click()
        assert page.evaluate("links[1]")=="https://www.linkedin.com/feed/update/urn:li:activity:123/"
        patterns=article.locator(".rs-patterns")
        assert "Conversation patterns" in patterns.inner_text()
        assert patterns.locator("p").count()==1
        assert "conditions behind benchmark" in patterns.inner_text()
        refs=patterns.locator("button")
        assert refs.count()==2
        refs.first.click()
        refs.last.click()
        assert page.evaluate("links[2]")=="https://x.com/alex/status/111"
        assert page.evaluate("links[3]")==page.evaluate("s.Research.Items[1].Activity[4].URL")
        page.evaluate("""()=>{
          s.Research.Items[1].ActivityInsights[0].Text="<img src=x onerror=alert(1)>";
          s.Research.Items[1].Sources=[];
          openResearch("person")
        }""")
        assert patterns.locator("img").count()==0 and "<img src=x" in patterns.inner_text()
        page.evaluate('s.Research.Items[1].ActivityInsights.shift();openResearch("person")')
        assert patterns.count()==0
        page.evaluate("""()=>{
          s.Research.Items[0].Activity[4].Parent="<img src=x onerror=alert(1)>";
          s.Research.Items[0].Activity[4].Text="<script>alert(1)</script>";
          openResearch("tag")
        }""")
        assert article.locator("img,script").count()==0
        assert "<img src=x" in article.inner_text()
        page.evaluate('s.Research.Items.shift();reviewCard("second")')
        assert button("Tag research").count()==0
        assert not errors,errors
        browser.close()
        print("PASS public activity ordering, provenance, private reports, sanitization and exact review navigation")


if __name__ == "__main__":
    main()
