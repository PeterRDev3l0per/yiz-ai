#!/usr/bin/env python3
# tuishot.py BIN OUTDIR COLSxROWS name:keys[,keys] ... : runs a TUI on a private pty and isolated HOME; writes HTML and text per shot
import sys,time,os,re,html,tempfile,json,pty,fcntl,termios,struct,select,signal,unicodedata
BIN,OUT,SZ=sys.argv[1:4]; W,H=map(int,SZ.split('x')); os.makedirs(OUT,exist_ok=True)
home=os.environ.get('TUIHOME') or tempfile.mkdtemp(dir='/home/engineer1ck/.claude/jobs/7b66a715/tmp/iso/home')
env=dict(HOME=home,PATH=os.environ.get('TUIPATH','/usr/bin:/bin'),LANG='C.UTF-8',TERM='xterm-256color',COLORTERM='truecolor',DO_NOT_TRACK='1',TMPDIR=home,YIZ_AI_NO_SELF_UPDATE='1',GENTLE_AI_NO_SELF_UPDATE='1',**{k[4:]:v for k,v in os.environ.items() if k.startswith('TUI_')})
KEY=dict(Up='\x1b[A',Down='\x1b[B',Enter='\r',Esc='\x1b',Space=' ',Tab='\t')
class V:
    def __init__(s): s.g=[[(' ','')]*W for _ in range(H)]; s.x=s.y=0; s.st={}; s.buf=''
    def css(s):
        f,b=s.st.get('f'),s.st.get('b')
        if s.st.get('r'): f,b=(b or '#05080e'),(f or '#dbe8f5')
        return ';'.join(x for x in[f'color:{f}' if f else '',f'background:{b}' if b else '','font-weight:700' if s.st.get('B') else '','opacity:.6' if s.st.get('d') else ''] if x)
    def nl(s):
        if s.y==H-1: s.g.pop(0); s.g.append([(' ','')]*W)
        else: s.y+=1
    def feed(s,t):
        s.buf+=t
        while s.buf:
            b=s.buf
            if b[0]=='\x1b':
                m=re.match(r'\x1b\[([?>=!]?)([0-9;:]*)([ -/]*)([@-~])',b) or re.match(r'\x1b[\]P_^].*?(?:\x07|\x1b\\)',b,re.S) or re.match(r'\x1b[()#][0-9A-Za-z]',b) or re.match(r'\x1b[=>78MDEHc]',b)
                if not m:
                    if len(b)<4000: return
                    s.buf=b[1:]; continue
                s.buf=b[m.end():]
                if m.lastindex==4: s.csi(m[1],m[2],m[4])
                continue
            c=b[0]; s.buf=b[1:]
            if c=='\r': s.x=0
            elif c=='\n': s.nl()
            elif c=='\b': s.x=max(0,s.x-1)
            elif c=='\t': s.x=min(W-1,(s.x//8+1)*8)
            elif c>=' ':
                w=2 if unicodedata.east_asian_width(c) in 'WF' else 1
                if s.x+w>W: s.x=0; s.nl()
                s.g[s.y][s.x]=(c,s.css())
                if w==2: s.g[s.y][s.x+1]=('',s.css())
                s.x+=w
    def csi(s,p,a,f):
        n=[int(v or 0) for v in a.replace(':',';').split(';')] if a else [0]; k=n[0] or 1
        if p: 
            if f=='h' and n[0]==1049: s.g=[[(' ','')]*W for _ in range(H)]; s.x=s.y=0
            return
        if f=='A': s.y=max(0,s.y-k)
        elif f=='B': s.y=min(H-1,s.y+k)
        elif f=='C': s.x=min(W-1,s.x+k)
        elif f=='D': s.x=max(0,s.x-k)
        elif f=='G': s.x=min(W-1,k-1)
        elif f in'Hf': s.y=min(H-1,(n[0] or 1)-1); s.x=min(W-1,((n+[0])[1] or 1)-1)
        elif f=='K':
            r=range(s.x,W) if n[0]==0 else range(0,s.x+1) if n[0]==1 else range(W)
            for i in r: s.g[s.y][i]=(' ','')
        elif f=='J':
            if n[0]==0:
                for i in range(s.x,W): s.g[s.y][i]=(' ','')
                for j in range(s.y+1,H): s.g[j]=[(' ','')]*W
            elif n[0]>=2: s.g=[[(' ','')]*W for _ in range(H)]
        elif f=='m': s.sgr(n)
    def sgr(s,c):
        P=['#1b2230','#e06c75','#98c379','#e5c07b','#61afef','#c678dd','#56b6c2','#dbe8f5']*2; i=0; st=s.st
        def x(n):
            if n<16: return P[n]
            if n>231: v=8+(n-232)*10; return '#%02x%02x%02x'%(v,v,v)
            n-=16; q=[0,95,135,175,215,255]; return '#%02x%02x%02x'%(q[n//36],q[n//6%6],q[n%6])
        while i<len(c):
            v=c[i]
            if v==0: st.clear()
            elif v==1: st['B']=1
            elif v==2: st['d']=1
            elif v==7: st['r']=1
            elif v==22: st.pop('B',0);st.pop('d',0)
            elif v==27: st.pop('r',0)
            elif v in(38,48):
                k='f' if v==38 else 'b'
                if c[i+1]==2: st[k]='#%02x%02x%02x'%tuple(c[i+2:i+5]); i+=4
                else: st[k]=x(c[i+2]); i+=2
            elif 30<=v<=37: st['f']=P[v-30]
            elif 40<=v<=47: st['b']=P[v-40]
            elif 90<=v<=97: st['f']=P[v-90]
            elif v==39: st.pop('f',0)
            elif v==49: st.pop('b',0)
            i+=1
    def html(s): return '\n'.join(''.join(f'<span style="{c}">{html.escape(t)}</span>' if c else html.escape(t) for t,c in r) for r in s.g)
    def text(s): return '\n'.join(''.join(t for t,_ in r).rstrip() for r in s.g)
pid,fd=pty.fork()
if pid==0:
    os.chdir(home); os.execve(BIN,[BIN]+os.environ.get('TUIARGS','').split(),env)
fcntl.ioctl(fd,termios.TIOCSWINSZ,struct.pack('HHHH',H,W,0,0)); os.kill(pid,signal.SIGWINCH)
v=V(); import codecs; dec=codecs.getincrementaldecoder('utf-8')('replace')
def run(t):
    e=time.time()+t
    while time.time()<e:
        if select.select([fd],[],[],max(0,e-time.time()))[0]:
            try: d=os.read(fd,65536)
            except OSError: return
            q=dec.decode(d)
            if '\x1b]11;?' in q: os.write(fd,b'\x1b]11;rgb:0505/0808/0e0e\x07')
            if '\x1b[6n' in q: os.write(fd,b'\x1b[1;1R')
            v.feed(q)
run(2.2); res={}
for a in sys.argv[4:]:
    n,_,k=a.partition(':')
    for q in filter(None,k.split(',')):
        m=re.fullmatch(r'(\w+)\*(\d+)',q); r=int(m[2]) if m else 1; q=m[1] if m else q
        for _ in range(r): os.write(fd,KEY.get(q,q).encode()); run(.12)
    run(.7); res[n]=v.html(); open(f'{OUT}/{n}.txt','w').write(v.text())
os.kill(pid,signal.SIGKILL)
json.dump(dict(w=W,h=H,shots=res),open(OUT+'/shots.json','w')); print(home,list(res))
