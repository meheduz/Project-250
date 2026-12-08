import { icon } from './assets/icons.js';
import {
  roles, pages, categories, days, esc, dateLabel, canManage, allowed, personLabel,
  pill, tone, button, iconButton, opt, select, input, textarea, fieldError, submit, batchOptions,
  selectedCourse, directoryTable, loginView, shell, views,
} from './assets/views.js';

const app = document.querySelector('#app');
const dialog = document.querySelector('#dialog');
const toast = document.querySelector('#toast');
const state = {data:null, page:'dashboard', tab:'', batch:'', course:'', date:'', search:'', semester:''};
let toastTimer;

class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

async function api(path, {method='GET', body}={}) {
  const headers = {'Accept':'application/json'};
  if (body && !(body instanceof FormData)) {
    body = JSON.stringify(body);
    headers['Content-Type'] = 'application/json';
  }
  const response = await fetch('/api/'+path, {method, headers, body});
  if (response.status === 204) return null;
  const json = await response.json().catch(()=>null);
  if (!response.ok) throw new ApiError(response.status,json?.error||'The request could not be completed.');
  return json;
}

function notify(message) {
  clearTimeout(toastTimer);
  toast.textContent = message;
  toast.hidden = false;
  toastTimer = setTimeout(()=>toast.hidden=true,5500);
}

function setRoute(url) {
  const route = new URL(url,location.origin);
  const requested = route.pathname.slice(1) || 'dashboard';
  state.page = allowed(state.data,requested) ? requested : 'dashboard';
  state.tab = ({users: ['student','teacher','hod'].includes(route.searchParams.get('type')) ? route.searchParams.get('type') : 'student',
    courses: route.searchParams.get('tab')==='routine'?'routine':'courses',mail:'inbox'})[state.page] || '';
  state.batch = '';
  state.course = '';
  state.semester = '';
  state.search = '';
  state.date = state.data.today;
}

function navigate(url, replace=false) {
  setRoute(url);
  const route = new URL(url,location.origin);
  const actual = route.pathname === '/'+state.page ? route.pathname+route.search : '/'+state.page;
  if (actual!==location.pathname+location.search) {
    if (replace) history.replaceState(null,'',actual);
    else history.pushState(null,'',actual);
  }
  render();
  window.scrollTo(0,0);
}

function render() {
  if (!state.data) return;
  document.title = pages[state.page][0]+' | CampusDesk';
  app.innerHTML = shell(state.data,state,views[state.page](state.data,state));
}

function resetSession(message='') {
  if (dialog.open) dialog.close();
  state.data = null;
  history.replaceState(null,'','/');
  document.title='Sign in | CampusDesk';
  app.innerHTML = loginView(message);
}

async function loadWorkspace(user, department='') {
  let search = '';
  if (user.role==='admin') {
    const id=department||sessionStorage.getItem('campusdeskDepartment');
    if (id) search='?department='+encodeURIComponent(id);
  }
  try {
    state.data = await api('workspace'+search);
  } catch (error) {
    if (search && error.status===404) {
      sessionStorage.removeItem('campusdeskDepartment');
      state.data = await api('workspace');
    } else {
      throw error;
    }
  }
  for (const key of ['departments','batches','users','people','courses','classes','notices','marks','attendance','registrations','messages']) {
    state.data[key] ??= [];
  }
  if (user.role==='admin') sessionStorage.setItem('campusdeskDepartment',state.data.department.id);
}

function closeDropdown() {
  const menu = document.querySelector('#departments');
  if (menu) {
    menu.hidden = true;
    document.querySelector('[data-action="departments"]').setAttribute('aria-expanded','false');
  }
}

function showDialog(title, body) {
  dialog.innerHTML = `<div class="dialog-head"><h2 id="dialog-title">${esc(title)}</h2>${iconButton('close-dialog','close','Close')}</div><div class="dialog-body">${body}</div>`;
  if (!dialog.open) dialog.showModal();
}

