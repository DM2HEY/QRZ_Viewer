from playwright.sync_api import sync_playwright
s=open("qrzviewer.svg").read()
with sync_playwright() as p:
    b=p.chromium.launch(executable_path="/usr/bin/google-chrome",args=["--no-sandbox"]); pg=b.new_page()
    pg.set_viewport_size({"width":1024,"height":1024}); pg.set_content('<style>body{margin:0}svg{display:block;width:1024px;height:1024px}</style>'+s); pg.screenshot(path="qrzviewer-1024.png",omit_background=True)
    u=lambda n:f'<div style="width:{n}px;height:{n}px">'+s.replace('<svg ',f'<svg width="{n}" height="{n}" ')+'</div>'
    pg.set_viewport_size({"width":1000,"height":600}); pg.set_content('<body style="margin:0;background:#eef1f5;font:14px sans-serif;display:flex;gap:32px;align-items:center;padding:40px">'+u(480)+''.join(u(n) for n in (128,64,48,32))+'</body>'); pg.screenshot(path="Logo-Vorschau.png"); b.close()
