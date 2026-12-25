"use strict"
const language=document.documentElement.lang
const tr=(en,ru)=>language==="ru"?ru:en
const byId=id=>document.getElementById(id)
const screenNode=byId("screen")
const network=byId("network")
const feedback=byId("feedback")
const dirty=new Set()
const locations=new Map()
const trees=new Map()
const treeKey=()=>new URLSearchParams(current).get("treeCursor")||""
let csrf="", source, last="", sequence=0, version=0, writes=0, requested=0

let current=location.search
const section=()=>new URLSearchParams(location.search).get("section")||"sessions"

function warn(message){
 feedback.setAttribute("role","alert")
 feedback.textContent=message
}
function snapshot(panel){
 const details={}
 for(const d of panel.querySelectorAll("details[id]"))details[d.id]=d.open
 return {details,top:panel.scrollTop}
}
function remember(){
 trees.set(treeKey(),snapshot(screenNode.querySelector("aside")))
 const focused=document.activeElement
 locations.set(current,{...snapshot(screenNode.querySelector("main")),y:scrollY,id:focused.id,url:focused.getAttribute("href")})
}
function restorePanel(panel,state){
 if(!state)return
 for(const [id,open] of Object.entries(state.details)){
  const d=byId(id)
  if(d)d.open=open
 }
 panel.scrollTop=state.top
}
function recover(){
 const state=locations.get(current)
 restorePanel(screenNode.querySelector("aside"),trees.get(treeKey()))
 restorePanel(screenNode.querySelector("main"),state)
 if(state){
  const el=byId(state.id)||Array.from(screenNode.querySelectorAll("a")).find(a=>a.getAttribute("href")===state.url)
  el?.focus({preventScroll:true})
 }
 scrollTo(0,state?.y||0)
}
function path(){
 const q=new URLSearchParams(location.search)
 q.delete("section")
 return "/v1/view/"+encodeURIComponent(section())+"?"+q
}
function highlight(){
 const context=new URLSearchParams(location.search)
 const session=screenNode.querySelector(".wrap").dataset.session
 for(const a of screenNode.querySelectorAll("a")){
 const u=new URL(a.href)
 if(a.dataset.cursor){const q=new URLSearchParams(location.search);q.set("cursor",a.dataset.cursor);u.search=q.toString()}
 if(a.matches("header nav a")&&u.searchParams.get("section")===section())a.setAttribute("aria-current","true")
 if(a.dataset.id){
 const treeCursor=new URLSearchParams(location.search).get("treeCursor");if(treeCursor)u.searchParams.set("treeCursor",treeCursor)
 if(session===a.dataset.id)a.setAttribute("aria-current","true")
 if(!["settings","resources"].includes(section()))u.searchParams.set("section",section())
 }
 for(const field of ["host","target"])if(context.has(field))u.searchParams.set(field,context.get(field))
 a.href=u.href
 }
}
async function load(){
 if(writes||dirty.size){network.textContent=tr("Updates paused while you edit or send.","На время ввода и отправки обновления приостановлены.");return}
 const seq=++sequence
 try{
 const response=await fetch(path())
 if(!response.ok){warn(await response.text());return}
 const html=await response.text()
 const revision=Number(response.headers.get("X-Desk-Version"))
 if(seq!==sequence||dirty.size||writes||revision<version)return
 if(response.headers.get("Content-Language")!==language){location.reload();return}
 if(revision<requested){load();return}
 version=revision
 if(screenNode.childElementCount)remember()
 current=location.search
 screenNode.innerHTML=html
 htmx.process(screenNode)
 highlight()
 recover()
 last=new Date().toLocaleTimeString(language)
 network.textContent=tr("Updated at ","Обновлено в ")+last
 }catch{network.textContent=tr("Disconnected. Last update ","Нет связи. Последнее обновление ")+last}
}
function confirmEdit(prompt,action){
 const dialog=byId("confirm-edit")
 if(dialog.open)return false
 byId("edit-prompt").textContent=prompt
 dialog.querySelector("[value=continue]").textContent=action
 dialog.returnValue=""
 dialog.showModal()
 return new Promise(resolve=>dialog.addEventListener("close",()=>resolve(dialog.returnValue==="continue"),{once:true}))
}
async function leave(){
 if(writes)return false
 if(dirty.size&&!await confirmEdit(tr("Discard unsaved edits on this page?","Удалить несохранённые изменения на странице?"),tr("Discard and continue","Удалить и продолжить")))return false
 dirty.clear()
 feedback.replaceChildren()
 return true
}
byId("language").onclick=async()=>{
 if(!await leave())return
 const button=byId("language")
 button.disabled=true
 writes++
 try{
 const body=new URLSearchParams({language:language==="en"?"ru":"en",requestId:crypto.randomUUID()})
 const response=await fetch("/v1/actions/setLanguage",{method:"POST",headers:{"X-CSRF-Token":csrf},body})
 if(!response.ok){warn(await response.text());return}
 }catch{
 warn(tr("Could not confirm the language change. Try again.","Не удалось подтвердить смену языка. Повторите попытку."))
 return
 }finally{
 writes--
 button.disabled=false
 }
 await load()
}
function connect(){
 source?.close()
 source=new EventSource("/v1/events")
 function changed(event){
 const n=Number(event.lastEventId)
 if(event.type==="reset"){version=0;requested=0}
 if(n<=version)return
 requested=n
 load()
 }
 source.addEventListener("reset",changed)
 source.addEventListener("refresh",changed)
 source.onerror=()=>{network.textContent=tr("Disconnected. Last update ","Нет связи. Последнее обновление ")+last}
 source.onopen=()=>load()
}
async function start(){
 const code=location.hash.slice(1)
 history.replaceState(null,"",location.pathname+location.search)
 try{
 const res=await fetch("/v1/session",{method:"POST",body:new URLSearchParams({code})})
 if(!res.ok){warn(await res.text());return}
 if(!window.htmx){warn(tr("Could not load the panel. Refresh the page.","Не удалось загрузить панель. Обновите страницу."));return}
 csrf=res.headers.get("X-CSRF-Token")
 byId("language").disabled=false
 await load()
 connect()
 }catch{network.textContent=tr("Disconnected. Reopen Agent Desk.","Нет связи. Откройте Agent Desk заново.")}
}

