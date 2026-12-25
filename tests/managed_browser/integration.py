"""Offline smoke tests. Real Bridge code and HTML run in Chromium isolated worlds.
chrome.* transport, window states, site responses, redirects and Mac requests are fixtures.
The default test checks unavailable navigation first, then connects a mock agent.
Run individually with --repair, --menu and --swap for recovery and account changes.
--model adds a mock desktop model and real JPEG captures of local fixture pages.
Use --model --no-vision to check the same navigation without image permission.
--feeds verifies agent navigation, view selection and timeline scans after profile reads.
--verify-route checks a simulated retry through X search, Back, Replies and a permalink.
--notice checks LinkedIn notification navigation, identity verification and safe attribution.
"""
import asyncio, base64, json, os, sys, time
from pathlib import Path
from playwright.async_api import async_playwright

base=Path(__file__).resolve().parent
root=base.parents[1]
ext=root/'Extension'
manifest=json.loads((ext/'manifest.json').read_text())
feeds='--feeds' in sys.argv
verify_route='--verify-route' in sys.argv
model='--model' in sys.argv or feeds
vision=model and '--no-vision' not in sys.argv
li='https://www.linkedin.com/in/alex/'
me='https://www.linkedin.com/in/me/'
activity=li+'recent-activity/all/'
x='https://x.com/circle_reader' if verify_route else 'https://x.com/test_user'
home='https://x.com/home'
feed='https://www.linkedin.com/feed/'
notices='https://www.linkedin.com/notifications/'
nav='<nav><a href="/feed/">Home</a><a href="/mynetwork/">My Network</a><a href="/notifications/">Notifications</a><button aria-haspopup="menu" aria-label="Me">Me</button></nav>'
xnav='<header><nav role="navigation"><a aria-label="Home" href="/home">Home</a><a href="/notifications">Notifications</a><a data-testid="AppTabBar_Profile_Link" href="/Test_User">Profile</a></nav></header>'
tabs=[dict(id=n,windowId=1,active=n==10,incognito=False,status='complete',discarded=False,url=url) for n,url in ((10,home),(11,li),(12,feed))]

parent='https://x.com/reader_b/status/12345'
search='https://x.com/search?q=from%3Acircle_reader%20teams&f=live'
replies=x+'/with_replies'
reply_url=x+'/status/28700'
other_reply=x+'/status/28699'
parent_text='Public product release and its cost.'
approved='What does that mean for small teams?'

def retry_fixture(url):
    def tweet(url,text,relation=''):
        account=url.split('/status/')[0]
        who=account.rsplit('/',1)[1]
        return f'''<article data-testid="tweet" {relation}>
          <div data-testid="User-Name"><a href="{account}">{who}</a><a href="{account}">@{who}</a></div>
          <a href="{url}"><time datetime="2026-01-10T09:00:00Z">Jan 10</time></a>
          <div data-testid="tweetText">{text}</div></article>'''
    original=tweet(parent,parent_text)
    screens={
      home:'<h1>Home</h1>',
      parent:original+'<button onclick="throw Error(\'Unexpected reply click\')">Reply</button>',
      search:'<h1>Search results</h1><a href="/circle_reader/with_replies">Replies</a>',
      replies:tweet(other_reply,approved)+tweet(reply_url,approved),
      other_reply:tweet('https://x.com/reader_b/status/12344','Another topic')+tweet(other_reply,approved,'data-in-reply-to-status-id="12344"'),
      reply_url:original+tweet(reply_url,approved,'data-in-reply-to-status-id="12345"')
    }
    return xnav.replace('Test_User','circle_reader')+'<main><section data-testid="primaryColumn">'+screens[url]+'</section></main>'

