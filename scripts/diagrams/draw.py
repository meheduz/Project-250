import sys; sys.path.insert(0,'.')
from sk import *
out=sys.argv[1]

# 1 system architecture
s=S(1400,820,"CampusFlow architecture","how the pieces fit together")
s.box(40,330,150,90,"Browser",sub="students, staff")
s.box(40,560,150,110,"Campus",sub="SIS, IdP, calendars",size=20)
s.box(270,330,170,90,"Caddy",sub="TLS · limits",dot=GREEN)
s.note(250,150,"public edge  |  internal network →")
s.stroke(460,140,460,760,"#aaa",1.2,1)
s.box(530,300,230,150,"Next.js web",lines=4,sub="pages + BFF proxy",dot=GREEN)
s.box(850,300,230,150,"Go API",lines=4,sub="auth · RBAC · modules",dot=GREEN)
s.box(850,560,230,120,"Scheduler worker",lines=3,sub="constraint solver",dot=GREEN,size=20)
s.cyl(1170,320,190,130,"PostgreSQL","data + job queue")
s.box(1170,160,190,80,"migrate",sub="runs once",size=20)
s.box(1170,580,190,80,"backup",sub="daily pg_dump",size=20)
s.arrow(190,375,270,375,num=1,label="HTTPS")
s.arrow(440,375,530,375,num=2)
s.arrow(760,375,850,375,num=3,label="Bearer token")
s.arrow(1080,375,1170,385,num=4,label="campus_api")
s.arrow(1080,620,1180,450,num=5,label="claim jobs")
s.arrow(1265,240,1265,322,INK)
s.arrow(1265,580,1265,452,INK)
s.arrow(190,615,530,430,GREY,label="OIDC · .ics · CSV")
s.note(60,760,"one database is the source of truth — no broker, no cache to run.")
s.stroke(60,772,560,774,RED,1.4,2)
s.save(f"{out}/architecture.svg")

# 2 request flow
s=S(1400,800,"Request flow","sign in once, the token never reaches the page")
X=[120,420,720,1020,1300]; N=["Browser","Caddy","Next.js","Go API","PostgreSQL"]
for x,n in zip(X,N): s.box(x-90,130,180,60,n,size=20); s.stroke(x,190,x,780,"#bbb",1.1,1)
steps=[(0,2,"POST /api/session"),(2,3,"POST /auth/login"),(3,4,"lockout + bcrypt"),(3,2,"signed JWT"),(2,0,"httpOnly cookie"),
       (0,2,"GET /api/v1/rooms"),(2,3,"allowlist · CSRF · Bearer"),(3,4,"revoked? active? version?"),(3,0,"JSON, no-store")]
y=250
for i,(a,b,l) in enumerate(steps,1):
    s.arrow(X[a]+(8 if b>a else -8),y,X[b]+(-8 if b>a else 8),y,RED if b>a else INK,num=i,label=l); y+=58
s.save(f"{out}/request-flow.svg")

# 3 timetable flow
s=S(1400,640,"Timetable generation","from request to published timetable")
st=[("Request","admin / HoD"),("Queued","schedule_jobs"),("Solving","worker, time limit"),("Completed","or failed + reason"),("Draft","copy of sessions"),("Approved","second reviewer"),("Published","old one archived")]
x=40
for i,(a,b) in enumerate(st):
    s.box(x,200,165,100,a,sub=b,size=20,dot=GREEN if a=="Published" else None)
    if i<len(st)-1: s.arrow(x+165,250,x+195,250,num=None)
    x+=195
s.text(330,180,"202 Accepted",15,RED,italic=True)
s.text(530,330,"FOR UPDATE SKIP LOCKED",15,RED,italic=True)
s.box(60,400,620,170); s.text(370,435,"Hard rules — never broken",19,bold=True)
for i,t in enumerate(["no room, teacher or section double-booked","sessions of one offering on different days","room big enough, lab when needed","teacher only when available"]): s.note(85,470+i*24,"✓ "+t,15)
s.box(720,400,620,170); s.text(1030,435,"Soft rules — lower the score",19,bold=True)
for i,t in enumerate(["more than 3 classes in a day","back-to-back classes for a teacher","outside preferred days / hours"]): s.note(745,470+i*24,"• "+t,15)
s.note(40,610,"two reviewers at once? the second gets 409. one published timetable per term.")
s.save(f"{out}/timetable-flow.svg")

# 4 data model
s=S(1400,760,"Data model","the main tables and how they connect")
B={}
def e(k,x,y,w=170): s.box(x,y,w,64,k,size=18); B[k]=(x,y,w)
def c(a,b,l):
    ax,ay,aw=B[a]; bx,by,bw=B[b]
    cx1,cy1,cx2,cy2=ax+aw/2,ay+32,bx+bw/2,by+32
    def clip(cx,cy,w,dx,dy):
        tx=(w/2+6)/abs(dx) if dx else 1e9; ty=(32+6)/abs(dy) if dy else 1e9
        t=min(tx,ty); return cx+dx*t,cy+dy*t
    dx,dy=cx2-cx1,cy2-cy1
    x1,y1=clip(cx1,cy1,aw,dx,dy); x2,y2=clip(cx2,cy2,bw,-dx,-dy)
    s.arrow(x1,y1,x2,y2,GREY,label=l,wd=1.3)
e("School",60,140);e("Department",60,280);e("Program",60,420);e("Course",60,580)
e("Section",320,580);e("Student",320,300)
e("Term",620,140);e("Offering",620,420);e("Schedule job",880,140);e("Timetable",880,300)
e("User",620,600);e("Availability",880,600);e("Exam",340,140)
e("Room",1160,420);e("Reservation",1160,600);e("Equipment",880,450)
c("School","Department","has");c("Department","Program","offers");c("Program","Course","includes")
c("Section","Student","enrols");c("Term","Offering","schedules");c("Course","Offering","")
c("Section","Offering","attends");c("User","Offering","teaches");c("User","Availability","declares")
c("Term","Schedule job","generates");c("Schedule job","Timetable","draft");c("Term","Exam","holds")
c("Room","Reservation","booked")
s.text(420,560,"taught as",15,color=GREY,italic=True)
s.note(60,730,"overlapping room bookings are rejected by the database itself (exclusion constraint).")
s.save(f"{out}/data-model.svg")

# 5 deployment
s=S(1400,700,"Deployment","one server, one docker compose")
s.box(40,300,160,90,"Internet",size=20)
s.box(260,120,1100,540,None,color="#888"); s.note(280,150,"docker compose host")
s.box(300,300,160,90,"caddy",sub=":80 / :443",dot=GREEN)
s.box(520,200,800,420,None,color="#aaa"); s.note(540,230,"internal network 172.28.0.0/16")
s.box(560,300,180,90,"web",sub="172.28.0.10",dot=GREEN)
s.box(800,300,180,90,"api",sub=":8080",dot=GREEN)
s.box(800,470,180,90,"worker × N",dot=GREEN,size=20)
s.cyl(1060,300,200,120,"postgres","volume")

s.box(1060,480,200,80,"backup",sub="14 days kept",size=20)
s.arrow(200,345,300,345,num=1); s.arrow(460,345,560,345,num=2); s.arrow(740,345,800,345,num=3); s.arrow(980,345,1060,355,num=4)
s.arrow(980,515,1080,415,INK); s.arrow(1160,480,1160,420,INK)
s.note(40,690,"only caddy is published — everything else is unreachable from outside.")
s.save(f"{out}/deployment.svg")
