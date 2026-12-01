"""Отрисовка диаграмм из docs/diagrams/src в PNG (Mermaid в браузере через Playwright).

Запуск: python docs/diagrams/render.py
Нужны: pip install playwright, установленный Chrome, доступ к cdn.jsdelivr.net.
"""
from pathlib import Path

from playwright.sync_api import sync_playwright

HERE = Path(__file__).resolve().parent
SRC, OUT = HERE / "src", HERE

PAGE = """<!doctype html><html><head><meta charset="utf-8">
<script src="https://cdn.jsdelivr.net/npm/mermaid@11.4.1/dist/mermaid.min.js"></script>
<style>body{margin:0;background:#fff} #diagram{display:inline-block;padding:16px}</style></head>
<body><div id="diagram"><pre class="mermaid">%s</pre></div>
<script>
mermaid.initialize({startOnLoad:false, theme:'neutral', securityLevel:'loose',
  themeVariables:{fontFamily:'Arial', fontSize:'15px'},
  flowchart:{htmlLabels:true, curve:'basis', useMaxWidth:false},
  sequence:{mirrorActors:false, useMaxWidth:false}, class:{useMaxWidth:false},
  er:{useMaxWidth:false}, state:{useMaxWidth:false}});
mermaid.run().then(()=>document.body.dataset.done='1');
</script></body></html>"""


def main():
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome")
        page = browser.new_page(device_scale_factor=2, viewport={"width": 1800, "height": 1200})
        for f in sorted(SRC.iterdir()):
            if f.suffix == ".mmd":
                text = f.read_text(encoding="utf-8").replace("&", "&amp;").replace("<", "&lt;")
                page.set_content(PAGE % text)
                page.wait_for_selector("body[data-done='1']", timeout=30000)
            elif f.suffix == ".html":
                page.goto(f.as_uri())
            else:
                continue
            out = OUT / (f.stem + ".png")
            page.locator("#diagram").screenshot(path=str(out))
            print("ok", out.name)
        browser.close()


if __name__ == "__main__":
    main()
