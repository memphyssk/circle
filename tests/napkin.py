"""Offline WebKit exercise of the still-only Circle workflow."""
from pathlib import Path
from playwright.sync_api import sync_playwright
ROOT = Path(__file__).resolve().parents[1]
with sync_playwright() as pw:
    browser = pw.webkit.launch()
    page = browser.new_page(offline=True)
    page.set_default_timeout(6000)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.set_content('<main></main>')
    for mod in ("napkin","concepts","creative","formats"):
        page.add_script_tag(path=str(ROOT/"web"/(mod+".js")))
    page.evaluate("""()=>{
      window.calls=[];window.offerPerspective=()=>{};window.toast=t=>window.message=t;
      const c={Kind:"napkin",Title:"Delivery",Setup:"Mug $9",Turn:"Save $2",Payoff:"$7 more",Query:"Draw a mug"};
      const r={ID:"a",Topic:"Free delivery",Ideas:[c,c,c,c,c],Reviews:Array(5).fill({Decision:"keep",Reason:"Useful."}),Pick:1};
      const f={Critic:true,Kinds:[{ID:"napkin",Title:"Napkin sketch"}],Picks:[{Kind:"napkin",Topic:r.Topic}],Items:[],Rounds:[]};
      window.refresh=()=>renderFormats(document.querySelector("main"),{Live:true,Config:{Account:"fixture",AI:true},Cards:[],Formats:f});
      window.go=refresh;
      window.circle={call:async(m,p)=>{
        calls.push(m);
        switch(m){
          case "formatConcepts": if(p.Kind==="napkin"){f.Rounds=[r];return r} break;
          case "napkinEstimate":return 1.25;
          case "formatNapkinBegin":
            f.Items=[{ID:"d",Rev:1,Topic:r.Topic,Format:"napkin",Body:"A small saving",Napkin:{Round:r.ID,Words:p.Text},Draft:{}}];return "d";
          case "napkinCreate": if(p.Allow && p.Data==="1.25")return "j";break;
          case "formatNapkinJob":f.Items[0].Napkin.Job=p.Text;return true;
          case "napkinStatus":return {Status:"ready",Image:"A".repeat(524292)};
          case "formatNapkinStart":return "t";
          case "formatNapkinChunk":return p.At+p.Data.length;
          case "formatNapkinFinish": if(p.At===524292){f.Items[0].Napkin.Hash="saved";f.Items[0].Rev++;return true}break;
          case "formatCover":return document.createElement("canvas").toDataURL();
        }
        throw Error(m);
      }};
      refresh();
    }""")
    button=lambda title: page.get_by_role("button",name=title,exact=True)
    button("Compare five sketches").click()
    button("Check image cost").click()
    assert "napkinCreate" not in page.evaluate("calls")
    button("Generate for 1.25 credits").click()
    button("Save PNG").wait_for()
    page.evaluate("refresh()")
    button("Save PNG").wait_for()
    calls=page.evaluate("calls")
    assert calls.count("napkinCreate")==1 and calls.count("formatNapkinChunk")==2
    assert not errors and all("muse" not in m.lower() and m not in ["approve","formatQueue"] for m in calls), (errors,calls)
    print("WebKit passed still estimate, one submission, upload, reopen and no publication.")
    browser.close()
