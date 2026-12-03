import random, math, sys, os
R=random.Random(7)
INK="#1e1e1e"; RED="#c0392b"; GREEN="#2f9e44"; GREY="#555"
FONT="Virgil, 'Comic Sans MS', 'Comic Neue', 'Segoe Print', cursive"
class S:
    def __init__(s,w,h,title,sub):
        s.w,s.h=w,h; s.o=[]
        s.text(w/2,58,title,40,bold=True); s.text(w/2,92,sub,18,color=GREY,italic=True)
    def j(s,a=2.2): return R.uniform(-a,a)
    def stroke(s,x1,y1,x2,y2,color=INK,wd=1.6,passes=2):
        for _ in range(passes):
            mx=(x1+x2)/2+s.j(3); my=(y1+y2)/2+s.j(3)
            s.o.append(f'<path d="M{x1+s.j():.1f},{y1+s.j():.1f} Q{mx:.1f},{my:.1f} {x2+s.j():.1f},{y2+s.j():.1f}" stroke="{color}" stroke-width="{wd}" fill="none" stroke-linecap="round"/>')
    def box(s,x,y,w,h,label=None,lines=0,dot=None,size=22,fill="#fff",sub=None,color=INK):
        s.o.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{fill}"/>')
        for a,b,c,d in [(x,y,x+w,y),(x+w,y,x+w,y+h),(x+w,y+h,x,y+h),(x,y+h,x,y)]: s.stroke(a,b,c,d,color)
        if label:
            ly=y+28 if lines else y+h/2+(-4 if sub else 7)
            s.text(x+w/2,ly,label,size,bold=True,color=color)
        if sub: s.text(x+w/2,(y+28 if lines else y+h/2)+ (22 if lines else 18),sub,14,color=GREY,italic=True)
        for i in range(lines):
            yy=y+48+i*14+(12 if sub else 0)
            if yy<y+h-8: s.stroke(x+16,yy,x+w-16,yy,"#888",1.1,1)
        if dot: s.o.append(f'<circle cx="{x+w-18}" cy="{y+16}" r="6" fill="{dot}"/>')
    def cyl(s,x,y,w,h,label,sub=None):
        e=12
        s.o.append(f'<path d="M{x},{y+e} A{w/2},{e} 0 0 0 {x+w},{y+e} L{x+w},{y+h-e} A{w/2},{e} 0 0 1 {x},{y+h-e} Z" fill="#fff"/>')
        for _ in range(2):
            a=s.j(1.5)
            s.o.append(f'<ellipse cx="{x+w/2+a}" cy="{y+e+a}" rx="{w/2}" ry="{e}" stroke="{INK}" stroke-width="1.6" fill="none"/>')
            s.o.append(f'<path d="M{x},{y+h-e} A{w/2},{e} 0 0 0 {x+w},{y+h-e}" stroke="{INK}" stroke-width="1.6" fill="none"/>')
        s.stroke(x,y+e,x,y+h-e); s.stroke(x+w,y+e,x+w,y+h-e)
        s.text(x+w/2,y+h/2+8,label,20,bold=True)
        if sub: s.text(x+w/2,y+h/2+28,sub,13,color=GREY,italic=True)
    def arrow(s,x1,y1,x2,y2,color=RED,num=None,label=None,dash=False,wd=1.7):
        s.stroke(x1,y1,x2,y2,color,wd)
        a=math.atan2(y2-y1,x2-x1)
        for d in (2.6,-2.6):
            s.stroke(x2,y2,x2-14*math.cos(a+d/6.5),y2-14*math.sin(a+d/6.5),color,wd,1)
        mx,my=(x1+x2)/2,(y1+y2)/2
        if num is not None:
            s.o.append(f'<circle cx="{mx}" cy="{my}" r="13" fill="#fff" stroke="{color}" stroke-width="1.6"/>')
            s.text(mx,my+6,str(num),16,bold=True,color=color)
            my-=24
        if label: s.text(mx,my-8,label,15,color=color,italic=True)
    def text(s,x,y,t,size=16,bold=False,color=INK,italic=False,anchor="middle"):
        t=t.replace("&","&amp;").replace("<","&lt;").replace(">","&gt;")
        bw=' font-weight="700"' if bold else ""
        it=' font-style="italic"' if italic else ""
        s.o.append(f'<text x="{x}" y="{y}" font-family="{FONT}" font-size="{size}" fill="{color}" text-anchor="{anchor}"{bw}{it}>{t}</text>')
    def note(s,x,y,t,size=16): s.text(x,y,t,size,color=GREY,italic=True,anchor="start")
    def save(s,path):
        open(path,"w").write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {s.w} {s.h}" width="{s.w}" height="{s.h}"><rect width="100%" height="100%" fill="#fff"/>'+"".join(s.o)+"</svg>")