def timeline(url):
    # Replace the first card on scroll. Recovering both is only possible if
    # the isolated reader keeps its observations across independent batches.
    if url==feed:
        header=nav+'<div class="global-nav__me"><a href="/in/alex/">Signed-in profile</a></div>'
        controls='''<button id="sort" onclick="document.querySelector('[role=menu]').hidden=false">Sort by: Top</button>
        <div role="menu" hidden><button role="menuitem" onclick="this.parentElement.hidden=true; document.getElementById('sort').innerText='Sort by: Recent'">Recent</button></div>'''
        card='''<article data-urn="urn:li:activity:7654321"><a data-view-name="feed-actor" href="/in/jamie/">Jamie</a>
        <time datetime="2026-12-10T09:00:00Z">Dec 10</time>
        <div data-view-name="feed-commentary">First insight <a href="https://techcrunch.com/story">Article</a></div>
        <span class="social-details-social-counts__reactions-count">238</span></article>'''
    else:
        header=xnav
        controls='''<div role="tablist"><button role="tab" aria-selected="true">For you</button>
        <button role="tab" aria-selected="false" onclick="this.previousElementSibling.setAttribute('aria-selected','false');this.setAttribute('aria-selected','true')">Following</button></div>'''
        card='''<article data-testid="tweet">
        <div data-testid="User-Name"><a href="/Jamie">Jamie</a><a href="/Jamie/status/7654321"><time datetime="2026-12-10T09:00:00Z">Dec 10</time></a></div>
        <div data-testid="tweetText">First insight <a href="https://techcrunch.com/story">Article</a></div>
        <button data-testid="like" aria-label="238 Likes. Like">238</button></article>'''
    return header+'<main style="min-height:2200px"><section data-testid="primaryColumn">'+controls+card+'''</section></main>
      <script>addEventListener('scroll',()=>{
        const node=document.querySelector('article');
        node.outerHTML=node.outerHTML.replace('First insight','Second insight').replace('7654321','7654322');
        document.querySelector('article').style.marginTop='560px';
      },{once:true})</script>'''

def html(url,initial=False):
    if url==notices:
        identity='<div class="global-nav__me"><a href="/in/alex/">Signed-in profile</a></div>'
        row='''<div><a href="/in/jamie/">Member photo</a>
        <span>Jamie Lane</span> <span>reposted an article</span><span>2h</span>
        <button aria-label="More options" onclick="throw Error('Unexpected menu')"><svg aria-hidden="true"></svg></button>
        <a href="/feed/?trk=test">View</a></div>'''
        return nav+identity+'<main>'+row.replace('<div>','<div><a href="/in/other/">Other</a>')+row+'</main>'
    if verify_route and url.startswith('https://x.com/'):
        return retry_fixture(url)
    if url=='https://www.linkedin.com/in/someone-else/':
        return nav+'<main><h1>Someone Else</h1></main>'
    if url.startswith(activity):
        identity='<div class="global-nav__me"><a href="/in/alex/">Signed-in profile</a></div>' if feeds else ''
        return nav+identity+'''<main><article data-urn="urn:li:activity:1234567890"><a data-view-name="feed-actor" href="/in/alex/">Alex Wu</a>
        <time datetime="2024-06-11T00:01:02Z">Date</time><p data-view-name="feed-commentary">An original example for LinkedIn.</p></article></main>'''
    if url.startswith(li):
        extra='' if not model or initial else '''<button aria-label="Edit intro">Edit intro</button>
        <a href="/in/alex/recent-activity/all/">Show all activity</a>'''
        return nav+'''<main><section><h1>Alex Wu</h1><p class="text-body-medium break-words">Product lead</p>'''+extra+'''</section>
        <section><h2>About</h2><p>Building products with a small team.</p></section></main>'''
    if url.startswith(feed):
        if model:
            # No static self link or recognized Me button. An unfamiliar menu
            # must be chosen by its observed id, then the page observed again.
            return nav.replace('Me','My space')+"""
            <main><article><a href="/in/someone-else/">Someone Else</a>Feed example</article></main>
            <script>
            const trigger=document.querySelector('[aria-label="My space"]');
            trigger.setAttribute('aria-expanded','false');
            trigger.onclick=()=>setTimeout(()=>{
                if(trigger.getAttribute('aria-expanded')==='true')return;
                trigger.setAttribute('aria-expanded','true');
                document.body.insertAdjacentHTML('beforeend','<section role="menu"><a href="/in/alex/">View profile</a></section>');
            },120);
            </script>"""
        trigger='' if '--menu' not in sys.argv else """<script>
        const trigger=document.querySelector('[aria-label="Me"]');
        trigger.setAttribute('aria-expanded','false');
        trigger.onclick=()=>setTimeout(()=>{
            if(trigger.getAttribute('aria-expanded')==='true')return;
            trigger.setAttribute('aria-expanded','true');
            document.body.insertAdjacentHTML('beforeend','<section role="menu"><a href="/in/Alex/">View profile</a></section>');
        },340);
        </script>"""
        return nav+trigger+'''<main><article><a href="/in/someone-else/">Someone Else</a>Feed example</article></main>'''
    if url.startswith('https://x.com/'):
        article='''<main><section data-testid="primaryColumn"><article data-testid="tweet">
        <div data-testid="User-Name"><a href="/Test_User">Test User</a><a href="/Test_User/status/123456789012345"><time datetime="2024-06-12T08:09:10Z">2024</time></a></div>
        <p data-testid="tweetText">An original example on X.</p></article></section></main>'''
        profile_nav=xnav if url==home else '<header role="banner"><nav><a aria-label="Profile" href="/Test_User">Profile</a></nav></header>'
        if model:
            if url==home and not initial:
                # The top-level nav is authentic, but neither a test ID nor
                # the regular header/primary-nav selector is available.
                return '<nav><a href="/home">Home</a><a href="/notifications">Notifications</a><a href="/test_user">Profile</a></nav>'+article
            return xnav+article
        return article+'<script>setTimeout(()=>document.body.insertAdjacentHTML("afterbegin",'+json.dumps(profile_nav)+'),500)</script>'
    return '<main>Sign In</main>'