function modalForm(title, kind, fields, action, {id='', note='', danger=false, multipart=false}={}) {
  showDialog(title,`<form data-form="${kind}" data-id="${esc(id)}"${multipart?' enctype="multipart/form-data"':''}>
    ${note?`<p class="muted form-note">${note}</p>`:''}
    <div class="form-grid">${fields}</div><div class="form-actions">${fieldError}
    <button type="button" class="button secondary" data-action="close-dialog">Cancel</button>
    ${danger?`<button class="button danger" type="submit">${esc(action)}</button>`:submit(action)}</div></form>`);
}

const textField = (name,label,value='',extra='',wide=false) => input(name,label,value,'text',extra,wide);
const toOptions = (items, current='') => items.map((v)=>opt(v,v,current)).join('');
const objectFrom = (form) => Object.fromEntries(new FormData(form));
const courseName = (c) => c.code+' · '+c.name;

function createUserForm() {
  const d=state.data;
  const selectable=d.user.role==='admin'?['student','teacher','hod']:['student','teacher'];
  const current=selectable.includes(state.tab)?state.tab:'student';
  modalForm('Add user','user',
    textField('name','Full name','','required maxlength="120"',true)+
    input('email','Email address','','email','required maxlength="254" autocomplete="off"',true)+
    select('role','Role',selectable.map((r)=>opt(r,roles[r],current)).join(''),false,'data-dependency="user-role"')+
    input('password','Initial password','','password','required minlength="8" maxlength="72" autocomplete="new-password"')+
    `<div class="form-grid field full" id="student-fields"${current==='student'?'':' hidden'}>${select('batchId','Batch',batchOptions(d,state.batch,'Choose a batch'))}
    ${textField('studentId','Student ID','','maxlength="40"')}</div>`,
    'Create account');
  updateStudentFields(current);
}

function updateStudentFields(role) {
  const group = dialog.querySelector('#student-fields');
  group.hidden = role!=='student';
  for (const field of group.querySelectorAll('input,select')) {
    field.disabled = group.hidden;
    field.required = !group.hidden;
  }
}

function courseForm(c={}) {
  const d=state.data;
  const semesters=['1-1','1-2','2-1','2-2','3-1','3-2','4-1','4-2'];
  modalForm(c.id?'Edit course':'Add course','course',
    textField('code','Course code',c.code,'required maxlength="25"')+
    input('credits','Credits',c.credits??3,'number','required min="0.01" max="30" step="any"')+
    textField('name','Course name',c.name,'required maxlength="120"',true)+
    select('batchId','Batch',batchOptions(d,c.batchId||state.batch,'Choose a batch'),false,'required')+
    select('semester','Semester',opt('','No semester',c.semester)+semesters.map((s)=>opt(s,'Semester '+s,c.semester)).join(''))+
    select('teacherId','Assigned teacher',opt('','Unassigned',c.teacherId)+d.people.filter((p)=>p.role==='teacher').map((p)=>opt(p.id,p.name,c.teacherId)).join('')),
    c.id?'Save course':'Add course',{id:c.id});
}

function classForm(cls={}) {
  const d=state.data;
  const list=cls.id?d.courses.filter((c)=>c.id===cls.courseId):d.courses.filter((c)=>!state.batch||c.batchId===state.batch);
  modalForm(cls.id?'Edit class':'Add class','class',
    select('courseId','Course',opt('','Choose a course',cls.courseId)+list.map((c)=>opt(c.id,courseName(c),cls.courseId)).join(''),true,'required')+
    select('day','Day',toOptions(days,cls.day||d.weekday))+
    textField('room','Room',cls.room,'required maxlength="60"')+
    input('start','Starts at',cls.start,'time','required')+input('end','Ends at',cls.end,'time','required'),
    cls.id?'Save class':'Add class',{id:cls.id});
}

function noticeForm(n={}) {
  modalForm(n.id?'Edit notice':'Publish notice','notice',
    textField('title','Title',n.title,'required maxlength="140"',true)+
    select('category','Category',toOptions(categories,n.category||'General'),true)+
    textarea('body','Notice',n.body,'required maxlength="5000"'),
    n.id?'Save notice':'Publish notice',{id:n.id});
}

function viewNotice(n) {
  showDialog(n.title,`<div class="prose-header">${pill(n.category,tone(n.category))}<span class="muted">${esc(n.author)} · ${dateLabel(n.created)}</span></div>
    <p class="prose">${esc(n.body)}</p>${canManage(state.data)?`<div class="form-actions">${button('edit-notice','Edit notice','pencil',true,n.id)}</div>`:''}`);
}

