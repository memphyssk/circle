"""Profile-first interviews, daily planning and linked research using synthetic records."""
import json, os, subprocess, tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright
base=Path(__file__).resolve().parents[1]
def main():
 with tempfile.TemporaryDirectory() as d,sync_playwright() as pw:
  env=dict(os.environ,CIRCLE_HOME=d)
  cli=Path(d)/'circle'
  subprocess.run(['go','build','-buildvcs=false','-o',str(cli),'./cmd/circle'],check=True,cwd=base)
  process=subprocess.Popen([str(cli)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,env=env)
  def call(data):
   process.stdin.write(json.dumps(data)+'\n');process.stdin.flush()
   while True:
    line=process.stdout.readline()
    assert line,"Agent stopped unexpectedly"
    r=json.loads(line)
    if 'event' in r:
     if r['event']=='notice':print(r['data'])
     continue
    return r
  try:
   browser=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM_PATH'),headless=True,args=['--disable-gpu'])
   page=browser.new_page(viewport={'width':1320,'height':860})
   errors=[]
   page.on('pageerror',lambda err:errors.append(str(err)))
   page.on('console',lambda msg:print(msg.text) if msg.type=='error' else None)
   page.set_default_timeout(4000)
   page.route('http**/*',lambda route:route.abort())
   page.expose_function('runEngine',call)
   page.add_init_script('''let request=0; window.circle={call:async(method,params={})=>{const x=await runEngine({method,params,id:String(++request)});if(x.error)throw new Error(x.error);return x.result},openExternal:()=>false,getLoginEnabled:()=>false};''')
   page.goto((base/'web'/'index.html').as_uri())
   def snap(name):
    if os.getenv('SNAPS'):
     page.wait_for_timeout(240)
     page.screenshot(path=str(Path(os.getenv('SNAPS'))/(name+'.png')))
   def click(a,v=None):
    if a=="go" and v not in ("today","people","intel","agenda","agent","settings"):
     page.locator('#rail [data-a="jump"]').click()
     page.locator('#switcher [data-route="'+v+'"]').click()
     return
    page.click('[data-a="'+a+'"]'+('' if v==None else '[data-val="'+v+'"]'))
   page.wait_for_selector('.start')
   assert page.evaluate('s.Live')
   click("go","interview")
   page.locator(".iv-setup").wait_for()
   snap("interview-setup")
   assert not page.locator(".iv-question").count()
   assert page.locator('.iv-accounts').count()==1
   assert not page.locator('#iv-profile, #iv-about, #iv-samples').count()
   assert "Analyze on this Mac" not in page.locator(".iv-page").inner_text()
   # Use the built-in fictional profile for the optional interview flow.
   # Live pipeline integration tests provide mocked browser and AI evidence.
   page.evaluate('act("workspace")')
   page.wait_for_function('!s.Live&&s.Interview.Ready')
   click("go","interview")
   page.locator(".iv-question").wait_for()
   snap("interview-analysis")
   page.locator(".iv-choice").first.click()
   page.get_by_text("Save answer",exact=True).click()
   page.wait_for_function("s.Interview.Count===2")
   page.locator(".iv-choice").first.click()
   page.locator(".iv-panel .iv-check input").check()
   page.get_by_text("Save answer",exact=True).click()
   page.wait_for_function("s.Interview.Answers.length===2")
   page.locator("summary",has_text="Your answers · 2").click()
   page.locator("summary",has_text="Writing voice").first.click()
   page.fill("#iv-edit-voice","Keep the questions and shorter paragraphs.")
   page.get_by_text("Update answer",exact=True).first.click()
   page.wait_for_function("s.Interview.Answers.some(a=>a.Text==='Keep the questions and shorter paragraphs.')")
   page.select_option(".iv-pace select","manual")
   page.wait_for_function("s.Interview.Pace==='manual'")
   def choose(t):
    page.get_by_role('button',name=t,exact=True).first.click()
   click("go","agent")
   page.wait_for_selector(".planner-metrics")
   assert not page.locator('.planner-banner').get_by_text("Ask Me · 1 waiting").count()
   assert page.evaluate("s.Agent.Daily&&s.Agent.Challenges&&s.Research.Daily&&!s.Research.Paid")
   for tab in ['agent','interview','mission','radar','scout','research','opportunities']:
    click('go',tab)
    assert page.locator('#panel').inner_text().strip(),tab
    assert page.evaluate('document.body.scrollWidth<=innerWidth'),tab
    snap(tab)
   click('go','agent')
   choose('Preferences')
   page.locator('#modal input').first.uncheck()
   choose('Save preferences')
   page.wait_for_function('!s.Agent.Daily')
   choose('Pause')
   choose('Paused')
   choose('Resume')
   choose('Active')
   page.locator('.planner-step button').first.click()
   page.wait_for_selector('.rs-finding')
   assert page.locator('.rs-cite').count()>=1
   assert not page.locator('.rs-form button').is_enabled()
   choose('Watch')
   page.wait_for_function('s.Research.Items[0].Watch')
   click('go','agent')
   choose('Review card')
   page.wait_for_selector('.planner-review')
   page.locator('.planner-review summary').click()
   page.locator('.planner-review').scroll_into_view_if_needed()
   snap('critic')
   click('go','radar')
   choose('Investigate')
   page.wait_for_selector('.rs-form')
   assert page.locator('.rs-form input').input_value()
   snap("investigate")
   page.set_viewport_size({'width':940,'height':610})
   for tab in ['agent','interview','mission','radar','scout','research']:
    click('go',tab)
    assert page.evaluate("document.body.scrollWidth<=innerWidth&&document.getElementById('view').scrollWidth<=document.getElementById('view').clientWidth+2"),tab
   assert not errors,errors
   print("Profile gate, scoped interview answers, autonomous planning controls, evidence, critique and linked research passed")
   browser.close()
  finally:
   process.stdin.close();process.wait(timeout=5)
   if 'errors' in locals():print('Browser errors',errors)
if __name__=='__main__':main()