async def main(delivery=None):
  async with async_playwright() as pw:
    path=os.environ.get('CHROMIUM_PATH')
    b=await pw.chromium.launch(executable_path=path, headless=True, args=['--disable-gpu','--host-resolver-rules=MAP * ~NOTFOUND'])
    c=await b.new_context()
    errors=[]
    def record(msg): errors.append(msg);print('ERROR', msg, flush=True)
    c.on('page',lambda p:p.on('pageerror',lambda e:record(str(e)[:250])))
    c.on('console',lambda msg:record(msg.text[:240]) if msg.type=='error' else None)
    worker=await c.new_page()
    changed=False
    initially=True
    reading_feeds=False
    async def route(req):
      url=req.request.url
      if url.startswith('https://circle.local/'):
        filename = url.split('/')[-1]
        if filename in ('popup.html','popup.js','popup.css'):
          return await req.fulfill(path=ext/filename)
        return await req.fulfill(status=200,content_type='text/html',body='<!doctype html><title>Worker</title>')
      if url == me:
        if model:
          # A fixed /in/me/ redirect alone must not be sufficient for this test.
          return await req.fulfill(status=200,content_type='text/html',body='<main>Profile unavailable</main>')
        if changed:
          return await req.fulfill(status=200,content_type='text/html',body='<script>location.replace("/in/other/")</script>')
        return await req.fulfill(status=200,content_type='text/html',body='<script>location.replace("/in/alex/")</script>')
      if url=='https://www.linkedin.com/in/other/':
        return await req.fulfill(status=200,content_type='text/html',body='<!doctype html>'+html(li).replace('Alex Wu','Other Name'))
      if url.startswith(('https://www.linkedin.com/','https://x.com/')):
        content=timeline(url) if reading_feeds and url in (feed,home) else html(url,initially)
        return await req.fulfill(status=200,content_type='text/html',body='<!doctype html><meta charset="utf-8">'+content)
      return await req.abort()
    await c.route('**/*',route)
    pages={}
    frames={}
    traces=[]
    async def isolated(id,js):
      client,cid=frames[id]
      result=await client.send('Runtime.evaluate',dict(expression=js,contextId=cid,returnByValue=True,awaitPromise=True))
      assert 'exceptionDetails' not in result, result['exceptionDetails']
      return result['result'].get('value',None)
    async def open_page(id,url):
      print('NAV',id,url,flush=True)
      assert url.startswith(('https://www.linkedin.com/','https://x.com/')),url
      old=pages.get(id)
      if old is None:
        page=await c.new_page()
        client=await c.new_cdp_session(page)
        await client.send('Runtime.enable')
        await client.send('Page.enable')
        def ctx(payload):
          if payload['context']['name']=='Circle fixture':
            frames[id]=(client,payload['context']['id'])
        client.on('Runtime.executionContextCreated',ctx)
        inject=id not in (10,12)
        if inject:
          conf=next(v for v in manifest["content_scripts"] if url.startswith(v["matches"][0][:-1]))
          assert conf['run_at']=='document_start' and conf.get('world')=='ISOLATED'
          # Deliver isolated-reader progress to this worker with metadata from
          # the simulated tab. Bind each callback to its originating document.
          async def dispatch(event):
            context_id=event['executionContextId']
            if event['name']!='circleSend' or frames.get(id)!=(client,context_id):return
            num,packet=json.loads(event['payload'])
            assert packet['op'] in ('liveLog','feedProgress') or delivery and packet['op'] in ('publishStep','permit'),packet
            answer=await worker.evaluate('''async ([id,documentId,packet])=>{
              const tab=await chrome.tabs.get(id);
              return deliver(packet,{id:chrome.runtime.id,frameId:0,tab,url:tab.url,documentId});
            }''',[id,str(context_id),packet])
            if frames.get(id)==(client,context_id):
              await isolated(id,"circleAnswer("+str(num)+","+json.dumps(answer)+")")
          client.on('Runtime.bindingCalled',dispatch)
          await client.send('Runtime.addBinding',dict(name='circleSend',executionContextName='Circle fixture'))
          source="""window.chrome={};
          const listeners=[],callbacks=new Map();
          let serial=0;
          window.circleAnswer=(n,data)=>{callbacks.get(n)(data);callbacks.delete(n);};
          chrome.runtime={id:'test',onMessage:{addListener(listener){listeners.push(listener)}},
            sendMessage:m=>new Promise(resolve=>{
              callbacks.set(++serial,resolve);circleSend(JSON.stringify([serial,m]));
            })};
          window.identity=m=>new Promise(resolve=>{
            const replies=listeners.map(listener=>listener(m,{id:'test'},resolve));
            if(!replies.includes(true))resolve(undefined);
          });
          // Reads can run in obscured windows. A delivery check uses a visible tab.
          const obscured="""+json.dumps(not verify_route)+""";
          Object.defineProperty(document,'hidden',{configurable:true,get:()=>obscured});
          Object.defineProperty(document,'visibilityState',{configurable:true,get:()=>obscured?'hidden':'visible'});
          """ + '\n'.join((ext/f).read_text() for f in conf['js'])
          await client.send('Page.addScriptToEvaluateOnNewDocument',dict(source=source,worldName="Circle fixture"))
        pages[id]=(page,client,inject)
      else:
        page,client,inject=old
      frames.pop(id,None)
      await page.goto(url)
      if url==me and not model:await page.wait_for_url('https://www.linkedin.com/in/other/' if changed else li)
      if inject:
        assert id in frames
        assert await isolated(id,"typeof window.identity==='function' && document.hidden==="+json.dumps(not verify_route))
        assert await page.evaluate("typeof window.CircleBridge==='undefined' && typeof window.CircleX==='undefined' && typeof window.identity==='undefined'")
      return page.url
    async def ask_page(id,msg):
      if id not in frames:
        raise RuntimeError("Could not establish connection. Receiving end does not exist.")
      result=await isolated(id,"identity("+json.dumps(msg)+")")
      brief=dict(result or {}) if isinstance(result,dict) else {}
      brief.pop('items',None)
      traces.append((id,msg.get('op'),brief))
      if '--debug' in sys.argv or msg.get('op')=='run':print('RESP',traces[-1],flush=True)
      return result
    async def capture_page(id,options):
      assert vision and id>=100 and options['format']=='jpeg',(id,options)
      page=pages[id][0]
      assert page.url.startswith(('https://www.linkedin.com/','https://x.com/'))
      jpeg=await page.screenshot(type='jpeg',quality=options.get('quality',62))
      return 'data:image/jpeg;base64,'+base64.b64encode(jpeg).decode('ascii')
    await worker.expose_function('capturePage',capture_page)
    await worker.expose_function('openPage',open_page)
    await worker.expose_function('askPage',ask_page)
    async def show_popup():
      popup=await c.new_page()
      async def deliver(packet):return await worker.evaluate("packet=>deliver(packet)",packet)
      await popup.expose_function('sendToWorker',deliver)
      await popup.add_init_script('window.chrome={};chrome.runtime={sendMessage:p=>sendToWorker(p)}')
      await popup.goto('https://circle.local/popup.html')
      await popup.wait_for_function('!document.querySelector("#refresh").disabled',timeout=9600)
      state=await popup.evaluate('Array.from(document.querySelectorAll(".state")).map(el=>el.dataset.state)')
      assert state==['ready','ready'],(state, await popup.locator('body').inner_text())
      assert 'linkedin.com/in/alex' in await popup.locator('#linkedin .detail').inner_text()
      assert '@test_user'==await popup.locator('#x .detail').inner_text()
      assert 'online'==await popup.locator('#mac').get_attribute('data-state')
      assert all([await popup.locator('#'+s+' input').is_checked() for s in ['x','linkedin']])
      await popup.close()
      print('PASS popup and native status agree on both accounts',flush=True)
    async def boot():
      await worker.goto('https://circle.local/host')
      imports=['protocol.js','navigator-worker.js','reddit-worker.js']
      await worker.evaluate('(data)=>Object.assign(window,data)',{'initialTabs':tabs,'versionTag':manifest['version'],
        'loadedScripts':imports,'simulateModel':model,'allowVision':vision})
      await worker.add_script_tag(path=base/'host.js')
      for name in imports+['worker.js']:
        await worker.add_script_tag(path=ext/name)
    async def wait(js, timeout=16000):
      await worker.wait_for_function(js,timeout=timeout)
    async def verify_model():
      events=await worker.evaluate('sim.eventlog')
      choices=[row[1:] for row in events if row[0]=='decision']
      opened=[(site,label.casefold()) for site,goal,path,action,label in choices if goal=='identity' and action=='open']
      assert ('linkedin','someone else') in opened,choices
      assert any(row[0]=='navigate' and '/in/someone-else' in row[2] for row in events),events
      assert ['linkedin','identity','/in/someone-else/','back',''] in choices,choices
      assert not await worker.evaluate("sim.messages.some(m=>m.account?.includes('/in/someone-else/'))")
      assert ('linkedin','my space') in opened,choices
      assert ('linkedin','view profile') in opened,choices
      assert opened.index(('linkedin','my space')) < opened.index(('linkedin','view profile')),choices
      assert ('x','profile') in opened,choices
      assert any(row[0]=='pageAction' and row[2]=='open' for row in events),events
      packets=await worker.evaluate("""sim.messages.filter(m=>m.type==='observePage').map(m=>({
        id:m.id,site:m.page.site,goal:m.page.goal,path:m.page.path,
        image:m.page.image?.length||0,history:m.page.history,controls:m.page.controls.length
      }))""")
      assert len({p['id'] for p in packets})==len(packets),packets
      assert any(goal=='own' and action=='target' for site,goal,path,action,label in choices),choices
      assert any(p['image']>100 for p in packets)==vision,packets
      assert any(e[0]=='capture' for e in events)==vision,events
      assert {('linkedin','owner'),('linkedin','own'),('x','own')} <= {(p['site'],p['goal']) for p in packets},packets
      print('PASS model loop, exploring a byline without pairing it, back, new menu link, both profiles, verified reads, stale decision rejection, images',vision,flush=True)
    ready="sim.messages.at(-1)?.linkedInState==='ready'&&sim.messages.at(-1)?.xState==='ready'"
    async def both():
      await wait(ready,30000)
      packet=await worker.evaluate('sim.messages.at(-1)')
      assert packet['account']==li and packet['xAccount']==x,packet
      all_tabs=await worker.evaluate('sim.tabs')
      assert len(all_tabs)==5,all_tabs
      assert all_tabs[:3]==tabs,all_tabs
      assert all(t['windowId']==2 for t in all_tabs[3:]),all_tabs
      history=await worker.evaluate('sim.eventlog')
      assert all(row[1]>=100 for row in history if row[0] not in ('window','focus','decision')),history
      assert len([r for r in history if r[0]=='window' and r[2].get('focused')==False])==1,history
      assert all(r[2].get('focused')!=True for r in history if r[0]=='focus'),history
      return all_tabs
    async def verify_reply_route():
      # Use the real worker and isolated content scripts, including a new
      # document at each navigation. Only simulate the Mac's model choices.
      req=dict(type='execute',id='a'*32,agentic=True,judgment=True,retry=True,reconcile=True,
               kind='comment',account=x,profile=parent.split('/status/')[0],url=parent,
               author='Jamie',targetText=parent_text,body=approved)
      start=await worker.evaluate('sim.eventlog.length')
      await worker.evaluate("p=>sim.native({...p,approved:Date.now()-50,deadline:Date.now()+55000})",req)
      actions=[]
      for step in range(1,8):
        await wait(f"sim.messages.some(m=>m.job==='{req['id']}' && m.page?.step==={step} || m.id==='{req['id']}')")
        packet=await worker.evaluate("id=>sim.messages.filter(m=>m.job===id && m.type==='observePublish' || m.id===id).at(-1)",req['id'])
        assert packet['type']=='observePublish',packet
        view=packet['page']
        assert view['phase']=='reconcile' and view['step']==step,view
        assert all(o['action'] not in ('type','submit','attach') for o in view['options'])
        evidence=json.loads(view['evidence'])
        assert not evidence['candidates'] or step==7,evidence
        path=''
        target=None
        if step==1:
          # This search was never supplied by the tab, approval or worker.
          action,path='navigate',search.removeprefix('https://x.com')
        elif step==2:
          assert 'Search results' in evidence['navigation']['summary'],evidence
          link=next(c for c in evidence['navigation']['controls'] if c['label']=='Replies')
          replies_path=link['path']
          assert replies_path=='/circle_reader/with_replies'
          action='back'
        elif step==3:
          assert parent_text in evidence['navigation']['summary'],evidence
          action,path='navigate',replies_path
        elif step in (4,6):
          # Identical text on two profile entries cannot prove which parent is right.
          matches=[row['url'] for row in evidence['leads'] if row['text']==approved]
          assert matches==[other_reply,reply_url] and not any(o['action']=='confirm' for o in view['options']),evidence
          match=matches[0 if step==4 else 1]
          target=[o['id'] for o in view['options'] if o['action']=='open'][evidence['links'].index(match)]
          action='open'
        elif step==5:
          assert 'Another topic' in evidence['navigation']['summary'],evidence
          assert not any(o['action']=='confirm' for o in view['options']),view
          action='back'
        else:
          row=next(row for row in evidence['candidates'] if row['url']==reply_url)
          assert row['text']==approved and row['receipt']==parent,row
          action,target='confirm',row['id']
        choice=next((o for o in view['options'] if o['action']==action and (target is None or o['id']==target)),None)
        assert choice,(step,action,target,view['options'])
        actions.append(action)
        answer=dict(type='publishDecision',id=packet['id'],job=packet['job'],action=action,target=choice['id'],path=path)
        await worker.evaluate('p=>sim.native(p)',answer)
        if action=='confirm':break
      await wait(f"sim.messages.some(m=>m.id==='{req['id']}')")
      result=await worker.evaluate("id=>sim.messages.find(m=>m.id===id)",req['id'])
      assert result['status']=='confirmed' and result['url']==reply_url and result['receipt']==parent,result
      events=(await worker.evaluate('sim.eventlog'))[start:]
      visits=[row for row in events if row[0]=='navigate']
      assert [row[2] for row in visits]==[parent,search,parent,replies,other_reply,replies,reply_url],visits
      assert len({row[1] for row in visits})==1 and visits[0][1]>=100,visits
      assert not any(row[0]=='run' for row in events) and not errors,events
      assert (await worker.evaluate('sim.tabs'))[:3]==tabs
      print('PASS X retry through search, back, Replies and permalink, correct parent with no send',actions,flush=True)
    async def read(index,account,url,source,body):
      nonlocal changed
      id=str(index)*32
      await worker.evaluate('(args)=>sim.native({...args,deadline:Date.now()+55000})',dict(type='read',account=account,url=url,id=id,source=source,since=0,limit=1))
      if index==1:
        await wait("sim.eventlog.some(row=>row[0]==='run' && row[2]==='owner')")
        await worker.evaluate("for(const tabId of [11,10])chrome.tabs.onActivated.fire({tabId,windowId:1})")
        if '--swap' in sys.argv:changed=True
      await wait("sim.messages.some(m=>m.id==='"+id+"')",55000)
      packet=await worker.evaluate('(id)=>sim.messages.find(m=>m.id===id)',id)
      if changed:
        assert packet['status']=='error' and not packet['items'],packet
        print('PASS account change before confirmation rejected entire LI capture',packet['reason'],flush=True)
        return
      assert packet['status']=='ok' and packet['account']==account and len(packet['items'])==1,packet
      assert body in packet['items'][0]['text'] and packet['items'][0]['profile']==account,packet
      print('PASS',source,'on',url,packet['reason'],flush=True)
    async def read_feed(site,account,url,lane,tab_id):
      linkedin=site=='linkedin'
      actor='https://www.linkedin.com/in/jamie/' if linkedin else 'https://x.com/jamie'
      first=feed+'update/urn:li:activity:7654321/' if linkedin else actor+'/status/7654321'
      if linkedin:
        # Activity can keep the signed-in navigation but lose the account card
        # between the profile request and the network feed request.
        await pages[tab_id][0].locator('.global-nav__me').evaluate('el=>el.remove()')
        assert not (await ask_page(tab_id,dict(op='identity')))['account']
      req=dict(type='read',id=('4' if linkedin else '5')*32,account=account,url=url,source='feed',since=0,limit=3 if linkedin else 2,
               feed=dict(deep=True,lane=lane,known=[first]))
      await worker.evaluate('(args)=>sim.native({...args,deadline:Date.now()+55000})',req)
      await wait("sim.messages.some(m=>m.id==='"+req['id']+"')",55000)
      packet=await worker.evaluate('(id)=>sim.messages.find(m=>m.id===id)',req['id'])
      assert packet['status']=='ok' and packet['account']==account and len(packet['items'])==2,packet
      scan=packet['scan']
      assert scan['batches']>=2 and scan['lane']==lane and scan['seen']==2 and scan['known']==1,scan
      if linkedin:
        assert not scan['partial'] and scan['stop']=='agent finished',scan
      else:
        assert scan['partial'] and scan['stop']=='item limit',scan
      for i,item in enumerate(packet['items']):
        assert item['url']==first.replace('7654321',str(7654321+i)) and item['profile']==actor,item
        assert item['kind']=='post' and ['First insight','Second insight'][i] in item['text'],item
        assert item['extra']['likes']==238 and item['extra']['links']==['https://techcrunch.com/story'],item
      events=await worker.evaluate('sim.eventlog')
      assert ['run',tab_id,'feed',True] in events,events
      decisions=[row[3:] for row in events if row[:3]==['decision',site,'feed']]
      assert decisions[0][1:]==['open','Home'],decisions
      if linkedin:assert decisions[0][0].endswith('/recent-activity/all/'),decisions
      # LinkedIn still delegates its visible sort changes to the planner.
      # X binds the already-selected Following control locally, then starts
      # the scan without spending another model turn.
      if linkedin:
        assert [d[1] for d in decisions]==['open']*3+['scan'],decisions
        assert decisions[-2][2]=='Recent',decisions
      else:
        assert [d[1] for d in decisions]==['open'],decisions
        assert decisions[-1][2]=='Home',decisions
      assert all(d[0]==('/feed/' if linkedin else '/home') for d in decisions[1:]),decisions
      progress=[row[4] for row in events if row[:3]==['decision',site,'continueFeed']]
      assert progress==(['done'] if linkedin else []),progress
      assert sum(tid==tab_id and op=='feedSurface' and reply.get('state')=='ready'
                 for tid,op,reply in traces)>=3,traces[-8:]
      assert await pages[tab_id][0].evaluate('scrollY>0 && document.querySelectorAll("article").length===1')
      await both()
      print('PASS',site,'agent navigation, view selection, virtual scroll, overlap and metadata',scan,flush=True)
    try:
      for t in tabs:await open_page(t['id'],t['url'])
      initially=False
      await pages[10][0].wait_for_selector('a[data-testid="AppTabBar_Profile_Link"]')
      assert await pages[11][0].inner_text('main h1')=='Alex Wu'
      if '--content' in sys.argv:
        for i,(account,url,source) in enumerate(((li,me,'owner'),(li,activity,'own'),(x,x,'own')),1):
          tab=100+i
          destination=await open_page(tab,url)
          proof=await ask_page(tab,dict(op='discover'))
          if url==me: assert proof['signedIn'] and proof['profileHint']==li and not proof['account'],proof
          if account==x: assert proof['account']==x,proof
          cmd=dict(type='read',account=account,url=destination,id=str(i)*32,source=source,since=0,limit=1,deadline=int(time.time()*1000)+30000,installation='fixture')
          reply=await ask_page(tab,dict(op='run',cmd=cmd,managed=True,ownerProof=cmd['id']))
          assert reply['status']=='ok' and len(reply['items'])==1 and reply['items'][0]['profile']==account,reply
        print('PASS content tests with actual discovery and simulated worker authorization')
        return
      await boot()
      await worker.evaluate('chrome.runtime.onInstalled.fire({reason:"update"})')
      info=await both()
      print('PASS',manifest['version'],'Both accounts discovered, separate unfocused window, two tabs, existing tabs preserved',flush=True)
      if '--notice' in sys.argv:
        await worker.evaluate("([linkedin,x])=>{window.simulateModel=true;sim.native({type:'navigator',enabled:true,linkedin,x})}",[li,x])
        req=dict(type='read',id='7'*32,account=li,url=notices,source='notifications',since=0,limit=1)
        await worker.evaluate("p=>sim.native({...p,deadline:Date.now()+35000})",req)
        await wait("sim.messages.some(m=>m.id==='"+req['id']+"')",35000)
        packet=await worker.evaluate('id=>sim.messages.find(m=>m.id===id)',req['id'])
        assert packet['status']=='ok' and packet['account']==li and len(packet['items'])==1,packet
        item=packet['items'][0]
        assert item['kind']=='notification' and not item.get('public'),item
        assert item['profile']=='https://www.linkedin.com/in/jamie/' and item['author']=='Jamie Lane',item
        assert item['text']=='Jamie Lane reposted an article' and not item.get('date'),item
        choices=await worker.evaluate("sim.eventlog.filter(e=>e[0]==='decision'&&e[2]==='notifications')")
        assert len(choices)==1 and choices[0][4]=='target',choices
        assert not errors,errors
        print('PASS one notification navigation, no second capture, ambiguous member skipped and non-public result',flush=True)
        return
      if verify_route:
        await worker.evaluate("([linkedin,x])=>{window.simulateModel=true;sim.native({type:'navigator',enabled:true,linkedin,x})}",[li,x])
        if delivery:
          await worker.evaluate("window.deliveryFixture=true")
          await delivery(worker,pages)
          assert not errors,errors
          return
        await verify_reply_route()
        return
      await show_popup()
      if '--menu' in sys.argv:
        assert not any(ev[0]=='navigate' and ev[2]==me for ev in await worker.evaluate("sim.eventlog"))
        print('PASS asynchronous Me menu discovery without redirect',flush=True)
      before=[t['id'] for t in info[3:]]
      if not model:
        # A missing model must never cause a silent visit or a read.
        for key,source,url in [('e','owner',li),('f','feed',feed)]:
          start=len(await worker.evaluate('sim.eventlog'))
          packet=dict(type='read',source=source,url=url,id=key*32,account=li,since=0,limit=1)
          await worker.evaluate("p=>sim.native({...p,deadline:Date.now()+55000})",packet)
          await wait("sim.messages.some(m=>m.id==='"+packet['id']+"')")
          reply=await worker.evaluate("id=>sim.messages.find(m=>m.id===id)",packet['id'])
          assert reply['status']=='error' and not reply['items'] and 'agent' in reply['reason'],reply
          assert not any(ev[0] in ('run','navigate') for ev in (await worker.evaluate('sim.eventlog'))[start:])
        print('PASS no automatic route or read while the agent is unavailable',flush=True)
      await worker.evaluate("""([linkedin,x])=>{
          window.simulateModel=true;
          sim.native({type:'navigator',enabled:true,linkedin,x});
      }""",[li,x])
      await read(1,li,li,'owner','Product lead')
      if changed:return
      print('PASS switching user window tabs during profile capture leaves work uninterrupted',flush=True)
      await both()
      await read(2,li,activity,'own','An original example for LinkedIn.')
      await both()
      await read(3,x,x,'own','An original example on X.')
      await both()
      history=await worker.evaluate('sim.eventlog')
      runs=[row for row in history if row[0]=='run']
      assert len(runs)==3 and runs[0][1]==runs[1][1] and runs[1][1]!=runs[2][1],history
      assert all(r[3] for r in runs),runs
      if model:await verify_model()
      if feeds:
        reading_feeds=True
        await read_feed('linkedin',li,feed,'recent',runs[0][1])
        await read_feed('x',x,home,'following',runs[-1][1])
        reading_feeds=False
      await asyncio.sleep(.7)
      await boot()
      await worker.evaluate("for(let i=0;i<5;i++)chrome.alarms.onAlarm.fire({name:'circle.reconnect'})")
      info=await both()
      assert before==[t['id'] for t in info[3:]],info
      print('PASS session restart and simultaneous alarms preserve same two managed tabs',flush=True)
      await worker.evaluate('(id)=>sim.close(id)',runs[-1][1])
      await wait("sim.tabs.some(t=>t.id>=102&&t.status==='complete')")
      info=await both()
      assert runs[-1][1] not in [t['id'] for t in info],info
      print('PASS restored closed X tab',flush=True)
      if '--repair' in sys.argv:
        for t in info[3:]:
          frames.pop(t['id'])
        steps=len(await worker.evaluate('sim.eventlog'))
        await worker.evaluate("chrome.alarms.onAlarm.fire({name:'circle.reconnect'})")
        await wait("sim.eventlog.slice("+str(steps)+").filter(row=>row[0]==='navigate').length>=2")
        await both()
        await show_popup()
        print('PASS stale receivers on both dedicated tabs repaired automatically',flush=True)
      assert not errors,errors
    except Exception:
      print('DEBUG',await worker.evaluate("""window.sim && ({tabs:sim.tabs,
        packets:sim.messages.slice(-3).map(m=>m.page?{...m,page:{...m.page,image:m.page.image?.length}}:m),
        session:localStorage.circleSession,actions:sim.eventlog.slice(-18)})"""),traces[-4:],flush=True)
      raise
    finally:
      await b.close()
if __name__=='__main__':asyncio.run(main())
