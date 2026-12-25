"""Feed UI tests. All accounts, state updates and actions are offline fixtures."""
import json
import os
from pathlib import Path
from playwright.sync_api import sync_playwright


def main():
    version = json.loads((Path(__file__).resolve().parents[1] / "Extension/manifest.json").read_text())["version"]
    with sync_playwright() as pw:
        browser = (pw.webkit.launch() if os.environ.get("WEBKIT")
                   else pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH")))
        page = browser.new_page(viewport={"width": 1180, "height": 835})
        page.set_default_timeout(4000)
        errors = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))
        page.route("http**/*", lambda route: route.abort())
        page.add_init_script("""
         const now=Date.now();
         const first={ID:"a",Author:"Alex Morgan",Site:"linkedin",Profile:"https://www.linkedin.com/in/alex-fixture/",
           URL:"https://www.linkedin.com/feed/update/urn:li:activity:123456789/", Star:true,Connected:true,
           Date:new Date(now-300000).toISOString(),Seen:now-120000,Public:true,CanReply:true,
           Text:"We moved triage to a tiny model and our support queue finally got shorter. Has anyone else made this trade-off?",
           Links:["https://example.org/study","javascript:alert(1)","https://name:password@example.org/","data:text/html,test"],
           Rate:15.5,Likes:58,Shares:4,Comments:27,Views:1029,Analyzed:now-30000,
           Insight:{Summary:"Alex is finding that smaller models can beat larger ones on support tasks.",
             Opinion:"Latency matters most.",Intent:"Asking peers for evidence",Event:"Product launch",Sentiment:"Curious",
             Expertise:"Support tooling",Opportunity:"Ask how accuracy changed on escalated tickets.",Angle:"Compare fallback rates.",
             Media:"Chart shows a smaller queue.",Article:"The study compares queue times.",
             Topics:["Small models","Customer support"],Urgency:85,Confidence:90}};
         const second={ID:"b",Author:"Jo Chen",Site:"x",Profile:"https://x.com/jo",URL:"https://x.com/jo/status/1234567890",
           Public:true,CanReply:true,Text:"Do people trust their agents?",Date:new Date(now-2000000).toISOString(),
           Seen:now-90000,Topics:["AI & machine learning"],Status:"Waiting for analysis",Rate:52,Media:"image",Caption:"A chart of reliability."};
         const stale={...second,ID:"expired",CanReply:false,Author:"Expired"};
         const hidden={...second,ID:"hidden",Public:false,Author:"Nonpublic"};
         window.sent=[];
         window.copied=[];
         Object.defineProperty(navigator,'clipboard',{value:{writeText:async text=>{
           if(window.denyCopy)throw Error('Not allowed');
           window.copied.push(text);
         }},configurable:true});
         window.fixture={Live:true,Day:"2026-12-16", Config:{Account:"https://www.linkedin.com/in/me/",
           XAccount:"https://x.com/me",Connected:true,XConnected:true,Bridge:true,CircleVersion:__VERSION__,Version:__VERSION__,AI:true,Auto:true},
           Interview:{Stage:"waiting"},Astra:{Enabled:true},Jobs:[],Feed:{
           Enabled:true,Alerts:true,External:true,Active:false,Total:2341,Analyzed:2148,Pending:193,Today:347,LastScan:now,
           Networks:{
             linkedin:{Total:1092,Today:128,Analyzed:1047,Pending:45,LastScan:now,LastNew:19,Partial:true,Status:"The feed view changed."},
             x:{Total:1249,Today:219,Analyzed:1101,Pending:148,LastScan:now-60000,LastNew:48,Partial:false,Status:"Reached known posts."}
           },
           Diagnostics:"Circle Bridge "+__VERSION__+" • public counts only", Reporting:{Enabled:false},
           Posts:[first,second,stale,hidden],
           Trends:["1h","6h","24h","7d","30d","90d"].map((Window,n)=>({Window,Topic:"small models",Authors:4+n,Posts:8+n,Before:3})),
           Discover:[{Name:"Jo Chen",Profile:second.Profile,Site:"x",Reason:"Discusses AI reliability",Count:1}],
           Scans:[{Site:"linkedin",Lane:"Latest",Stop:"Repeated posts",When:now,Batches:12,Seen:48,New:19,Known:29,Partial:true,Deep:true}]}};
         window.circle={
           call:async(method,params)=>{
             if(method==="state")return structuredClone(fixture);
             if(method==="feedReporting"){
               const valid=params.Secret==='q'.repeat(48);
               sent.push({method,Live:params.Live,URL:params.URL,Clear:params.Clear,valid});
               fixture.Feed.Reporting=params.Clear?{Enabled:false}:{Enabled:true,URL:params.URL,Status:"Receiver confirmed",Last:now};
               return true;
             }
             sent.push({method,...params});
             if(method==="feedOptions")Object.assign(fixture.Feed,{Enabled:params.Auto,Alerts:params.Enabled,External:params.Allow});
             if(method==="feedScan")fixture.Feed.Active=true;
             return true;
           },
           openExternal:async url=>sent.push({method:"open",url}),
           getLoginEnabled:async()=>false
         };
        """.replace("__VERSION__", json.dumps(version)))
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        page.locator('#rail [data-val="intel"]').click()
        page.locator('.tool-nav [data-val="feed"]').click()
        area = page.locator(".fd-page")
        first = area.locator(".fd-post").first
        search = area.get_by_role("searchbox")

        def select(view):
            area.locator('.fd-pages [data-value="' + view + '"]').click()

        def apply(js=""):
            page.evaluate("()=>{" + js + ";applyWorkspace(structuredClone(fixture),true)}")

        def sent():
            return page.evaluate("window.sent.at(-1)")

        def fits():
            assert page.evaluate("""()=>['#view','#panel','.fd-page'].every(selector=>{
              const el=document.querySelector(selector);return el.scrollWidth<=el.clientWidth+1;
            })""")

        apply("""fixture.Feed.Previews=[{Author:'Reading Example',Profile:'https://www.linkedin.com/in/example/',Text:'<img onerror=alert()> Unlinked excerpt',Seen:Date.now()}]""")
        samples=area.locator("details.fd-post")
        samples.locator("summary").click()
        assert "read-only excerpt" in samples.inner_text()
        assert "<img onerror=alert()> Unlinked excerpt" in samples.inner_text()
        assert not samples.locator('img,button:not([data-a="url"])').count()
        assert samples.locator('button').get_attribute('data-val') == 'https://www.linkedin.com/in/example/'
        assert "Original" not in samples.inner_text()
        fits()
        apply("fixture.Feed.Previews=[]")
        assert "No daily spending cap" in area.inner_text()
        assert "2,341 collected" in area.inner_text()
        assert page.evaluate("window.sent.length") == 0
        assert area.locator('[data-a="suggestX"]').count() == 1
        assert first.locator('[data-a="suggest"]').count() == 1
        assert first.locator(".fd-evidence [data-a=url]").count() == 1
        first.locator(".fd-evidence [data-a=url]").click()
        assert sent() == {"method": "open", "url": "https://example.org/study"}
        fits()
        if os.environ.get("SNAPS"):
            page.screenshot(path=str(Path(os.getenv("SNAPS")) / "feed-ui.png"))
        linkedin=area.locator('[data-network="linkedin"]')
        x=area.locator('[data-network="x"]')
        assert "1,092 posts" in linkedin.inner_text()
        assert "19 new" in linkedin.inner_text()
        assert "45 pending" in linkedin.inner_text()
        assert "Retry LinkedIn" in linkedin.inner_text()
        assert "1,249 posts" in x.inner_text()
        assert "219 today" in x.inner_text()
        assert "Scan X" in x.inner_text()
        # A good second view must not hide an incomplete first one.
        apply("""fixture.Feed.Scans.push(
            {Site:'x',Lane:'forYou',When:fixture.Feed.Networks.x.LastScan,Partial:false},
            {Site:'x',Lane:'following',When:Date.now()-120000,Partial:true});""")
        assert "Retry X" in x.inner_text() and "Incomplete view · Following" in x.inner_text()
        apply("""fixture.Feed.Scans.unshift({Site:'x',Lane:'following',When:Date.now(),Partial:false});""")
        assert "Scan X" in x.inner_text() and "Partial" not in x.inner_text()
        apply("fixture.Feed.Scans=fixture.Feed.Scans.slice(1,2)")
        apply("""window.savedLinkedIn=fixture.Feed.Networks.linkedin;
            fixture.Feed.Networks.linkedin={...savedLinkedIn,Partial:false,LastNew:1};
            const stamp=savedLinkedIn.LastScan;
            fixture.Feed.Scans.unshift(
              {Site:'linkedin',Lane:'recent',Actual:'recent',When:stamp,Window:24,Covered:24,Carried:23,Seen:1,Stop:'continued window reached'},
              {Site:'linkedin',Lane:'recent',Actual:'recent',When:stamp-2000,Seen:15,Partial:true},
              {Site:'linkedin',Lane:'relevant',Actual:'relevant',When:stamp-3000,Window:24,Seen:24,Stop:'post window reached'},
              {Site:'x',Lane:'forYou',Actual:'forYou',When:fixture.Feed.Networks.x.LastScan,Window:80,Seen:80,Stop:'post window reached'},
              {Site:'x',Lane:'following',Actual:'following',When:stamp-90000,Window:80,Seen:94,Stop:'post window reached'});""")
        assert "Verified links · Most relevant 24/24 · Most recent 24/24" in linkedin.inner_text()
        assert "1 new · 23 carried forward" in linkedin.inner_text() and "Partial" not in linkedin.inner_text()
        assert "Verified links · Following 94/80 · For you 80/80" in x.inner_text()
        fits()
        apply("fixture.Feed.Networks.linkedin=savedLinkedIn;fixture.Feed.Scans.splice(0,5)")
        # A burst of 391 X posts does not push an older LinkedIn post off the first page.
        apply("""window.previous=fixture.Feed.Posts;
              fixture.Feed.Posts=[previous[0],...Array.from({length:391},(_,i)=>({...previous[1],ID:'x'+i,Date:new Date(Date.now()-1000*i/2).toISOString()}))]""")
        assert area.locator(".fd-post").count()==20
        assert "Jo Chen" in first.inner_text()
        assert "Alex Morgan" in area.locator(".fd-post").nth(1).inner_text()
        area.locator("[data-filter=sort]").select_option("recent")
        assert "Alex Morgan" not in area.locator("#fd-results").inner_text()
        linkedin.locator("[data-feed=show-site]").click()
        assert "Alex Morgan" in first.inner_text() and area.locator(".fd-post").count()==1
        area.locator("[data-feed=reset]").click()
        apply("fixture.Feed.Posts=window.previous")
        first.locator("[data-feed=detail]").click()
        apply()
        assert "The study compares" in first.inner_text()
        assert "Chart shows" in first.inner_text()
        assert "Compare fallback rates" in first.inner_text()
        assert "15.5 interactions per hour" in first.inner_text()
        search.fill("latency")
        assert area.locator(".fd-post").count() == 1
        area.locator("[data-feed=reset]").click()
        area.locator("[data-filter=sort]").select_option("rate")
        assert "Jo Chen" in first.inner_text()
        area.locator("[data-filter=scope]").select_option("star")
        assert "Alex Morgan" in first.inner_text()
        select("trends")
        for i, win in enumerate(("1h", "6h", "24h", "7d", "30d", "90d")):
            area.locator(f'[data-feed=window][data-value="{win}"]').click()
            assert area.locator("button.fd-trend b").inner_text() == str(i+4)
        area.locator("button.fd-trend").click()
        assert "Alex Morgan" in first.inner_text()
        select("discover")
        area.locator("[data-feed=author]").click()
        assert "Jo Chen" in first.inner_text()
        assert "AI & machine learning" not in first.inner_text()
        apply("""fixture.Feed.Trends.push({Window:'90d',Topic:'AI & machine learning',Authors:2,Posts:3,Before:1})""")
        select("trends")
        area.locator("button.fd-trend").last.click()
        assert area.locator(".fd-post").count() == 3
        select("coverage")
        assert "Repeated posts" in area.inner_text()
        assert "Partial" in area.inner_text()
        assert "400 recent items per network" in area.inner_text()
        assert "Working" not in area.inner_text()
        apply("""fixture.Feed.Scans.push({Site:"linkedin",Lane:"recent",When:Date.now(),Code:"ok",
              Window:24,Seen:24,Unlinked:6,Stop:"post window reached",Deep:true,Partial:false,RecoveryCheck:true});""")
        assert "Deep · Recovery check" in area.inner_text()
        assert "6 without verified links. 6 saved for reading only." in area.inner_text()
        area.locator("[data-feed=scan-details]").last.click()
        assert "24 / 24" in area.inner_text()
        apply("""Object.assign(fixture.Feed.Scans.at(-1),{RecoveryCheck:false,Scheduled:true,Resumed:true,Seen:12,
              Carried:12,Covered:24,Batches:77,Stop:"continued window reached"})""")
        assert "Deep · Scheduled" in area.inner_text() and "Recovery check" not in area.inner_text()
        assert "12 archived posts" in area.inner_text() and "12 distinct links" in area.inner_text()
        assert "Reading batches" in area.inner_text() and "77" in area.inner_text()
        apply("fixture.Feed.Scans.pop()")
        apply("""fixture.Feed.Scans[0].Stop="Missing post links. time limit";""")
        assert "Some entries are read-only excerpts without verified post links. This pass reached its reading time limit." in area.inner_text()
        apply("""fixture.Feed.Scans[0].Stop="Repeated posts";""")
        apply("""fixture.Jobs=["feedScan"];
              fixture.Feed.Scans.push({Site:"x",Lane:"following",Stop:"time limit",When:Date.now(),Batches:65,Seen:391,New:386,Known:0,Returned:389,Eligible:386,Skipped:2,Fresh:391,ReadMs:109500,ElapsedMs:111100,Tab:"ready",Version:fixture.Config.Version,Code:"time",Resumed:true,Actual:"following",Partial:true,Deep:false});
              fixture.Feed.Scans.push({Site:"linkedin",Lane:"relevant",Stop:"The agent page changed.",When:Date.now(),Batches:0,Seen:0,New:0,Known:0,Partial:true,Deep:true});""")
        assert "Working" in area.inner_text()
        assert "This pass reached its reading time limit." in area.inner_text()
        assert "Stopped" in area.inner_text()
        assert "The agent page changed." in area.inner_text()
        assert "Resumed" in area.inner_text()
        assert "111.1 s" in area.inner_text()
        scan=area.locator("[data-feed=scan-details]")
        assert scan.count()==1
        scan.click()
        apply("fixture.Jobs=[]")
        assert "109.5 s" in area.locator(".fd-explain").inner_text()
        assert "389" in area.locator(".fd-explain").inner_text()
        assert "386" in area.locator(".fd-explain").inner_text()
        assert "ready" in area.locator(".fd-explain").inner_text()
        if os.environ.get("SNAPS"):
            page.screenshot(path=str(Path(os.getenv("SNAPS")) / "feed-coverage.png"),full_page=True)
        scan.click()
        assert not area.locator(".fd-explain").count()
        copies = page.evaluate("sent.length")
        area.locator("[data-feed=diagnostics]").click()
        assert page.evaluate("copied.length===1 && copied[0]===fixture.Feed.Diagnostics")
        assert page.evaluate("sent.length") == copies
        apply("window.denyCopy=true;fixture.Feed.Diagnostics='a <textarea> report </textarea><img src=x>'")
        area.locator("[data-feed=diagnostics]").click()
        report=area.locator("#fd-report textarea")
        assert report.input_value() == "a <textarea> report </textarea><img src=x>"
        assert report.evaluate("el=>el.readOnly && document.activeElement===el && !el.selectionStart && el.selectionEnd===el.value.length")
        assert not area.locator("#fd-report img").count()
        apply("fixture.Feed.Diagnostics=null")
        assert not area.locator("[data-feed=diagnostics]").count()
        select("options")
        remote=area.locator(".fd-remote")
        assert "Off · Optional" in remote.inner_text()
        assert not remote.locator("#fd-token").is_visible()
        before=page.evaluate("sent.length")
        remote.locator("summary").click()
        token=remote.locator("#fd-token")
        url=remote.locator("#fd-origin")
        assert token.get_attribute("type")=="password"
        assert token.get_attribute("autocomplete")=="off"
        assert "Hosting may cost money" in remote.inner_text()
        assert "screenshots" in remote.inner_text()
        assert before==page.evaluate("sent.length")
        endpoint="https://my-test.up.railway.app"
        token.fill("q"*48)
        for forbidden in ("http://my-test.up.railway.app",endpoint+"?key=never",endpoint+"/other","https://example.com","https://abc@my-test.up.railway.app"):
            url.fill(forbidden)
            remote.locator("[data-feed=report-on]").click()
            assert before==page.evaluate("sent.length")
        url.fill(endpoint+"/")
        token.fill("short")
        remote.locator("[data-feed=report-on]").click()
        assert before==page.evaluate("sent.length")
        token.fill("q"*48)
        remote.locator("[data-feed=report-on]").click()
        enable=sent()
        assert enable["method"]=="feedReporting" and enable["valid"] and enable["URL"]==endpoint and enable["Live"]
        assert not token.count()
        assert "Receiver confirmed" in remote.inner_text()
        assert endpoint in remote.inner_text()
        assert "q"*48 not in page.content()
        assert not page.evaluate("JSON.stringify(fixture).includes('q'.repeat(48))")
        if os.environ.get("SNAPS"):
            page.screenshot(path=str(Path(os.getenv("SNAPS")) / "feed-reporting.png"))
        apply("fixture.Feed.Diagnostics='scan metrics'")
        select("coverage")
        assert "Copying stays local." in area.inner_text()
        select("options")
        remote.locator("[data-feed=report-off]").click()
        remove=sent()
        assert remove["method"]=="feedReporting" and remove["Clear"] and remove["Live"] and not remove["valid"]
        assert token.input_value()=="" and url.input_value()==""
        for key, auto, alerts, external in (("External", True, True, False), ("Alerts", True, False, False), ("Enabled", False, False, False)):
            area.locator(f'[data-option="{key}"]').click()
            assert sent() == dict(method="feedOptions", Live=True, Auto=auto, Enabled=alerts, Allow=external)
        area.locator("[data-feed=routine]").click()
        page.locator("#review-minutes").wait_for()
        page.locator(".cs-advanced summary").click()
        page.locator("#cs-monitor").wait_for()
        page.evaluate("go('feed')")
        select("posts")
        apply("""fixture.Feed.Enabled=true;Object.assign(fixture.Feed.Networks.x,{Retrying:3,NextRetry:Date.now()+60000,RetryBatch:3,RetryKey:'batch-1'})""")
        retry=area.locator('[data-feed=analysis-retry]')
        assert retry.count()==1 and retry.inner_text()=="Retry analysis for 3 posts"
        retry.click()
        assert sent()==dict(method="feedRetry",Live=True,Site="x",ID="batch-1")
        apply("fixture.Paused=true")
        assert not retry.count()
        apply("fixture.Paused=false;fixture.Feed.Networks.x.RetryKey=''")
        assert not retry.count()
        for deep in (True, False):
            area.locator("[data-value=deep]" if deep else "[data-value=quick]").click()
            assert sent() == dict(method="feedScan", Live=True, Allow=deep)
            assert area.locator("[data-value=quick]").is_disabled()
            assert "Scanning feeds" in area.inner_text()
            apply("fixture.Feed.Active=false")
        for network in ("linkedin","x"):
            area.locator('[data-feed=site-scan][data-value="'+network+'"]').click()
            assert sent() == dict(method="feedScan", Live=True, Allow=True, Site=network)
            assert area.locator("[data-value=quick]").is_disabled()
            assert area.locator("[data-feed=site-scan]:disabled").count() == 2
            apply("fixture.Feed.Active=false")
        apply("fixture.Config.Connected=false;fixture.Config.LinkedInState='unidentified'")
        assert "couldn’t confirm" in linkedin.inner_text()
        assert linkedin.locator('[data-a=accounts][data-val=linkedin]').count() == 1
        assert not linkedin.locator("[data-feed=site-scan]").count()
        assert x.locator("[data-feed=site-scan]").is_enabled()
        apply("fixture.Config.Connected=true;fixture.Config.LinkedInState='ready'")
        page.evaluate("""window.dispatchEvent(new CustomEvent("circle-event",{detail:{event:"feedAlert",
          data:{title:"Trending",body:"<img src=x onerror=alert()>",id:"a"}}}))""")
        assert page.locator("#fd-alert img").count() == 0
        page.locator("#fd-alert").click()
        assert area.locator(".fd-post").count() == 1
        area.locator('[data-a="suggest"]').click()
        assert sent() == dict(method="suggest", Network="", Live=True, ID="a")
        page.evaluate('window.dispatchEvent(new CustomEvent("circle-event",{detail:{event:"navigate",data:"feed"}}))')
        area.locator('[data-a="suggestX"]').click()
        assert sent() == dict(method="suggest", Network="x", Live=True, ID="b")
        page.evaluate("go('feed')")
        apply("""fixture.Feed.Posts[0].Status='Analyzed · some linked content was unavailable';
              fixture.Cards=[{ID:'draft-id',Kind:'comment',Status:'review',EvidenceID:'a',URL:fixture.Feed.Posts[0].URL}]""")
        assert "unavailable" in first.inner_text()
        assert first.locator('[data-feed="review"][data-value="draft-id"]').count() == 1
        assert first.locator('[data-a="suggest"]').count() == 0
        apply("fixture.Cards=[]")
        page.set_viewport_size({"width": 940, "height": 700})
        apply("""fixture.Feed.Posts[0].Author='A'.repeat(500);
              fixture.Feed.Posts[0].Text='<button data-a="approve">Click</button>';
              fixture.Feed.Posts[0].Insight.Summary='<script>alert()</script>';
              fixture.Feed.Posts[0].Insight.Topics=['<img onerror=alert()>'];""")
        assert not area.locator("img,script,[data-a=approve]").count()
        assert "<script>" in first.inner_text()
        for view in ("posts","trends","coverage","discover","options"):
            select(view)
            fits()
        apply("""fixture.Feed.Networks.linkedin.Status='<img onerror=alert()>';
              fixture.Feed.Scans[0].Stop='<img onerror=alert()>';
              fixture.Feed.Scans[0].Lane='<img onerror=alert()>'""")
        select("coverage")
        assert not area.locator("img").count()
        assert "<img onerror=alert()>" in linkedin.inner_text()
        apply("fixture.Config.Version='0.14.0'")
        assert not area.locator("[data-feed=site-scan]").count()
        assert area.locator("[data-feed=scan]").count() == 0
        apply("fixture.Paused=true")
        assert "Resume agent" in area.inner_text()
        apply("fixture.Live=false;fixture.Feed=null")
        assert "Demo workspace" in area.inner_text()
        select("options")
        assert not area.locator(".fd-remote").count()
        assert not errors, errors
        browser.close()
        print("Offline Feed UI checks passed")


if __name__ == "__main__":
    main()
