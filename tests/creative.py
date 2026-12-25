"""Offline creator interface check. An optional local MP4 exercises WebKit playback and upload."""
import base64
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1]
clip = os.environ.get("CIRCLE_SAMPLE_MP4")
with sync_playwright() as pw:
    browser = pw.webkit.launch() if clip else pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH"))
    page = browser.new_page(viewport={"width": 1140, "height": 840}, offline=True)
    page.set_default_timeout(10000)
    errors = []
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.set_content('<main id="root"></main>')
    for name in ['creative','formats']:
        page.add_script_tag(path=str(root / 'web' / (name+'.js')))
    page.evaluate("""video=>{
        window.movie=video;
        window.offerPerspective=()=>{};
        window.events=[];window.sent=0;
        window.toast=t=>window.message=t;
        window.go=()=>refresh();
        window.renderMedia=el=>el.textContent="Original art";
        const item=window.exampleItem={ID:'m1',Rev:1,Format:'meme',Draft:{Reaction:'slow clap',Scene:'Old toy robot direction',Title:'Fewer meetings',Caption:'A meeting to plan it.'},Alt:'A coworker blinks.',Body:'How did an empty calendar turn into another meeting?'};
        const state={Live:true,Config:{Account:'fixture',AI:true},Cards:[],Formats:{Memes:[{ID:'office',Name:'The Office · Look to camera',Fit:'Workplace absurdity.',Direction:'Mockumentary zoom.'},{ID:'buttons',Name:'Two Buttons',Fit:'Impossible choices.',Direction:'An operator hesitates.'}],Kinds:[{ID:'meme',Title:'Meme'}],Items:[item]}};
        window.circle={call:async(method,p)=>{
            events.push(method);
            if(method==='giphySearch')return [{ID:'Abcd123',Title:'Slow Clap',Preview:''}];
            if(method==='giphyClip')return movie;
            if(method==='formatMake'){window.createdPitch=p.Format.Pitch;return 'm1'}
            if(method==='formatMusePlan'&&p.PublicTopic)return {Meme:'office',MemeWhy:'The meeting gets its own meeting.',Scene:'Setup. An organizer leaves. Turn. His chair rolls back. Payoff. The chairs reconvene without him. Staging. A conference room.'};
            if(method==='formatMusePlan'&&p.Feedback)return {Meme:'office',MemeWhy:'The chairs stay in session.',Scene:'Setup. Chairs leave. Turn. The table opens. Payoff. Folding seats pop out. Staging. A meeting room.'};
            if(method==='formatMusePlan')return p.Kind==='office'?
                {Meme:'office',MemeWhy:'The meeting that never ends deserves a look.',Scene:'An employee silently looks at the camera.'}:
                {Meme:'buttons',MemeWhy:'Two equally bad ways to fix meetings.',Scene:'A finger hovers over two buttons.'};
            if(method==='museEstimate'){window.quote={key:p.Kind,scene:p.Text};return 6}
            if(['formatMuseBegin','museCreate'].includes(method)&&(p.Kind!=='office'||p.Kind!==quote.key||p.Text!==quote.scene))throw Error('wrong style or estimate');
            if(method==='formatMuseBegin'){item.Muse={Meme:p.Kind,MemeWhy:p.Feedback,Ticket:'t1',Prompt:p.Text,Credits:6};return 't1'}
            if(method==='museCreate'&&p.Data==='6'&&p.Allow)return 'existing';
            if(method==='formatMuseJob'){item.Muse.ID=p.Text;return true}
            if(method==='museStatus')return {Status:'ready',Video:movie};
            if(method==='mediaClipStart')return 'staging';
            if(method==='mediaClipChunk'&&p.At===sent){sent+=atob(p.Data).length;return sent}
            if(method==='mediaClipFinish'&&p.Kind==='muse'&&p.At===sent){window.ok=true;return true}
            throw Error('Unexpected '+method);
        }};
        window.refresh=()=>renderFormats(document.querySelector('main'),state);
        openFormat('m1');
    }""", base64.b64encode(Path(clip).read_bytes()).decode() if clip else "")
    def click(name):
        page.get_by_role('button',name=name,exact=True).click()
    click("Slow Clap")
    page.get_by_text("View original on GIPHY").wait_for()
    click("Muse Video 2")
    scene = page.get_by_label("Scene direction")
    page.get_by_text("Two equally bad ways to fix meetings.").wait_for()
    assert scene.input_value()=="A finger hovers over two buttons."
    click("Check credit cost")
    page.get_by_text("Generate for 6 credits").wait_for()
    page.get_by_label("Meme reference").select_option("office")
    page.get_by_text("The meeting that never ends deserves a look.").wait_for()
    assert not page.get_by_text("Generate for 6 credits").is_visible()
    assert scene.input_value()=="An employee silently looks at the camera."
    click("Try another joke")
    page.get_by_text("The chairs stay in session.").wait_for()
    assert "Folding seats pop out" in scene.input_value()
    scene.fill("A worker reaches for the door as the same group files back in.")
    click("Check credit cost")
    page.get_by_text("Generate for 6 credits").wait_for()
    assert "museCreate" not in page.evaluate("events")
    click("Generate for 6 credits")
    page.wait_for_function("events.includes('museStatus')")
    if clip:
        page.wait_for_function("document.querySelector('video')?.videoWidth>0")
        assert page.get_by_role('button',name="Add video to review").is_disabled()
        page.get_by_label("Describe what happens in the clip").fill("A worker looks at the camera.")
        click("Add video to review")
        page.wait_for_function("window.ok===true")
        assert page.evaluate("sent")==Path(clip).stat().st_size
    assert page.evaluate("events.filter(v=>v==='museCreate').length") == 1
    page.evaluate("()=>{exampleItem.Motion={Provider:'muse',Ref:'existing',Alt:'The meeting.'};refresh()}")
    click("Pitch another joke")
    page.get_by_text("Use this script").wait_for()
    assert page.evaluate("exampleItem.Muse.ID==='existing'&&!events.includes('formatMuseReset')")
    click("New package")
    page.get_by_role("combobox",name="Format").select_option("meme")
    page.get_by_label("Public topic").fill("Meeting overload")
    click("Preview a joke")
    page.get_by_text("The meeting gets its own meeting.").wait_for()
    assert "formatMake" not in page.evaluate("events")
    page.get_by_label("Public topic").fill("Changed topic")
    assert not page.get_by_text("Create draft with this joke").is_visible()
    page.get_by_label("Public topic").fill("Meeting overload")
    click("Create draft with this joke")
    assert "chairs reconvene" in page.evaluate("createdPitch.Scene")
    assert page.evaluate("events.filter(v=>v==='museCreate').length") == 1
    assert not errors, errors
    print("Passed joke previews, alternate scripts, no extra credits, GIPHY selection, automatic reference, new scene on override, fresh credit estimate, one submission and job recovery" + (", WebKit playback and chunked MP4 transfer" if clip else ""))
    browser.close()
