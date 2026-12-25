"""Offline check for the current GIPHY-only format contract.

The former screen-story fixture exercised a retired generated-video workflow.
Circle now keeps the creative review path on existing GIPHY media, so this
check verifies that the old creator controls stay unavailable in the active
mode.
"""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH"))
    page = browser.new_page(viewport={"width": 1080, "height": 920}, offline=True)
    page.set_default_timeout(4500)
    errors = []
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.set_content('<main id="root"></main>')
    page.add_script_tag(path=str(ROOT / "web" / "concepts.js"))
    page.add_script_tag(path=str(ROOT / "web" / "formats.js"))
    page.evaluate("""()=>{
      window.offerPerspective=()=>{};
      window.toast=t=>window.message=t;
      window.circle={call:async()=>{throw Error('legacy creator call')}};
      const idea={Kind:'gif',Title:'Office eye roll',Query:'office eye roll',Setup:'Another meeting?',Turn:'The calendar says yes.',Payoff:'Of course it does.'};
      const round={ID:'g1',Pick:1,Topic:'Unnecessary meetings',Ideas:Array.from({length:5},(_,i)=>({...idea,Title:idea.Title+i})),Reviews:Array.from({length:5},(_,i)=>({Decision:i?'forced':'keep',Reason:'Review '+i})),Tension:'Filling empty calendars'};
      window.state={Live:true,GiphyOnly:true,Config:{Account:'fixture',AI:true},Cards:[],Formats:{Critic:true,Kinds:[{ID:'meme',Title:'GIPHY meme'}],Picks:[],Items:[],Rounds:[round],Taste:[]}};
      window.refresh=()=>renderFormats(document.querySelector('main'),window.state);
      refresh();
    }""")
    text = page.locator("main").inner_text()
    assert "Choose a format" in text
    assert "Muse Video 2" not in text
    assert "Higgsfield" not in text
    assert "Add video to review" not in text
    assert not errors, errors
    print("GIPHY-only mode hides the retired video-generation controls.")
    browser.close()
