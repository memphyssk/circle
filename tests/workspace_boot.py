"""Simulate WebKit startup ordering and failures using an empty, local helper."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright


def check(view,assets,snapshot):
    def open_mode(mode):
        page=view.new_page()
        page.route("https://**",lambda route:route.abort())
        page.set_default_timeout(12000)
        page.add_init_script('window.bootMode='+json.dumps(mode)+';window.firstState='+json.dumps(snapshot)+';'+"""
        window.__circleNativeStart=true;
        window.messages=[];
        window.webkit={messageHandlers:{circle:{
          postMessage:async v=>{
            messages.push(v.op);
            if(v.op==='initial'){
              if(bootMode==='reject')throw new Error('test failure');
              if(bootMode==='pending')return new Promise(()=>{});
              return firstState;
            }
            if(v.op==='opened')return true;
            throw new Error('No other requests expected during startup');
          }
        }}};
        """+(assets/'Bridge.js').read_text())
        page.goto((assets/'web/index.html').as_uri())
        return page

    p=open_mode('push')
    p.evaluate("()=>{for(let i=0;i<2;++i)dispatchEvent(new CustomEvent('circle-event',{detail:{event:'changed'}}))}")
    assert p.evaluate("circleStart(firstState)")=='ready'
    p.wait_for_selector('.start')
    p.wait_for_timeout(1750)
    assert p.evaluate('messages')==[]
    assert p.evaluate("circleStart('bad snapshot')")=='ready'
    assert p.locator('.start').count()==1
    p.close()

    p=open_mode('cached')
    p.wait_for_selector('.start')
    assert p.evaluate('messages')==['initial','opened']
    p.close()
    for failure in ('reject','pending'):
        p=open_mode(failure)
        p.wait_for_selector('#retryOpening')
        if failure=='reject':
            # Make sure the error persists past the previous transient toast.
            p.wait_for_timeout(4650)
        assert p.is_visible('#retryOpening')
        assert p.evaluate('messages')==['initial']
        p.evaluate("window.bootMode='cached'")
        p.click('#retryOpening')
        p.wait_for_selector('.start')
        assert p.evaluate('messages')==['initial','initial','opened']
        assert p.evaluate('s.Live && !s.Cards.length')
        p.close()
    print('PASS — native push, coalescing, cached recovery, rejection and timeout. No action calls.')


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument('app',type=Path)
    parser.add_argument('--helper',type=Path)
    parser.add_argument('--engine',choices=['webkit','chromium'],default='webkit')
    args=parser.parse_args()
    contents=args.app.resolve()/'Contents'
    helper=(args.helper or contents/'Helpers/circle').resolve()
    with tempfile.TemporaryDirectory() as home:
        proc=subprocess.run([helper],input='{"id":"probe","method":"state","params":{}}\n',
            env=dict(os.environ,CIRCLE_HOME=home,HOME=home),capture_output=True,check=True,text=True,timeout=12)
        response=next(item for item in map(json.loads,proc.stdout.splitlines()) if item.get('id')=='probe')
        assert response['result']['Live']
        snapshot=json.dumps(response['result'],ensure_ascii=False)
        with sync_playwright() as pw:
            if args.engine=='chromium':
                browser=pw.chromium.launch(headless=True,executable_path=os.environ.get('CHROMIUM_PATH'))
            else:
                browser=pw.webkit.launch(headless=True)
            try:
                check(browser,contents/'Resources',snapshot)
            finally:
                browser.close()