function registrationForm() {
  const d=state.data;
  const learners=d.users.filter((u)=>u.role==='student' && (!state.batch||u.batchId===state.batch));
  modalForm('Register student','registration',
    select('studentId','Student',opt('','Choose a student')+learners.map((u)=>opt(u.id,u.name+' · '+u.studentId)).join(''),true,'required data-dependency="registration-student"')+
    select('courseId','Course',opt('','Choose a student first'),true,'required'),'Register student');
}

function updateRegistrationCourses(id) {
  const d=state.data;
  const batch=d.users.find((u)=>u.id===id)?.batchId;
  const courses=d.courses.filter((c)=>c.batchId===batch);
  dialog.querySelector('select[name="courseId"]').innerHTML = opt('',courses.length?'Choose a course':'No courses available')+
    courses.map((c)=>opt(c.id,courseName(c))).join('');
}

function importForm() {
  modalForm('Import course registrations','import',
    input('file','Excel workbook','','file','required accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"',true)+
    `<a class="text-link field full" href="/api/registrations/template" download>${icon('download',16)} Download Excel template</a>`,
    'Import registrations',{multipart:true,note:'Use the first sheet with <strong>student_id</strong> and <strong>course_code</strong> in columns A and B. The file must be an Excel .xlsx workbook up to 5 MB.'});
}

function mailForm(recipient='',subject='') {
  const d=state.data;
  const role=d.user.role==='student'?'teacher':'student';
  const recipients=d.people.filter((p)=>p.role===role);
  modalForm('Compose mail','mail',
    select('to','To',opt('','Choose a '+role,recipient)+recipients.map((p)=>opt(p.id,p.name+(p.studentId?' · '+p.studentId:''),recipient)).join(''),true,'required')+
    textField('subject','Subject',subject,'required maxlength="160"',true)+
    textarea('body','Message','','required maxlength="5000"'),'Send message');
}

async function viewMail(m) {
  const d=state.data;
  const incoming=m.to===d.user.id;
  showDialog(m.subject,`<div class="prose-header"><span class="muted">${incoming?'From':'To'} ${esc(personLabel(d,incoming?m.from:m.to))} · ${dateLabel(m.created)}</span></div>
    <p class="prose">${esc(m.body)}</p>${incoming?`<div class="form-actions">${button('reply','Reply','mail',true,m.id)}</div>`:''}`);
  if (incoming && !m.read) {
    await api('mail/'+encodeURIComponent(m.id),{method:'PATCH'});
    await loadWorkspace(d.user);
    render();
  }
}

