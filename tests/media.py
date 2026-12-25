"""Offline visual format checks. Chromium is the only required browser."""
import base64
import json
import os
import re
import shutil
import struct
import subprocess
import tempfile
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
CHART = dict(Format="chart", Title="The feed, counted", Caption="A spreadsheet to settle it.",
             Chart=[dict(Label="AI & machine learning", Value=3),
                    dict(Label="Code review & testing", Value=2),
                    dict(Label="Developer communities", Value=1)],
             Unit="authors", Source="Observed public posts · 28 days")
MEME = dict(Format="meme", Title="Peer reviewed.", Caption="By the same bot.")
DECK = dict(Format="carousel", Title="The second test",
            Slides=[dict(Title="What the build missed",
                         Body="A green build is a confident little thing."),
                    dict(Title="One broken feature",
                         Body="Which test would notice if that feature broke tomorrow?"),
                    dict(Title="Your turn", Body="What would you try to break first?")])
VIDEO = dict(DECK, Format="video", Slides=DECK["Slides"][:2])


def check_png(data):
    assert data.startswith(b"\x89PNG\r\n\x1a\n") and len(data) > 10000
    assert struct.unpack(">II", data[16:24]) == (1024, 1024)


def check_pdf(data):
    assert data.startswith(b"%PDF-1.4") and data.endswith(b"%%EOF\n")
    assert data.count(b"/Type /Page ") == len(DECK["Slides"])
    start = int(re.search(rb"startxref\n(\d+)", data).group(1))
    assert data[start:].startswith(b"xref\n")
    for idx, offset in enumerate(re.findall(rb"(\d{10}) 00000 n", data[start:]), 1):
        assert data[int(offset):].startswith(f"{idx} 0 obj".encode())


def check_video(name, data):
    if name.endswith(".mp4"):
        assert data[4:8] == b"ftyp"
    else:
        assert name.endswith(".webm") and data.startswith(b"\x1aE\xdf\xa3")
    assert 1024 < len(data) <= 12 * 1024**2
    if shutil.which("ffprobe"):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / name
            path.write_bytes(data)
            probe = json.loads(subprocess.check_output(
                ["ffprobe", "-loglevel", "error", "-select_streams", "v:0",
                 "-show_entries", "stream=codec_name,width,height:packet=pts_time",
                 "-of", "json", str(path)]))
            stream = probe["streams"][0]
            assert stream["width"] == stream["height"] == 1024
            assert len(probe["packets"]) > 50
            assert max(float(p["pts_time"]) for p in probe["packets"]) >= 7.8
            print(stream["codec_name"], len(probe["packets"]), "video frames", len(data), "bytes")


def main():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"),
                                      headless=True, args=["--disable-gpu"])
        page = browser.new_page(viewport={"width": 1200, "height": 820})
        page.set_default_timeout(18000)
        errors = []
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.on("request", lambda r: errors.append(r.url))
        page.route("**/*", lambda route: route.abort())
        page.set_content('<div id="test" style="width:420px"></div>')
        page.add_style_tag(path=str(ROOT / "web" / "style.css"))
        page.add_style_tag(path=str(ROOT / "web" / "media.css"))
        page.add_script_tag(path=str(ROOT / "web" / "media.js"))
        page.evaluate("""() => {
            window.files=[];
            window.circle={saveMedia:async (name,data)=>{files.push({name,data});return true}};
            window.show=m=>{
                const host=document.getElementById("test");host.replaceChildren();
                window.renderMedia(host,m);
            };
        }""")

        def display(item):
            page.evaluate("m=>show(m)", item)
            expect(page.locator("canvas")).to_be_visible()
            if os.getenv("SNAPS"):
                path = Path(os.getenv("SNAPS")) / ("circle-" + item["Format"] + ".png")
                page.locator("#test").screenshot(path=str(path))

        def export(title):
            page.get_by_role("button", name=title, exact=True).click()
            expect(page.locator(".cm-status")).to_contain_text("Saved", timeout=20000)
            saved = page.evaluate("files.pop()")
            return saved["name"], base64.b64decode(saved["data"], validate=True)

        for item in (CHART, MEME):
            display(item)
            _, data = export("Save PNG")
            check_png(data)
            png = page.evaluate("m=>mediaPNG(m)", item)
            assert base64.b64decode(png.split(",")[1]) == data
            upload = page.evaluate("m=>mediaForChrome(m,'x')", item)
            assert upload["Kind"] == "image"
            assert base64.b64decode(upload["Assets"][0]["Base64"]) == data
            if item is CHART:
                for point in CHART["Chart"]:
                    assert point["Label"] in upload["Assets"][0]["Alt"]

        display(DECK)
        page.get_by_role("button", name="Next", exact=True).click()
        expect(page.locator(".cm-page")).to_have_text("2 / 3")
        name, slide = export("Save slide PNG")
        assert name.endswith("-02.png")
        check_png(slide)
        _, pdf = export("Save PDF")
        check_pdf(pdf)
        document = page.evaluate("m=>mediaForChrome(m,'')", DECK)
        assert document["Kind"] == "document"
        assert base64.b64decode(document["Assets"][0]["Base64"]) == pdf
        gallery = page.evaluate("m=>mediaForChrome(m,'x')", DECK)
        assert gallery["Kind"] == "gallery" and len(gallery["Assets"]) == 3
        assert base64.b64decode(gallery["Assets"][1]["Base64"]) == slide
        assert len({v["Base64"] for v in gallery["Assets"]}) == 3
        for invalid in (dict(DECK, Slides=DECK["Slides"]*2), dict(CHART, Chart=[]),
                        dict(CHART, Chart=[{"Label": "missing"}]),
                        dict(CHART, Chart=[{"Label": "zero", "Value": 0}])):
            assert page.evaluate("m=>mediaForChrome(m,'x').then(()=>false,()=>true)", invalid)

        display(VIDEO)
        page.get_by_role("button", name="Play", exact=True).click()
        page.wait_for_function("document.querySelector('input[type=range]').valueAsNumber > .15")
        page.get_by_role("button", name="Pause", exact=True).click()
        name, video = export(re.compile("^Save (MP4|WebM)$"))
        check_video(name, video)
        assert not errors, errors
        print("Local previews, manual binary saves and gallery/document/image packaging passed.")
        browser.close()


if __name__ == "__main__":
    main()
