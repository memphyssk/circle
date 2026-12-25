"""Offline X site and chrome.* transport. All decisions come from Go over stdio."""
import asyncio, json, sys, contextlib, datetime
from html import escape
import integration as sim

scenario=sys.argv[1]
if scenario in ('missing','package'):
    sim.parent=sim.x+'/status/12345' if scenario=='missing' else sim.reply_url
    if scenario=='package':sim.reply_url=sim.x+'/status/28701'
    sim.parent_text='How would you check out using only a keyboard?'
original=sim.retry_fixture
def fixture(url):
    if scenario=='package' and url==sim.home:
        return original(url).replace('<h1>Home</h1>', '''<div id="box">
          <button data-testid="tweetAudienceSelector">Everyone</button>
          <div role="textbox" data-testid="tweetTextarea_0" contenteditable="true" style="min-height:30px"></div>
          <input type="file" accept="image/png,image/jpeg"><div data-testid="attachments"></div>
          <button id="alt" aria-label="Add description">+ALT</button><button data-testid="tweetButtonInline">Post</button></div>
          <div role="dialog" hidden><textarea aria-label="Description"></textarea><button id="done">Done</button></div>
          <script>
          window.sent=[];
          const find=s=>document.querySelector(s),pic=new Image(),input=find('input');
          input.onchange=()=>{
            pic.src=URL.createObjectURL(input.files[0]);
            find('[data-testid="attachments"]').append(pic);
          };
          find('#alt').onclick=()=>{find('[role="dialog"]').hidden=false};
          find('#done').onclick=()=>{
            pic.alt=find('textarea').value;
            find('[role="dialog"]').hidden=true;
          };
          find('[data-testid="tweetButtonInline"]').onclick=()=>{
            const body=find('[role=textbox]').innerText;
            sent.push(body);
            const el=document.createElement('article');
            el.dataset.testid='tweet';
            el.innerHTML='<div data-testid="User-Name"><a href="/circle_reader">Circle</a></div>'+
              '<a href="/circle_reader/status/28700"><time>now</time></a>'+
              '<div data-testid="tweetText"></div><div data-testid="tweetPhoto"></div>';
            el.querySelector('time').dateTime=new Date().toISOString();
            el.querySelector('[data-testid="tweetText"]').textContent=body;
            el.querySelector('[data-testid="tweetPhoto"]').append(pic);
            find('#box').replaceWith(el);
          };
          </script>''')
    if url!=sim.parent:
        return original(url)
    composer='<div id="reply"><textarea aria-label="Write a reply"></textarea><button>Send reply</button></div>'
    if scenario=='remount':
        composer=composer.replace('<textarea aria-label="Write a reply"></textarea>',
            '<div role="textbox" data-testid="tweetTextarea_0" aria-label="Write a reply" contenteditable="true" style="white-space:pre-wrap;min-height:30px"><div data-block="true"><br data-text="true"></div></div>')
    html=original(sim.reply_url)
    node=html[html.rfind('<article'):html.index('</section>')]
    head=html[:html.rfind('<article')]
    if scenario=='package':node=node.replace('data-in-reply-to-status-id="12345"','data-in-reply-to-status-id="28700"')
    node=node.replace(sim.approved,escape(cmd['body']))
    if scenario in ('existing','uncertain'):
        head+=node.replace('2026-01-10T09:00:00Z',datetime.datetime.now(datetime.timezone.utc).isoformat())
    return head+composer+'''</section></main><script>
    const scenario='''+json.dumps(scenario)+''',node='''+json.dumps(node)+''';
    const panel=document.querySelector('#reply'),field=panel.firstElementChild;
    window.sent=[];
    field.addEventListener('input',()=>{
      if(scenario==='double')field.value+=field.value;
      if(scenario==='remount'){
        const next=field.cloneNode(false);
        for(const line of '''+json.dumps(cmd['body'])+'''.split('\\n')){
          const block=document.createElement('div');
          block.dataset.block='true';
          const leaf=document.createElement(line?'span':'br');
          leaf.dataset.text='true';
          leaf.textContent=line;
          block.append(leaf);next.append(block);
        }
        next.insertAdjacentHTML('beforeend','<span style="clip-path:inset(50%)">Send reply</span><div style="content-visibility:hidden">First  line.</div>');
        field.replaceWith(next);
      }
    },{once:true});
    panel.querySelector('button').onclick=()=>{
      const el=panel.firstElementChild;
      const body=el.value??Array.from(el.querySelectorAll('[data-text]')).map(x=>x.textContent).join('\\n');
      sent.push(body);
      const template=document.createElement('template');
      template.innerHTML=node;
      const article=template.content.firstElementChild;
      article.querySelector('time').dateTime=new Date().toISOString();
      article.querySelector('[data-testid="tweetText"]').textContent=body;
      panel.replaceWith(article);
    };
    </script>'''

def read():
    value=json.loads(sys.stdin.readline())
    value.pop('installation',None)
    return value

def emit(data):print(json.dumps(data),file=sys.__stdout__,flush=True)

async def delivery(worker,pages):
    global cmd
    cmd=read()
    if cmd['type']=='attachment':
        assert scenario=='package'
        await worker.evaluate('p=>sim.native(p)',cmd)
        cmd=read()
    assert cmd['account']==sim.x and cmd['url']==(sim.home if cmd['kind']=='post' else sim.parent)
    if scenario=='uncertain':
        assert cmd['verifyOnly'] and cmd['reconcile']
    if scenario=='missing':
        assert cmd['kind']=='comment' and cmd['reconcile'] and cmd['body']=='https://example.org/article'
    cursor=await worker.evaluate('sim.messages.length')
    await worker.evaluate('p=>sim.native(p)',cmd)
    for _ in range(25):
        packet=await worker.wait_for_function("""n=>sim.messages.slice(n).find(m=>['observePublish','result'].includes(m.type))""",arg=cursor,timeout=30000)
        data=await packet.json_value()
        cursor=await worker.evaluate('sim.messages.length')
        assert data.get('job',data.get('id'))==cmd['id'],data
        if data['type']=='result':
            live=[page for n,(page,_,_) in pages.items() if n>=100 and page.url==cmd["url"]]
            sent=await live[0].evaluate('sent') if live else []
            emit(data)
            assert sent==([] if scenario in ('existing','uncertain') else [cmd['body']]),(sent,data)
            if cmd['kind']=='post':
                assert data['url']==sim.parent and not data.get('receipt'),data
                return await delivery(worker,pages)
            if scenario!='existing':
                assert data['url']==sim.reply_url and data['receipt']==sim.parent,data
                assert await worker.evaluate("sim.eventlog.filter(row=>row[0]==='deliveryEvidence').length>=2")
            return
        if "--debug" in sys.argv:print("OBS",data["page"]["evidence"][:510],flush=True)
        emit(data)
        answer=read()
        await worker.evaluate('p=>sim.native(p)',answer)
    raise RuntimeError('No result')

if __name__=='__main__':
    assert sim.verify_route
    sim.retry_fixture=fixture
    with contextlib.redirect_stdout(sys.stderr):
        asyncio.run(sim.main(delivery))