async function action(target) {
  const {action:kind,id}=target.dataset;
  const d=state.data;
  if (kind==='toggle-password') {
    const field=target.parentElement.querySelector('input');
    const next=field.type==='password'?'text':'password';
    field.type=next;
    target.setAttribute('aria-label',next==='text'?'Hide password':'Show password');
    target.title=next==='text'?'Hide password':'Show password';
    return;
  }
  if (kind==='close-dialog') return dialog.close();
  if (!d) return;
  switch (kind) {
    case 'departments': {
      const menu=document.querySelector('#departments');
      menu.hidden=!menu.hidden;
      target.setAttribute('aria-expanded',String(!menu.hidden));
      break;
    }
    case 'mobile-nav': {
      const open=document.querySelector('.sidebar').classList.toggle('open');
      document.querySelector('.mobile-scrim').classList.toggle('open',open);
      document.querySelector('.mobile-menu').setAttribute('aria-expanded',String(open));
      break;
    }
    case 'switch-department':
      await loadWorkspace(d.user,id);
      navigate('/dashboard');
      break;
    case 'logout':
      await api('logout',{method:'POST'});
      resetSession();
      notify('Signed out.');
      break;
    case 'new-department':
      closeDropdown();
      modalForm('Add department','department',textField('code','Department code','','required maxlength="12" pattern="[A-Za-z0-9]+"')+
        textField('name','Department name','','required maxlength="100"'),'Add department');
      break;
    case 'new-batch':
      modalForm('Add batch','batch',textField('name','Batch name','','required maxlength="60"')+
        textField('year','Year or cohort','','required maxlength="40"'),'Add batch');
      break;
    case 'new-user': createUserForm(); break;
    case 'new-course': courseForm(); break;
    case 'edit-course': courseForm(d.courses.find((c)=>c.id===id)); break;
    case 'new-class': classForm(); break;
    case 'edit-class': classForm(d.classes.find((c)=>c.id===id)); break;
    case 'delete-class':
      modalForm('Remove class','delete-class','','Remove class',{id,note:'Remove this time slot from the weekly routine?',danger:true});
      break;
    case 'delete-student': {
      const u=d.users.find((u)=>u.id===id);
      modalForm('Delete student','delete-student','','Delete student',{id,note:`Delete ${u?.name||'this student'}? Their registrations, attendance, marks, and messages will also be removed. This cannot be undone.`,danger:true});
      break;
    }
    case 'delete-teacher': {
      const u=d.users.find((u)=>u.id===id);
      modalForm('Delete teacher','delete-teacher','','Delete teacher',{id,note:`Delete ${u?.name||'this teacher'}? Their course assignments will be cleared and their messages removed. This cannot be undone.`,danger:true});
      break;
    }
    case 'new-notice': noticeForm(); break;
    case 'edit-notice': noticeForm(d.notices.find((n)=>n.id===id)); break;
    case 'view-notice': viewNotice(d.notices.find((n)=>n.id===id)); break;
    case 'new-registration': registrationForm(); break;
    case 'import-registrations': importForm(); break;
    case 'all-present':
      for (const cb of target.form.querySelectorAll('input[type="checkbox"]')) cb.checked=true;
      break;
    case 'compose': mailForm(); break;
    case 'view-mail': await viewMail(d.messages.find((m)=>m.id===id)); break;
    case 'reply': {
      const m=d.messages.find((m)=>m.id===id);
      const subject=/^Re: /i.test(m.subject)?m.subject:'Re: '+m.subject;
      mailForm(m.from,subject.slice(0,160));
      break;
    }
  }
}

const mutationRoutes = {profile:'profile', user:'users', 'delete-student':'users', 'delete-teacher':'users', department:'departments', batch:'batches', course:'courses',
  class:'classes', 'delete-class':'classes', notice:'notices', registration:'registrations', import:'registrations/import', mail:'mail',
  results:'results', attendance:'attendance'};
const saved = {profile:'Profile saved.', user:'Account created.', department:'Department added.', batch:'Batch added.',
  course:'Course saved.', class:'Class saved.', 'delete-class':'Class removed.', 'delete-student':'Student deleted.', 'delete-teacher':'Teacher deleted.', notice:'Notice saved.',
  mail:'Message sent.', results:'Marks saved.', attendance:'Attendance saved.'};