document.addEventListener("reset",e=>{
 const form=e.target
 if(!form.matches(".rename"))return
 dirty.delete(form)
 delete form.dataset.request
 form.closest("details").open=false
 load()
})
function hasEdits(form){
 if(form.matches(".rename"))return form.elements.name.value!==form.elements.name.defaultValue
 if(!form.matches(".compose,.chat"))return true
 const {text,correction}=form.elements
 if(correction?.checked)return true
 return text.defaultValue ? text.value!==text.defaultValue : !!text.value.trim()
}
document.addEventListener("input",e=>{
 const form=e.target.form
 if(!form)return
 if(hasEdits(form))dirty.add(form)
 else dirty.delete(form)
 delete form.dataset.request
 if(form.matches(".compose"))delete form.closest("article").querySelector(".draft").dataset.request
})
document.addEventListener("click",async e=>{
 const a=e.target.closest("a")
 if(a&&!e.ctrlKey&&!e.metaKey&&!e.shiftKey){
 e.preventDefault()
 if(!await leave())return
 const destination=new URL(a.href)
 history.pushState(null,"",destination.href)
 load()
 }
 const btn=e.target.closest("button")
 if(!btn)return
 if(btn.dataset.copyId){
 try{
 await navigator.clipboard.writeText(btn.dataset.copyId)
 feedback.textContent=tr("Session ID copied.","ID сессии скопирован.")
 }catch{
 btn.closest("details").querySelector("input").select()
 warn(tr("Copy the selected ID manually.","Скопируйте выделенный ID вручную."))
 }
 }
 if(btn.hasAttribute("data-dismiss"))feedback.replaceChildren()
 if(btn.dataset.option||btn.hasAttribute("data-edit-chat")){
 const details=btn.closest("article").querySelector("details")
 const t=details.querySelector(".compose textarea")
 const value=btn.dataset.option??btn.form.elements.text.value
 if(t.value.trim()&&t.value!==value&&!await confirmEdit(tr("Replace the text in the answer field?","Заменить текст в поле ответа?"),tr("Replace","Заменить")))return
 details.open=true
 t.value=value
 t.dispatchEvent(new Event("input",{bubbles:true}))
 t.focus()
 }
})
byId("refresh").onclick=async()=>{
 if(!await leave())return
 if(!csrf){start();return}
 load()
 if(source?.readyState!==EventSource.OPEN)connect()
}
window.onpopstate=async()=>{if(await leave())load();else history.pushState(null,"",location.pathname+current)}
window.onbeforeunload=e=>{if(dirty.size){e.preventDefault();e.returnValue=true}}

