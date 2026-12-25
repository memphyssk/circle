"""Called by TestHostedAdjustment. Only synthetic data can enter this test."""
import json
import os
from pathlib import Path
import sys
from playwright.sync_api import sync_playwright

root=Path(__file__).resolve().parents[1]
calls=[]
def request(msg):
    method=msg.get('method')
    if method not in ('state','image','rewriteOnMac','edit'):
        raise AssertionError(method)
    calls.append(method)
    if method=='rewriteOnMac':
        params=msg['params']
        assert params['Network']=='x' and params['Kind']=='post'
        assert 'benchmarks' in params['Samples'] and 'LinkedIn' not in params['Samples']
        assert set(params)=={'Live','Text','Samples','Feedback','Network','Kind'}
    ident=str(len(calls))
    print(json.dumps(dict(id=ident,method=method,params=msg['params'])),flush=True)
    while True:
        line=sys.stdin.readline()
        assert line,'desktop stopped'
        packet=json.loads(line)
        if packet.get('id')==ident:
            assert not packet.get('error'),packet['error']
            return packet['result']

with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'),headless=True)
    p=browser.new_page(viewport={'width':1120,'height':810})
    errors=[]
    p.on('pageerror',lambda e: errors.append(str(e)))
    p.route('http**/*',lambda route:route.abort())
    p.expose_function('requestFromDesktop',request)
    p.add_init_script('window.webkit={messageHandlers:{circle:{postMessage:requestFromDesktop}}};'+(root/'Mac/Bridge.js').read_text())
    p.set_default_timeout(12000)
    p.goto((root/'web/index.html').as_uri())
    p.locator('.foot[data-revision="1"] [data-a=edit]').click()
    p.locator('#feedback').fill('Lead with a concrete question and cut the final sentence.')
    p.locator('[data-a=macPreview]').click()
    p.wait_for_function('document.querySelector(".mac-wording") || document.querySelector("#modal .error")?.textContent',timeout=52000)
    assert not p.locator('#modal .error').inner_text(),p.locator('#modal .error').inner_text()
    before,after=p.locator('.mac-wording p').all_text_contents()
    assert before!=after and 'edit' not in calls
    assert p.evaluate('current().Body')==before
    if os.getenv('CIRCLE_TEST_SCREEN'):
        p.screenshot(path=os.environ['CIRCLE_TEST_SCREEN'])
    p.locator('[data-a=macKeep]').click()
    p.locator('.foot[data-revision="2"] [data-a=approve]').wait_for()
    assert p.evaluate('current().Body')==after and p.evaluate('current().Status')=='review'
    assert calls.count('edit')==1 and calls.count('rewriteOnMac')==1
    assert not errors,errors
    print('PASS preview, one real on-device rewrite, one save, no approval',file=sys.stderr)
    browser.close()