async function submitForm(form) {
  const kind=form.dataset.form;
  let body=objectFrom(form);
  if (kind==='login') {
    const user=await api('login',{method:'POST',body});
    await loadWorkspace(user);
    navigate('/dashboard',true);
    return;
  }
  const d=state.data;
  let method=kind==='profile'?'PATCH':'POST';
  let route=mutationRoutes[kind];
  if (['batch','user','notice','course'].includes(kind)) body.departmentId=d.department.id;
  if (['course','notice','class'].includes(kind) && form.dataset.id) body.id=form.dataset.id;
  if (kind==='course') body.credits=Number(body.credits);
  if (kind==='delete-class') {
    route='classes/'+encodeURIComponent(form.dataset.id);
    method='DELETE';
    body=undefined;
  }
  if (kind==='delete-student' || kind==='delete-teacher') {
    route='users/'+encodeURIComponent(form.dataset.id);
    method='DELETE';
    body=undefined;
  }
  if (kind==='import') {
    body=new FormData(form);
    body.set('departmentId',d.department.id);
  }
  if (kind==='attendance') {
    const courseId=selectedCourse(d,state).id;
    const checkboxes=[...form.querySelectorAll('input[type="checkbox"]')];
    const records=checkboxes.flatMap((cb)=>{
      const studentId=cb.name;
      const status=cb.checked?'Present':'Absent';
      const prev=d.attendance.find((a)=>a.courseId===courseId&&a.date===state.date&&a.studentId===studentId);
      return status!==(prev?.status??'Absent')?[{studentId,status}]:[];
    });
    if (!records.length) throw new Error('No attendance changes to save.');
    body={courseId,date:state.date,records};
  }
  if (kind==='results') {
    const courseId=selectedCourse(d,state).id;
    const records=Object.entries(body).map(([studentId,score])=>({studentId,score:score===''?null:Number(score)}))
      .filter(({studentId,score})=>score!==(d.marks.find((m)=>m.courseId===courseId&&m.studentId===studentId)?.score??null));
    if (!records.length) throw new Error('Change at least one mark.');
    body={courseId,records};
  }
  const result=await api(route,{method,body});
  await loadWorkspace(kind==='profile'?result:d.user,kind==='department'?result.id:'');
  if (dialog.open) dialog.close();
  if (kind==='department') return navigate('/dashboard');
  if (kind==='user') {
    state.tab=body.role;
    state.search='';
  }
  if (kind==='mail') state.tab='sent';
  render();
  const message=kind==='import' ? `${result.added} registrations added. ${result.skipped} already registered.`
    : kind==='registration' ? result.added?'Student registered.':'This student is already registered for the course.'
    : saved[kind];
  if (message) notify(message);
}

function handleFailure(error) {
  if (error.status===401 && state.data) resetSession('Your session ended. Sign in to continue.');
  else notify(error.message||'The request could not be completed.');
}

document.addEventListener('click',async (event)=>{
  const nav=event.target.closest('[data-nav]');
  if (nav && !event.ctrlKey && !event.metaKey && !event.shiftKey && event.button===0) {
    event.preventDefault();
    return navigate(nav.href);
  }
  const target=event.target.closest('[data-action]');
  if (!event.target.closest('.department')) closeDropdown();
  if (target) {
    try { await action(target); }
    catch (error) { handleFailure(error); }
    return;
  }
  const tab=event.target.closest('[data-filter-tab]');
  if (tab) {
    state.tab=tab.dataset.filterTab;
    state.search='';
    render();
  }
  if (event.target===dialog) dialog.close();
});

document.addEventListener('change',(event)=>{
  const field=event.target;
  if (field.dataset.dependency==='user-role') updateStudentFields(field.value);
  if (field.dataset.dependency==='registration-student') updateRegistrationCourses(field.value);
  if ('filter' in field.dataset) {
    state[field.name]=field.value;
    if (field.name==='batch') { state.course=''; state.semester=''; }
    if (field.name==='semester') state.course='';
    render();
  }
});

document.addEventListener('input',(event)=>{
  const field=event.target;
  if (!('search' in field.dataset)) return;
  state.search=field.value;
  if (state.page==='users') {
    document.querySelector('#search-results').innerHTML=directoryTable(state.data,state);
  } else {
    const temp=document.createElement('div');
    temp.innerHTML=views.registration(state.data,state);
    document.querySelector('#search-results').innerHTML=temp.querySelector('#search-results').innerHTML;
    document.querySelector('.filter-count').textContent=temp.querySelector('.filter-count').textContent;
  }
});

document.addEventListener('submit',async (event)=>{
  const form=event.target;
  if (!form.dataset.form) return;
  event.preventDefault();
  const button=form.querySelector('button[type="submit"]');
  const errorLabel=form.querySelector('[data-error]');
  button.disabled=true;
  errorLabel.textContent='';
  try { await submitForm(form); }
  catch (error) {
    if (error.status===401 && state.data) handleFailure(error);
    else errorLabel.textContent=error.message||'The request could not be completed.';
  } finally { button.disabled=false; }
});

document.addEventListener('keydown',(event)=>{
  if (event.key==='Escape' && !dialog.open) closeDropdown();
});
window.addEventListener('popstate',()=>{if(state.data) navigate(location.href,true);});

try {
  const user=await api('session');
  await loadWorkspace(user);
  navigate(location.href,true);
} catch (error) {
  resetSession(error.status===401?'':'Could not load the workspace. Sign in to try again.');
}