async function compare(form){
 const q=form.elements.questionId?.value
 const url=q?"/v1/view/questions?questionId="+encodeURIComponent(q):path()
 const response=await fetch(url)
 if(!response.ok)return
 const doc=new DOMParser().parseFromString(await response.text(),"text/html")
 const wrap=doc.querySelector(".wrap")
 const text=doc.querySelector(".compose textarea")
 for(const element of wrap.querySelectorAll("form,button,a"))element.remove()
 for(const d of wrap.querySelectorAll("[id]"))d.removeAttribute("id")

 if(text)wrap.append(document.createTextNode(tr("Server draft — ","Черновик на сервере — ")+text.value))
 byId("current").replaceChildren(wrap)
 byId("conflict").showModal()
}
document.addEventListener("htmx:confirm",async e=>{
 const form=e.detail.elt
 if(!form.matches(".dismiss-question"))return
 const card=form.closest("[data-question]")
 if(![...dirty].some(edit=>card.contains(edit)))return
 e.preventDefault()
 if(await confirmEdit(tr("Discard unsaved edits and close this question?","Отменить несохранённые изменения и закрыть вопрос?"),tr("Close question","Закрыть вопрос")))e.detail.issueRequest(true)
})
document.addEventListener("htmx:configRequest",e=>{
 const form=e.detail.elt
 if(form.matches(".compose,.chat")&&!form.elements.text.value.trim()){
 e.preventDefault()
 warn(tr("Enter an answer before sending.","Введите ответ перед отправкой."))
 form.elements.text.focus()
 return
 }
 form.dataset.request ||=crypto.randomUUID()
 e.detail.parameters.requestId=form.dataset.request
 const host=form.elements.namedItem("host")
 if(host)e.detail.parameters.target=host.selectedOptions[0]?.dataset.target||""
 e.detail.headers["X-CSRF-Token"]=csrf
})
document.addEventListener("htmx:beforeRequest",e=>{
 const form=e.detail.elt
 if(writes){e.preventDefault();return}
 writes++
 const scope=form.closest("[data-question]")||form
 scope.querySelectorAll("input,textarea,button,select").forEach(el=>{if(!el.disabled){el.dataset.busy="1";el.disabled=true}})
})
document.addEventListener("htmx:afterRequest",e=>{
 const {elt,xhr}=e.detail
 writes=Math.max(0,writes-1)
 const scope=elt.closest("[data-question]")||elt
 scope.querySelectorAll("[data-busy]").forEach(el=>{el.disabled=false;delete el.dataset.busy})
 if(!xhr.status||xhr.status>=500){warn(tr("Outcome unknown. Retry with the same request.","Результат неизвестен. Повторите тот же запрос без изменений."));return}
 delete elt.dataset.request
 if(xhr.status>=400){
 warn(xhr.responseText)
 if(xhr.status===409)compare(elt).catch(()=>warn(tr("Could not load the current version. Your edits are still in this window.","Не удалось прочитать текущую версию. Ввод сохранён в окне.")))
 return
 }
 feedback.removeAttribute("role")
 dirty.delete(elt)
 if(elt.matches(".rename"))elt.closest("details").open=false
 if(elt.matches(".dismiss-question")){
  for(const form of dirty)if(scope.contains(form))dirty.delete(form)
  scope.remove()
 }
 if(elt.matches(".draft"))dirty.delete(scope.querySelector(".compose"))
 if(xhr.status===202)statusCheck()
 else if(elt.matches(".compose,.draft,.chat")&&dirty.size)refreshQuestion(scope,xhr).catch(()=>warn(tr("Could not refresh the question. Your edits are still here.","Не удалось обновить вопрос. Ваш ввод сохранён в окне.")))
 else if(!elt.getAttribute("hx-post")?.endsWith("previewCleanup"))load()
})
async function statusCheck(attempt=0){
 const node=feedback.querySelector("[data-operation]")
 if(!node)return
 try{
 const res=await fetch("/v1/operations/"+encodeURIComponent(node.dataset.operation))
 if(!res.ok){warn(await res.text());return}
 feedback.innerHTML=await res.text()
 if(res.status===202&&attempt<20)setTimeout(()=>statusCheck(attempt+1),1500)
 else if(res.status===202)warn(tr("Launch unconfirmed. Check the sessions list before retrying.","Нет подтверждения запуска. Перед повтором проверьте список сессий."))
 else load()
 }catch{warn(tr("Disconnected. Check the launch in Sessions.","Нет связи. Проверьте запуск в сессиях."))}
}
setInterval(()=>{
 if(csrf&&section()==="resources"&&!document.hidden&&!screenNode.querySelector("form:focus-within")&&!dirty.size&&!writes)load()
},10000)
start()

async function refreshQuestion(card,xhr){
 const result=new DOMParser().parseFromString(xhr.responseText,"text/html").querySelector(".result")
 const res=await fetch("/v1/view/questions?questionId="+encodeURIComponent(card.dataset.question))
 if(!res.ok)throw new Error()
 const doc=new DOMParser().parseFromString(await res.text(),"text/html")
 const fresh=doc.querySelector("[data-question]")
 if(!fresh||!card.isConnected)return
 const fields=fresh.querySelector(".compose")?.elements
 if(fields?.expectedRevision.value!==result.dataset.revision||fields.draftRevision.value!==result.dataset.draftRevision)return
 const edits=[...dirty].filter(form=>card.contains(form))
 for(const form of edits){
 const next=fresh.querySelector(form.matches(".chat")?".chat":".compose")
 if(!next||next.elements.text.type==="hidden"||next.elements.chatCandidate?.value!==form.elements.chatCandidate?.value)return
 next.elements.text.value=form.elements.text.value
 if(form.elements.correction)next.elements.correction.checked=form.elements.correction.checked
 }
 for(const form of edits){
 dirty.delete(form)
 dirty.add(fresh.querySelector(form.matches(".chat")?".chat":".compose"))
 }
 fresh.querySelector("details").open=card.querySelector("details").open
 card.replaceWith(fresh)
 htmx.process(fresh)
}
