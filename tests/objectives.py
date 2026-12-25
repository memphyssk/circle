"""Exercise weekly review and planning with a disposable simulated workspace."""
import json
import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]

def main():
    with tempfile.TemporaryDirectory() as work, sync_playwright() as pw:
        binary = Path(work) / "circle"
        subprocess.run(["go", "build", "-buildvcs=false", "-o", str(binary), "./cmd/circle"], cwd=base, check=True)
        proc = subprocess.Popen([str(binary)], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                text=True, env=dict(os.environ, CIRCLE_HOME=work))
        def call(data):
            proc.stdin.write(json.dumps(data) + "\n")
            proc.stdin.flush()
            while True:
                row = json.loads(proc.stdout.readline())
                if "event" not in row:
                    return row
        try:
            browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
                       else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
            page = browser.new_page(viewport={"width":940, "height":610})
            errors = []
            page.on("pageerror", lambda err: errors.append(str(err)))
            page.route("http**/*", lambda route: route.abort())
            page.expose_function("runEngine", call)
            page.add_init_script("""
              let request=0;
              window.circle={call:async(method,params={})=>{
                const x=await runEngine({method,params,id:String(++request)});
                if(x.error)throw new Error(x.error);
                return x.result
              },openExternal:()=>false,getLoginEnabled:()=>false};
            """)
            page.set_default_timeout(5500)
            page.goto((base / "web/index.html").as_uri())
            page.wait_for_function("s?.Live===true")
            page.evaluate("act('workspace')")
            page.wait_for_function("!s.Live && s.Mission?.Ready")
            page.evaluate("go('today')")
            page.locator('[data-a="dayTools"]').click()
            page.locator(".obj-brief button").click()
            page.locator(".obj-report").wait_for()
            assert page.locator(".obj-metrics strong").count() >= 4
            controls = page.locator(".obj-controls")
            controls.locator("select").first.select_option("expansion")
            page.wait_for_function("s.Mission.Objectives.Lead==='expansion'")
            controls.locator("select").last.select_option("trade")
            page.wait_for_function("s.Mission.Objectives.Series==='trade'")
            page.get_by_text("absurd invoice", exact=False).first.wait_for()
            controls.locator("input").uncheck()
            page.wait_for_function("!s.Mission.Objectives.Adaptive")
            assert page.locator(".obj-report").is_visible()
            def check():
                assert page.evaluate("document.body.scrollWidth<=innerWidth && document.getElementById('view').scrollWidth<=document.getElementById('view').clientWidth+2")
            check()
            if os.getenv("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS"))/"objective-review.png"))
            page.evaluate("go('today')")
            strip = page.locator(".obj-brief")
            assert "Expansion" in strip.inner_text()
            assert strip.bounding_box()["height"]<=45
            check()
            if os.getenv("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS"))/"objective-today.png"))
            assert not errors, errors
            print("Weekly review, priority, creative series, learning controls and compact review passed")
            browser.close()
        finally:
            proc.stdin.close()
            proc.wait(timeout=6)

if __name__ == "__main__":
    main()
