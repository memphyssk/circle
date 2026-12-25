"""Offline WebKit checks for the GIPHY-only author and review tools."""
import base64
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1]
clip = os.environ.get("CIRCLE_SAMPLE_MP4")
with sync_playwright() as pw:
    browser = pw.webkit.launch() if clip else pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH"))
    page = browser.new_page(viewport={"width": 1140, "height": 840}, offline=True)
    page.set_default_timeout(4500)
    errors = []
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.set_content('<main id="root"></main>')
    for name in ['creative','concepts','formats']:
        page.add_script_tag(path=str(root / 'web' / (name+'.js')))
    page.evaluate("""video=>{
        window.offerPerspective=()=>{};
        window.events=[];window.saved=[];
        window.toast=t=>window.message=t;
        window.go=()=>refresh();
        window.renderMedia=()=>{throw Error('art renderer called')};
        const item={ID:'m1',Rev:1,Format:'meme',Draft:{Reaction:'slow clap',Title:'Fewer meetings',Caption:'A meeting to plan it.'},Body:'How did an empty calendar turn into another meeting?'};
        const card={ID:'c1',Rev:3,Status:'review',Title:'More checks',Kind:'post',Body:'Checking the checklists.',GiphyQuery:'office eye roll'};
        const state={Live:true,GiphyOnly:true,Config:{Account:'fixture',AI:true},Cards:[card],Formats:{Critic:true,Kinds:[{ID:'meme',Title:'GIPHY meme'}],Items:[item]}};
        window.circle={call:async(method,p)=>{
            events.push(method);
            if(method==='giphySearch')return [{ID:'Abcd123',Title:'Slow Clap',Preview:''}];
            if(method==='giphyClip')return video;
            if(method==='giphyApply'){saved.push(p);return true}
            throw Error('Unexpected '+method);
        }};
        window.refresh=()=>renderFormats(document.querySelector('main'),state);
        window.today=()=>{const el=document.querySelector('main');el.replaceChildren();reviewGiphy(el,card,state)};
        openFormat('m1');
    }""", base64.b64encode(Path(clip).read_bytes()).decode() if clip else "")
    for kind in ("format", "card"):
        if kind == "format":
            assert "Finding a matching GIPHY meme" in page.locator("main").inner_text()
            assert not page.locator(".fm-media-bar").is_visible()
            assert page.evaluate("events")==[]
            page.get_by_text("Search GIPHY yourself (optional)",exact=True).click()
            page.get_by_text("Search GIPHY",exact=True).click()
        if kind == "card":
            page.evaluate("today()")
            assert page.locator('.fm-media-bar input').input_value() == "office eye roll"
            page.get_by_text("Search GIPHY", exact=True).click()
        page.get_by_text("Slow Clap", exact=True).click()
        page.get_by_text("Use this GIPHY meme", exact=True).wait_for()
        text = page.locator("main").inner_text()
        assert all(x not in text for x in ("Napkin", "Higgsfield", "Muse Video", "Screen story", "Add to review", "Restore original")), text
        if clip:
            page.get_by_text("Use this GIPHY meme",exact=True).click()
            data=page.evaluate("saved.at(-1)")
            assert data['Kind']==kind and data['Allow'] and data['Data']=='Abcd123' and data['Rev']==(1 if kind=='format' else 3), data
    assert not errors,errors
    assert set(page.evaluate("events")) <= {"giphySearch","giphyClip","giphyApply"}
    print("GIPHY-only Formats and Today passed")
    browser.close()
