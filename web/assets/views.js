import { icon } from './icons.js';

export const roles = {admin:'Admin', hod:'Head of Department', teacher:'Teacher', student:'Student'};
export const pages = {
  dashboard:['Dashboard','dashboard'], users:['User directory','users'], notices:['Notice board','notice'],
  attendance:['Attendance','attendance'], courses:['Courses & routine','book'], results:['Exam results','results'],
  registration:['Course registration','registration'], mail:['Personal mail','mail'], profile:['My profile','user'],
};
export const categories = ['Academic','Exams','Registration','Attendance','General'];
export const days = ['Sunday','Monday','Tuesday','Wednesday','Thursday','Friday','Saturday'];
export const states = ['Present','Absent','Late','Excused'];

export const esc = (text) => String(text ?? '').replace(/[&<>"']/g, (c) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
export const dateLabel = (date, full = false) => new Intl.DateTimeFormat('en-GB', full
  ? {weekday:'long', day:'numeric', month:'long', year:'numeric', timeZone:'Asia/Dhaka'}
  : {day:'numeric', month:'short', year:'numeric', timeZone:'Asia/Dhaka'}).format(new Date(date));
export const initials = (name) => name.trim().split(/\s+/).slice(0,2).map((n) => n[0]?.toUpperCase()).join('');
export const canManage = ({user}) => ['admin','hod'].includes(user.role);
export const canWriteMarks = (d,c) => c && (canManage(d) || (d.user.role === 'teacher' && c.teacherId === d.user.id));
export const canWriteAttendance = (d,c) => c && d.user.role !== 'student';
export const canMail = ({user}) => ['teacher','student'].includes(user.role);
export const allowed = (d, page) => Object.hasOwn(pages,page) && (!['users','registration'].includes(page) || canManage(d)) && (page !== 'mail' || canMail(d));
export const path = (name) => '/' + name;
export const label = (items,id,fallback='—') => items.find((i)=>i.id===id)?.name || fallback;
export const batchLabel = (d,id) => label(d.batches,id);
export const personLabel = (d,id) => label(d.people,id,'Unassigned');
export const avatar = (name, extra='') => `<span class="avatar ${extra}" aria-hidden="true">${esc(initials(name))}</span>`;
export const pill = (value, tone='') => `<span class="pill ${tone}">${esc(value)}</span>`;
export const tone = (category) => ({Exams:'amber', Registration:'blue', Academic:'', Attendance:'violet', Absent:'red', Present:'', Late:'amber', Excused:'blue'})[category] || '';
export const pic = (name,color='') => `<span class="pictogram ${color}">${icon(name,17)}</span>`;
export const link = (page,text,extra='') => `<a data-nav href="${path(page)}" class="text-link ${extra}">${esc(text)}${icon('arrow',14)}</a>`;
export const button = (action, text, glyph='plus', secondary=false, id='') => `<button class="button${secondary?' secondary':''}" type="button" data-action="${action}"${id?' data-id="'+esc(id)+'"':''}>${icon(glyph,16)}${esc(text)}</button>`;
export const iconButton = (action,glyph,text,id='') => `<button class="icon-button${glyph==='trash'?' danger':''}" type="button" data-action="${action}" data-id="${esc(id)}" title="${esc(text)}" aria-label="${esc(text)}">${icon(glyph,17)}</button>`;
export const empty = (title,body='',glyph='') => `<div class="empty">${glyph?pic(glyph):''}<strong>${esc(title)}</strong>${esc(body)}</div>`;
export const opt = (value,text,current='') => `<option value="${esc(value)}"${value===current?' selected':''}>${esc(text)}</option>`;
export const select = (name,title,options,wide=false,other='') => `<label class="field${wide?' full':''}"><span>${esc(title)}</span><select class="field-control" name="${name}" ${other}>${options}</select></label>`;
export function input(name,title,value='',type='text',other='',wide=false) {
  return `<label class="field${wide?' full':''}"><span>${esc(title)}</span><input class="field-control" name="${name}" type="${type}" value="${esc(value)}" ${other}></label>`;
}
export const textarea = (name,title,value='',other='') => `<label class="field full"><span>${esc(title)}</span><textarea class="field-control" name="${name}" ${other}>${esc(value)}</textarea></label>`;
export const personLine = (name,detail='') => `<div class="person">${avatar(name)}<div><span class="row-title">${esc(name)}</span>${detail?`<small class="row-meta">${esc(detail)}</small>`:''}</div></div>`;
export const fieldError = '<p class="message" role="alert" data-error></p>';
export const submit = (text) => `<button class="button" type="submit">${icon('check',16)}${esc(text)}</button>`;
export const table = (head,rows,blank='No records yet.') => rows.length ? `<div class="table-wrap"><table><thead><tr>${head.map((x)=>`<th scope="col">${esc(x)}</th>`).join('')}</tr></thead><tbody>${rows.join('')}</tbody></table></div>` : empty(blank);
const brand = () => `<div class="brand"><span class="brand-mark">${icon('cap',25)}</span><span><strong class="brand-name">CampusDesk</strong><span class="brand-sub">University Management</span></span></div>`;

export function loginView(message='') {
  return `<div class="auth"><main class="auth-pane">${brand()}<section class="sign-in">
    <h1>Sign in</h1><p>Use your account to access your campus workspace.</p>
    <form data-form="login">
      <label class="field"><span>Email address</span><span class="input-icon">${icon('mail',16)}<input class="field-control" type="email" name="email" placeholder="name@example.com" autocomplete="username" required></span></label>
      <label class="field"><span>Password</span><span class="password-field"><input class="field-control" type="password" name="password" placeholder="Enter your password" autocomplete="current-password" required>${iconButton('toggle-password','eye','Show password')}</span></label>
      <p class="message" role="alert" data-error>${esc(message)}</p><button type="submit" class="button">Sign in ${icon('arrow',16)}</button>
    </form>
  </section></main>
  <aside class="auth-visual"><div><h2>Your university workspace</h2></div></aside></div>`;
}

export function shell(d,s,body) {
  const unread=d.messages.filter((m)=>m.to===d.user.id&&!m.read).length;
  const groups = [
    ['Workspace',['dashboard','users','notices']],
    ['Academics',['attendance','courses','results','registration']],
    ['Personal',['mail','profile']],
  ];
  const nav = groups.map(([heading,entries])=>`<div class="nav-group"><p class="nav-title">${heading}</p>${entries.filter((p)=>allowed(d,p)).map((p)=>`<a class="nav-link${s.page===p?' active':''}" data-nav href="${path(p)}"${s.page===p?' aria-current="page"':''}>${icon(pages[p][1],17)}${pages[p][0]}${p==='mail'&&unread?`<span class="counter">${unread}</span>`:''}</a>`).join('')}</div>`).join('');
  const department = d.user.role === 'admin'
    ? `<div class="department"><button type="button" class="department-btn" data-action="departments" aria-expanded="false" aria-controls="departments">${icon('office',17)}<span>${esc(d.department.name)}</span>${icon('down',13)}</button><div class="department-menu" id="departments" hidden>${d.departments.map((dep)=>`<button type="button" data-action="switch-department" data-id="${esc(dep.id)}"${dep.id===d.department.id?' aria-current="true"':''}>${esc(dep.name)}${dep.id===d.department.id?icon('check',16):''}</button>`).join('')}<button type="button" data-action="new-department">Add department${icon('plus',16)}</button></div></div>`
    : `<span class="department-btn">${icon('office',17)}<span>${esc(d.department.name)}</span></span>`;
  return `<div class="shell"><button class="mobile-scrim" type="button" data-action="mobile-nav" aria-label="Close navigation"></button>
    <aside class="sidebar" id="sidebar">${brand()}<nav class="nav" aria-label="Main navigation">${nav}</nav>
    <div class="side-profile"><a data-nav href="/profile">${avatar(d.user.name)}</a><a class="identity" data-nav href="/profile"><strong>${esc(d.user.name)}</strong><small>${roles[d.user.role]}</small></a>${iconButton('logout','logout','Sign out')}</div></aside>
    <div><header class="header"><div class="breadcrumb"><button class="icon-button mobile-menu" data-action="mobile-nav" type="button" aria-label="Toggle navigation" aria-controls="sidebar" aria-expanded="false">${icon('menu')}</button><span class="workspace-crumb">Workspace</span>${icon('chevron',13)}<strong>${pages[s.page][0]}</strong></div>
    <div class="header-actions">${department}<a href="/notices" data-nav class="icon-button bell" aria-label="Notice board" title="Notice board">${icon('bell',19)}</a><span class="header-divider"></span><a href="/profile" data-nav aria-label="My profile">${avatar(d.user.name)}</a></div>
    </header><main class="content" id="main">${body}</main></div></div>`;
}

function heading(title,description,actions='') {
  return `<div class="page-heading"><div><h1>${esc(title)}</h1><p>${esc(description)}</p></div>${actions?`<div class="heading-actions">${actions}</div>`:''}</div>`;
}

function stat(name,value,glyph,color,target) {
  return `<a class="stat" data-nav href="/${target}"><span class="stat-top">${pic(glyph,color)}<span>${esc(name)}</span><span class="arrow-link">${icon('arrowup',14)}</span></span><strong>${esc(value)}</strong></a>`;
}

function noticeRow(n) {
  return `<div class="notice-row">${pic(n.category==='Exams'?'calendar':n.category==='Registration'?'registration':'notice',tone(n.category))}
  <button class="details" type="button" data-action="view-notice" data-id="${esc(n.id)}"><span class="row-title">${esc(n.title)}</span><span class="row-meta">${dateLabel(n.created)}</span></button>${pill(n.category,tone(n.category))}</div>`;
}

function routineRow(d,cls) {
  const course=d.courses.find((c)=>c.id===cls.courseId);
  if (!course) return '';
  return `<div class="routine-row"><span class="routine-time"><strong>${esc(cls.start)}</strong>${esc(cls.end)}</span>
    <div><span class="row-title">${esc(course.name)}</span><span class="row-meta">${esc(course.code)} · ${esc(batchLabel(d,course.batchId))}</span></div>
    <span class="routine-room">${icon('map',13)}${esc(cls.room)}</span></div>`;
}

export function dashboard(d) {
  const student = d.user.role==='student';
  const teacher = d.user.role==='teacher';
  const admin = d.user.role==='admin';
  const seen = d.attendance.filter((r)=>r.status!=='Excused');
  const rate = seen.length ? Math.round(seen.filter((r)=>r.status!=='Absent').length*100/seen.length)+'%' : '—';
  const stats = student
    ? [stat('Registered courses',d.courses.length,'book','blue','courses'),stat('Attendance',rate,'attendance','','attendance'),stat('Your CGPA',d.cgpa?.toFixed(2)??'—','results','amber','results'),stat('Batch highest CGPA',d.highestCgpa?.toFixed(2)??'—','cap','violet','profile')]
    : teacher
      ? [stat('Assigned courses',d.courses.filter((c)=>c.teacherId===d.user.id).length,'book','blue','courses'),stat('Department batches',d.stats.batches,'layers','violet','courses'),stat('Recorded marks',d.marks.length,'results','amber','results'),stat('Personal mail',d.messages.filter((m)=>m.to===d.user.id&&!m.read).length,'mail','','mail')]
      : [stat('Total students',d.stats.students,'users','','users'),stat('Teachers',d.stats.teachers,'teacher','blue','users?type=teacher'),stat('Active courses',d.stats.courses,'book','amber','courses'),stat('Batches',d.stats.batches,'layers','violet','users')];
  const todays = d.classes.filter((c)=>c.day===d.weekday).sort((a,b)=>a.start.localeCompare(b.start));
  const salutation = admin && d.user.name === 'Admin' ? 'Admin' : d.user.name;
  return heading('Dashboard',admin?'An overview of your department’s academic activity.':student?'Your courses, results, and student updates.':'Your department’s classes, notices, and academic records.',
    `<span class="date-chip">${icon('calendar',15)}${dateLabel(d.today,true)}</span>`) +
    `<section class="hero"><div class="hero-copy"><span class="hero-dept">${icon('office',13)}${esc(d.department.id.toUpperCase())} Department</span>
    <h2>Welcome back, ${esc(salutation)}</h2><p>${esc(d.department.name)}</p><a class="hero-link" data-nav href="/courses?tab=routine">View class routine ${icon('arrow',14)}</a></div></section>
    <div class="stat-grid">${stats.join('')}</div><div class="dashboard-grid">
      <section class="panel"><div class="panel-title"><div><h2>Notice board</h2><p>Latest updates from your department</p></div>${link('notices','View all')}</div><div class="preview-list">${d.notices.slice(0,3).map(noticeRow).join('')||empty('No notices yet.')}</div></section>
      <section class="panel"><div class="panel-title"><div><h2>Today’s routine</h2><p>${esc(d.weekday)} class schedule</p></div>${link('courses?tab=routine','Full routine')}</div><div class="preview-list">${todays.slice(0,3).map((c)=>routineRow(d,c)).join('')||empty('No classes scheduled today.')}</div></section>
    </div>`;
}

function tab(name,text,current) {
  return `<button class="tab${name===current?' active':''}" type="button" data-filter-tab="${name}" aria-pressed="${name===current}">${esc(text)}</button>`;
}

export function batchOptions(d,current='',first='All batches') {
  return (first===''?'':opt('',first,current))+d.batches.map((b)=>opt(b.id,b.name,current)).join('');
}

function batchFilter(d,s,first='All batches') {
  return select('batch','Batch',batchOptions(d,s.batch,first),false,'data-filter');
}

function options(items,current,first,name) {
  return opt('',first,current)+items.map((item)=>opt(item.id,name(item),current)).join('');
}

function search(value,placeholder='Search by name or email') {
  return `<label class="field grow"><span>Search</span><span class="input-icon">${icon('search',16)}<input class="field-control" type="search" data-search value="${esc(value)}" placeholder="${esc(placeholder)}"></span></label>`;
}

export function directoryTable(d,s) {
  const list = d.users.filter((u)=>u.role===s.tab && (!s.batch || u.batchId===s.batch || u.role!=='student') &&
      (!s.search || [u.name,u.email,u.studentId].some((v)=>v.toLowerCase().includes(s.search.toLowerCase()))));
  if (s.tab==='student') {
    return table(['Student','Student ID','Batch',''],list.map((u)=>`<tr><td>${personLine(u.name,u.email)}</td><td>${esc(u.studentId)}</td><td>${pill(batchLabel(d,u.batchId),'neutral')}</td><td class="actions">${canManage(d)?iconButton('delete-student','trash','Delete student',u.id):''}</td></tr>`),'No students match these filters.');
  }
  if (s.tab==='teacher') {
    const cols=['Teacher','Assigned batches','Assigned courses',...(canManage(d)?['']:[])]
    return table(cols,list.map((u)=>{
      const courses=d.courses.filter((c)=>c.teacherId===u.id);
      const batches=[...new Set(courses.map((c)=>batchLabel(d,c.batchId)))];
      return `<tr><td>${personLine(u.name,u.email)}</td><td class="wrap">${esc(batches.join(', ')||'—')}</td><td class="wrap">${esc(courses.map((c)=>c.code+' '+c.name).join(', ')||'—')}</td>${canManage(d)?`<td class="actions">${iconButton('delete-teacher','trash','Delete teacher',u.id)}</td>`:''}</tr>`;
    }),'No teachers match these filters.');
  }
  return table(['Head of Department','Department'],list.map((u)=>`<tr><td>${personLine(u.name,u.email)}</td><td>${esc(d.department.name)}</td></tr>`),'No heads of department match these filters.');
}

export function directory(d,s) {
  return heading('User directory','Manage students, teachers, and department heads.',
   button('new-batch','Add batch','layers',true)+button('new-user','Add user')) +
   `<section class="panel"><div class="tabs">${tab('student','Students',s.tab)}${tab('teacher','Teachers',s.tab)}${tab('hod','HOD',s.tab)}</div>
   <div class="filters">${s.tab==='student'?batchFilter(d,s):''}${search(s.search,'Search by name, email, or ID')}</div><div id="search-results">${directoryTable(d,s)}</div></section>`;
}

export function notices(d) {
  return heading('Notice board','Department announcements and academic updates.',canManage(d)?button('new-notice','Publish notice'):'') +
    (d.notices.length ? `<div class="cards">${d.notices.map((n)=>`<article class="panel notice-card">
      <div class="notice-card-head">${pill(n.category,tone(n.category))}<small class="muted">${dateLabel(n.created)}</small></div>
      <h2>${esc(n.title)}</h2><p class="prose">${esc(n.body)}</p>
      <button type="button" class="text-link" data-action="view-notice" data-id="${esc(n.id)}">Read notice${icon('arrow',14)}</button></article>`).join('')}</div>`
      : `<section class="panel">${empty('No notices yet.',canManage(d)?'Publish a notice to share it with the department.':'Department notices will appear here.','notice')}</section>`);
}

function semesterFilter(d,s) {
  const semesters=[...new Set(d.courses.map((c)=>c.semester).filter(Boolean))].sort();
  return select('semester','Semester',opt('','All semesters',s.semester)+semesters.map((sem)=>opt(sem,'Semester '+sem,s.semester)).join(''),false,'data-filter');
}

export function courses(d,s) {
  const list = d.courses.filter((c)=>(!s.batch||c.batchId===s.batch)&&(!s.semester||c.semester===s.semester));
  const body = s.tab==='routine'
    ? table(['Day','Time','Course','Batch','Room',...(canManage(d)?['Actions']:[])],d.classes.filter((cls)=>list.some((c)=>c.id===cls.courseId)).sort((a,b)=>days.indexOf(a.day)-days.indexOf(b.day)||a.start.localeCompare(b.start)).map((cls)=>{
      const c=list.find((n)=>n.id===cls.courseId);
      return `<tr><td>${esc(cls.day)}</td><td>${esc(cls.start)}–${esc(cls.end)}</td><td><span class="row-title">${esc(c.name)}</span><span class="row-meta">${esc(c.code)}${c.semester?' · Sem '+esc(c.semester):''}</span></td><td>${esc(batchLabel(d,c.batchId))}</td><td>${esc(cls.room)}</td>
      ${canManage(d)?`<td class="actions">${iconButton('edit-class','pencil','Edit class',cls.id)}${iconButton('delete-class','trash','Remove class',cls.id)}</td>`:''}</tr>`;
    }),'No classes scheduled for these batches.')
    : table(['Course','Semester','Batch','Assigned teacher','Credits',...(canManage(d)?['Actions']:[])],list.map((c)=>`<tr><td><span class="row-title">${esc(c.name)}</span><span class="row-meta">${esc(c.code)}</span></td><td>${c.semester?pill('Sem '+c.semester,'neutral'):'—'}</td><td>${pill(batchLabel(d,c.batchId),'neutral')}</td><td>${esc(personLabel(d,c.teacherId))}</td><td>${c.credits}</td>${canManage(d)?`<td class="actions">${iconButton('edit-course','pencil','Edit course',c.id)}</td>`:''}</tr>`),'No courses available for these batches.');
  return heading('Courses & routine','Browse courses, teacher assignments, and weekly class times.',
    canManage(d)?s.tab==='routine'?button('new-class','Add class'):button('new-course','Add course'):'') +
    `<section class="panel"><div class="tabs">${tab('courses','Courses',s.tab)}${tab('routine','Weekly routine',s.tab)}</div>
      <div class="filters">${batchFilter(d,s)}${semesterFilter(d,s)}<span class="filter-count">${list.length} courses</span></div>${body}</section>`;
}

export function selectedCourse(d,s) {
  const list=d.courses.filter((c)=>(!s.batch||c.batchId===s.batch)&&(!s.semester||c.semester===s.semester));
  return list.find((c)=>c.id===s.course)||list[0];
}

function courseFilter(d,s) {
  const current=selectedCourse(d,s)?.id||'';
  const items=d.courses.filter((c)=>(!s.batch||c.batchId===s.batch)&&(!s.semester||c.semester===s.semester));
  return select('course','Course',items.length?items.map((c)=>opt(c.id,c.code+' · '+c.name,current)).join(''):opt('','No courses'),false,'data-filter');
}

function courseRoster(d,course) {
  if (!course) return [];
  const ids = new Set(d.registrations.filter((r)=>r.courseId===course.id).map((r)=>r.studentId));
  return d.people.filter((p)=>ids.has(p.id)).sort((a,b)=>a.studentId.localeCompare(b.studentId));
}

function grade(score) {
  const scale=[[80,'A+',4],[75,'A',3.75],[70,'A−',3.5],[65,'B+',3.25],[60,'B',3],[55,'B−',2.75],[50,'C+',2.5],[45,'C',2.25],[40,'D',2]];
  return scale.find(([min])=>score>=min)?.slice(1)??['F',0];
}

export function results(d,s) {
  const title = heading('Exam results','View course marks and grade points.');
  if (d.user.role==='student') {
    const semesters=[...new Set(d.courses.map((c)=>c.semester).filter(Boolean))].sort();
    const semGroups=semesters.length
      ? semesters.map((sem)=>{
        const semCourses=d.courses.filter((c)=>c.semester===sem);
        const rows=semCourses.map((c)=>{
          const score=d.marks.find((x)=>x.courseId===c.id)?.score;
          const [letter,point]=score==null?['—',null]:grade(score);
          return `<tr><td><span class="row-title">${esc(c.name)}</span><span class="row-meta">${esc(c.code)}</span></td><td>${c.credits}</td><td>${score??'—'}</td><td>${esc(letter)}</td><td>${point?.toFixed(2)??'—'}</td></tr>`;
        });
        return `<section class="panel"><h3 class="panel-section-title">Semester ${esc(sem)}</h3>${table(['Course','Credits','Marks (out of 100)','Letter grade','Grade point'],rows,'No registered courses.')}</section>`;
      }).join('')
      : `<section class="panel">${table(['Course','Credits','Marks (out of 100)','Letter grade','Grade point'],d.courses.map((c)=>{
        const score=d.marks.find((x)=>x.courseId===c.id)?.score;
        const [letter,point]=score==null?['—',null]:grade(score);
        return `<tr><td><span class="row-title">${esc(c.name)}</span><span class="row-meta">${esc(c.code)}</span></td><td>${c.credits}</td><td>${score??'—'}</td><td>${esc(letter)}</td><td>${point?.toFixed(2)??'—'}</td></tr>`;
      }),'No registered courses yet.')}</section>`;
    return title+`<div class="stat-grid">${stat('Your CGPA',d.cgpa?.toFixed(2)??'—','results','','profile')}${stat('Batch highest CGPA',d.highestCgpa?.toFixed(2)??'—','cap','violet','profile')}</div>${semGroups}`;
  }
  const c=selectedCourse(d,s);
  const allow=canWriteMarks(d,c);
  const records=courseRoster(d,c);
  const rows=records.map((p)=>{
    const score=d.marks.find((m)=>m.courseId===c.id&&m.studentId===p.id)?.score;
    const [letter,point]=score==null?['—',null]:grade(score);
    return `<tr><td>${personLine(p.name,p.studentId)}</td><td>${allow?`<input class="field-control" name="${esc(p.id)}" type="number" min="0" max="100" step="any" placeholder="—" value="${score??''}" aria-label="Mark for ${esc(p.name)}">`:score??'—'}</td><td>${esc(letter)}</td><td>${point?.toFixed(2)??'—'}</td></tr>`;
  });
  return title+`<section class="panel"><div class="filters">${batchFilter(d,s)}${semesterFilter(d,s)}${courseFilter(d,s)}<span class="filter-count">${records.length} registered students</span></div>
    <form data-form="results">${table(['Student','Marks (out of 100)','Letter grade','Grade point'],rows,'No students registered for this course.')}${allow&&records.length?`<div class="table-footer">${fieldError}<span>Marks are out of 100.</span>${submit('Save marks')}</div>`:''}</form></section>`;
}

export function attendance(d,s) {
  const isStudent=d.user.role==='student';
  const title=heading('Attendance',isStudent?'Review your attendance by course and class date.':'View and record attendance by batch, course, and date.');
  if (isStudent) {
    const rows=d.attendance.filter((a)=>(!s.course||a.courseId===s.course)&&(!s.semester||d.courses.find((c)=>c.id===a.courseId)?.semester===s.semester)).sort((a,b)=>b.date.localeCompare(a.date)).map((a)=>{
      const c=d.courses.find((c)=>c.id===a.courseId);
      return `<tr><td>${dateLabel(a.date)}</td><td>${esc(c?.name??'—')}${c?.semester?`<span class="row-meta">Sem ${esc(c.semester)}</span>`:''}</td><td>${pill(a.status,tone(a.status))}</td></tr>`;
    });
    return title+`<section class="panel"><div class="filters">${semesterFilter(d,s)}${select('course','Course',options(d.courses.filter((c)=>!s.semester||c.semester===s.semester),s.course,'All courses',(c)=>c.name),false,'data-filter')}</div>${table(['Date','Course','Status'],rows,'No attendance records yet.')}</section>`;
  }
  const c=selectedCourse(d,s);
  const roster=courseRoster(d,c);
  const rows=roster.map((p)=>{
    const record=d.attendance.find((m)=>m.courseId===c?.id&&m.studentId===p.id&&m.date===s.date);
    const present=record?.status==='Present';
    return `<tr><td>${personLine(p.name,p.studentId)}</td><td><label class="attendance-check"><input type="checkbox" name="${esc(p.id)}" ${present?'checked':''}>${pill(present?'Present':'Absent',present?'':'red')}</label></td></tr>`;
  });
  return title+`<section class="panel"><div class="filters">${batchFilter(d,s)}${semesterFilter(d,s)}${courseFilter(d,s)}${input('date','Class date',s.date,'date','data-filter max="'+esc(d.today)+'"')}${roster.length?`<span class="filter-count">${roster.length} registered students</span>`:''}</div>
    <form data-form="attendance">${table(['Student','Present'],rows,'No students registered for this course.')}${canWriteAttendance(d,c)&&rows.length?`<div class="table-footer">${fieldError}${button('all-present','Mark all present','check',true)}${submit('Save attendance')}</div>`:''}</form></section>`;
}

export function registration(d,s) {
  const ids=new Set(d.courses.filter((c)=>!s.batch||c.batchId===s.batch).map((c)=>c.id));
  const display=d.registrations.filter((r)=>ids.has(r.courseId));
  const matches=display.filter((r)=>!s.search||[label(d.people,r.studentId),d.people.find((p)=>p.id===r.studentId)?.studentId,d.courses.find((c)=>c.id===r.courseId)?.code].some((v)=>(v??'').toLowerCase().includes(s.search.toLowerCase())));
  return heading('Course registration','Register students for courses in their batch.',
    button('import-registrations','Import Excel','upload',true)+button('new-registration','Register student'))+
    `<section class="panel"><div class="filters">${batchFilter(d,s)}${search(s.search,'Search by student or course code')}<span class="filter-count">${matches.length} registrations</span></div><div id="search-results">${registrationTable(d,matches)}</div></section>`;
}

function registrationTable(d,entries) {
  return table(['Student','Batch','Registered course'],entries.map((r)=>{
    const p=d.people.find((u)=>u.id===r.studentId);
    const c=d.courses.find((course)=>course.id===r.courseId);
    return `<tr><td>${personLine(p.name,p.studentId)}</td><td>${pill(batchLabel(d,p.batchId),'neutral')}</td><td><span class="row-title">${esc(c.name)}</span><span class="row-meta">${esc(c.code)}</span></td></tr>`;
  }),'No registrations match these filters.');
}

export function mail(d,s) {
  const inbox=s.tab==='inbox';
  const entries=d.messages.filter((m)=>inbox?m.to===d.user.id:m.from===d.user.id);
  return heading('Personal mail','Send private messages to teachers and students in your department.',button('compose','Compose','pencil'))+
    `<section class="panel"><div class="tabs">${tab('inbox','Inbox',s.tab)}${tab('sent','Sent',s.tab)}</div><div class="mail-list">${entries.map((m)=>{
      const name=personLabel(d,inbox?m.from:m.to);
      return `<button type="button" class="mail-row${inbox&&!m.read?' unread':''}" data-action="view-mail" data-id="${esc(m.id)}">${avatar(name)}<span class="mail-copy"><span class="row-title">${esc(m.subject)}</span><span class="row-meta">${esc(name)}</span></span><span class="muted">${dateLabel(m.created)}</span>${icon('chevron',15)}</button>`;
    }).join('')||empty(inbox?'Your inbox is empty.':'You haven’t sent any messages yet.','','inbox')}</div></section>`;
}

export function profile(d) {
  const u=d.user;
  return heading('My profile','Update your personal details and password.')+`<div class="profile-grid"><aside class="panel profile-aside">
    ${avatar(u.name,'large')}<h2>${esc(u.name)}</h2>${pill(roles[u.role])}<p class="muted">${esc(u.email)}</p>
    <div class="info">${u.role!=='admin'?`<div><span class="muted">Department</span><strong>${esc(d.department.id.toUpperCase())}</strong></div>`:''}
    ${u.role==='student'?`<div><span class="muted">Student ID</span><strong>${esc(u.studentId)}</strong></div><div><span class="muted">Batch</span><strong>${esc(batchLabel(d,u.batchId))}</strong></div>${(()=>{const sems=[...new Set(d.courses.map((c)=>c.semester).filter(Boolean))].sort();return sems.length?`<div><span class="muted">Current semester</span><strong>Sem ${esc(sems[sems.length-1])}</strong></div>`:'';})()}<div><span class="muted">Your CGPA</span><strong>${d.cgpa?.toFixed(2)??'—'}</strong></div><div><span class="muted">Batch highest CGPA</span><strong>${d.highestCgpa?.toFixed(2)??'—'}</strong></div>`:''}</div></aside>
  <section class="panel panel-padding profile-form"><h2>Personal details</h2><form data-form="profile"><div class="form-grid">
  ${input('name','Full name',u.name,'text','required maxlength="120" autocomplete="name"')}
  ${input('email','Email address',u.email,'email','required maxlength="254" autocomplete="email"')}
  ${input('phone','Phone number',u.phone,'tel','maxlength="40" autocomplete="tel"')}
  ${textarea('bio','Bio',u.bio,'maxlength="1000"')}
  </div><div class="password-section"><h3>Change password</h3><div class="form-grid">
  ${input('currentPassword','Current password','','password','autocomplete="current-password"')}
  ${input('newPassword','New password','','password','minlength="8" maxlength="72" autocomplete="new-password"')}
  </div></div><div class="form-actions">${fieldError}${submit('Save profile')}</div></form></section></div>`;
}

export const views={dashboard,users:directory,notices,attendance,courses,results,registration,mail,profile};
