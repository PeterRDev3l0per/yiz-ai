#!/usr/bin/env python3
# rename.py <repo>: turns gentle-ai into yiz-ai. Repeatable. Keeps what must still name the original.
import os,re,subprocess,sys
R=sys.argv[1]; os.chdir(R)
OLDMOD='github.com/gentleman-programming/gentle-ai/v5'; NEWMOD='github.com/PeterRDev3l0per/yiz-ai'
KEEP_FILES=re.compile(r'^(LICENSE|TRADEMARKS\.md|CONTRIBUTORS\.md|go\.sum|odd/|docs/design/|\.git)|/legacyassets/.*(digest|testdata)|/testdata/.*(legacy|released|v[0-9])|\.(png|jpg|gif|zip|ico|svg)$')
# spans that keep the original name
KEEP=re.compile(r'(https?://)?(www\.)?(github\.com|raw\.githubusercontent\.com|api\.github\.com/repos)/[Gg]entleman-[Pp]rogramming/gentle-(ai|pi|shell)(?!/v5)[^\s"\'`)>]*|[Gg]entleman-[Pp]rogramming/gentle-ai#\d+|gentle-ai#\d+|KEEP-ORIGINAL:[^\n]*')
RULES=[(OLDMOD,NEWMOD),('gentle-orchestrator','yiz-orchestrator'),('cmd/gentle-ai','cmd/yiz-ai'),('GENTLE_AI','YIZ_AI'),('GentleAI','YizAI'),('gentleAI','yizAI'),('gentleai','yizai'),('gentle_ai','yiz_ai'),('Gentle AI','yiz-ai'),('Gentle-AI','yiz-ai'),('gentle-ai','yiz-ai'),('Gentle Ai','yiz-ai'),('gentle ai','yiz-ai')]
def sub(t):
    t=t.replace(OLDMOD,NEWMOD); out=[];p=0
    for m in KEEP.finditer(t):
        out.append(rules(t[p:m.start()])); out.append(m[0]); p=m.end()
    out.append(rules(t[p:])); return ''.join(out)
def rules(s):
    for a,b in RULES: s=s.replace(a,b)
    return s
files=subprocess.run(['git','ls-files'],capture_output=True,text=True).stdout.split('\n')
n=0
for f in files:
    if not f or not os.path.isfile(f) or os.path.islink(f) or KEEP_FILES.search(f): continue
    b=open(f,'rb').read()
    if b'\0' in b[:4000]: continue
    try: t=b.decode()
    except UnicodeDecodeError: continue
    u=sub(t)
    if u!=t: open(f,'w').write(u); n+=1
mv=0
for f in sorted(files,key=len,reverse=True):
    if not f or not os.path.exists(f) or KEEP_FILES.search(f): continue
    g=rules(f)
    if g!=f:
        os.makedirs(os.path.dirname(g) or '.',exist_ok=True); subprocess.run(['git','mv',f,g],check=True); mv+=1
print('archivos cambiados',n,'renombrados',mv)
