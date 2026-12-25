"""Cloud setup, cancellation and recovery UI without a network or secrets."""
from pathlib import Path
import os,json
from playwright.sync_api import sync_playwright
base=Path(__file__).resolve().parents[1]
script="""
window.saved=null;window.actions=[];window.cancel=true;
window.synth={Live:true,Config:{},Day:"2026-07-07"};
window.versions=[];
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.op==='saveFile'){if(cancel)return false;saved=JSON.parse(msg.text);return true;}
 if(msg.method==='state')return structuredClone(synth);
 if(msg.method==='backupList')return {Versions:versions,Fresh:true};
 if(msg.method==='backupKey')return "c".repeat(64);
 if(msg.method==='backupConnect'||msg.method==='backupRestore'){
  actions.push(msg.method);
  synth.Backup={Enabled:true,Last:1700000000000,Size:4096,URL:msg.params.URL,Diagnostics:true};
 }
 return true;
}}}};
"""
def main():
 with sync_playwright() as pw:
  browser=pw.webkit.launch(headless=True) if os.getenv('WEBKIT') else pw.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'),headless=True)
  page=browser.new_page(viewport={"width":982,"height":680})
  errors=[]
  page.set_default_timeout(3200)
  page.on("pageerror",lambda e: errors.append(str(e)))
  page.route("http**/*",lambda route:route.abort())
  page.add_init_script(script+(base/'Mac/Bridge.js').read_text())
  page.goto((base/'web/index.html').as_uri())
  page.wait_for_selector("#rail .nav")
  page.evaluate("go('settings')")
  def click(label):page.get_by_role('button',name=label,exact=True).click()
  click("Cloud")
  def check(obj):
   click("Connect or restore")
   page.locator('#backup-setup input[type=file]').set_input_files({'name':'test.json','mimeType':'application/json','buffer':json.dumps(obj).encode()})
   page.get_by_text("Service · "+obj['URL'],exact=True).wait_for()
   click("Check connection")
  kit={'URL':'https://example.up.railway.app','Secret':'a'*64,'Data':'b'*64}
  check(kit)
  click("Save recovery file & back up")
  assert page.evaluate('actions.length===0 && saved===null')
  page.evaluate('window.cancel=false')
  click("Save recovery file & back up")
  page.get_by_text("Backed up",exact=True).wait_for()
  assert page.evaluate('actions')==['backupConnect']
  assert page.evaluate('saved')==dict(kit,Key='c'*64)
  assert page.locator('#backup-setup').count()==0
  page.evaluate('''async()=>{synth.Backup={};versions=[{id:"d".repeat(64),created:1700000000000,size:2048}];await refresh(true);}''')
  check(dict(kit,Key='c'*64))
  assert page.get_by_label("Version to restore").input_value()=='d'*64
  assert "a"*64 not in page.locator('body').inner_text()
  assert not page.locator('#backup-setup .cv-record,#backup-setup .pv-offer').count()
  if os.getenv("SNAPS"):page.screenshot(path=str(Path(os.getenv("SNAPS"))/'cloud16.png'))
  click("Restore selected version")
  page.get_by_text("Backed up",exact=True).wait_for()
  assert page.evaluate("actions")==['backupConnect','backupRestore']
  assert not errors,errors
  print("Backup setup, recovery key save/cancel, restore and secret-field exclusions passed")
  browser.close()
if __name__=="__main__":main()
