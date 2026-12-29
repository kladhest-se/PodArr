const prefKey=k=>['Sort','Layout','Provider','Filter','Scale','Collection','Tag'].includes(k)?view+'.'+k:k
const pref=(key,fallback)=>localStorage.getItem('podarr.'+prefKey(key))||localStorage.getItem('podarr.'+key)||fallback
const remember=(k,v)=>localStorage.setItem('podarr.'+prefKey(k),v)
const choose=(k,options)=>`<select aria-label="${k}" data-option="${k}">${options.map(x=>`<option ${pref(k,options[0])===x?'selected':''}>${esc(x)}</option>`).join('')}</select>`
const control=(key,title)=>`<button data-tool="${key}">${title}</button>`
const nav=document.querySelector('nav')
const navPaths={
 Discover:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M16 8l-2.5 5.5L8 16l2.5-5.5Z',
 Home:'M2 11L12 3L22 11M5 10V21H19V10M10 21V14H14V21',
 Library:'M3 4v16M8 4v16M13 4l7 16',
 Calendar:'M3 6h18v15H3zM3 10h18M8 3v5M16 3v5',
 Statistics:'M3 3v18h18M8 16v-5M13 16V5M18 16V9',
 Wanted:'M12 3L2 21h20zM12 10v4M12 17v.3',
 Queue:'M12 3v12M7 10l5 5 5-5M3 15v6h18v-6',
 History:'M3 10a9 9 0 1 1 1 7M3 4v6h6M12 7v6l4 2',
 Settings:'M4 7h8m4 0h4M4 17h3m4 0h9M12 5h4v4h-4zM7 15h4v4H7z',
 System:'M4 4h16v13H4zM2 20h20'}
function navLink(name){
 const count=name==='Queue'?'count':name==='History'?'failedCount':''
 return `<button data-view="${name}" title="${name}" aria-label="${name}"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${navPaths[name]}"/></svg>${name}${count?`<b id="${count}"></b>`:''}</button>`
}
nav.innerHTML=`<button id="fold" aria-label="Toggle sidebar"></button>
 <small>Media</small>${['Home','Discover','Library','Calendar','Statistics','Wanted'].map(navLink).join('')}
 <small>Activity</small>${['Queue','History'].map(navLink).join('')}
 <hr>${navLink('Settings')}`
if(document.documentElement.dataset.accessMode==='protected'){
 const logout=document.createElement('button')
 logout.innerHTML='<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5"/></svg> Sign out'
 logout.onclick=async()=>{await fetch('/logout',{method:'POST'});location.reload()}
 nav.append(logout)
}
const narrowNav=matchMedia('(max-width:760px)')
function syncMenu(){
 if(narrowNav.matches)nav.setAttribute('popover','auto')
 else nav.removeAttribute('popover')
 $('navToggle').setAttribute('aria-expanded','false')
}
function closeMenu(){
 if(nav.hidePopover&&nav.matches(':popover-open'))nav.hidePopover()
}
nav.addEventListener('toggle',()=> $('navToggle').setAttribute('aria-expanded',String(nav.matches(':popover-open'))))
narrowNav.addEventListener('change',syncMenu)
syncMenu()
const scheme=matchMedia('(prefers-color-scheme:light)')
function theme(){document.body.classList.toggle('light',pref('Theme','Dark')==='Light'||pref('Theme')==='System'&&scheme.matches)}
scheme.onchange=theme;theme()
const plain=s=>{
 const decoder=document.createElement('textarea')
 decoder.innerHTML=(s||'').replace(/</g,'&lt;')
 return esc(decoder.value.replace(/<[^>]*>/g,' ').replace(/\s+/g,' ').trim())
}
const episodeList=xs=>xs.length?'<div class="panel">'+virtualRows(xs)+'</div>':'<p class="muted">No matching episodes</p>'
const recent=(a,b)=>(b.v.Date||"").localeCompare(a.v.Date||"")
function customPage(all){
 if(!['Home','History','System','Calendar','Wanted','Listen','Statistics','Discover'].includes(view))return false
 const xs=all.filter(({c,v})=>matches([c.Title,c.Tags,v.Title,v.Date].join(' '))).sort(recent)
 const today=new Date().toLocaleDateString('sv-SE')
 let html=''
 switch(view){
 case 'Home':html=dashboard(xs,today);break
 case 'Calendar':html=calendarPage(xs,today);break
 case 'Wanted':html=episodeList(xs.filter(({c,v})=>c.Monitor&&['Failed','Missing','Available'].includes(v.Status)&&v.Wanted));break
 case 'Listen':html=choose('Playlist',['Unplayed','In progress','Played'])+episodeList(xs.filter(({v})=>v.Status==='Downloaded'&&(pref('Playlist')==='Played'?v.Played:!v.Played&&(pref('Playlist')!=='In progress'||v.Position))));break
 case 'Statistics':html=statisticsPage(xs);break
 case 'System':html=systemPage();break
 case 'History':html='<div id="diagnostics" class="eventLog"><p role="status">Loading history…</p></div>';break
 }
 $('main').innerHTML=`<div class="bar"><h2>${view==='Listen'?'Library':view==='System'?'Settings · Status':view}</h2></div>${view==='Listen'?libraryTabs():''}<div class="body">${html}</div>`
 if(view==='Home'){
  const queue=document.createElement('button')
  queue.textContent='Open queue';queue.onclick=()=>go('Queue')
  $('main').querySelector('.bar').append(queue)
 }
 const host=$('diagnostics')
 if(host){
 const history=view==='History'
 api(history?'history':'health').then(data=>{
 if(!host.isConnected)return
 if(history)return historyTable(host,data)
 host.innerHTML=Object.entries(data).filter(x=>matches(x.join(' '))).map(([name,value])=>`<div class="row"><small>${esc(name)}</small><b class="grow">${esc(value)}</b></div>`).join('')||'<p class="muted">No matching diagnostics.</p>'
 }).catch(e=>{host.textContent=e.message})
 }
 return true
}
function showTools(c){
 return `<div class="actions episodeTools">${choose('Status',['All episodes','Downloaded','Downloading','Queued','Paused','Available','Missing','Failed','Expired','Unplayed','Played'])}${choose('Order',['Feed order','Newest','Oldest','Season'])}</div>`
}
function grouped(xs){
 const status=pref('Status','All episodes'),order=pref('Order')
 xs=xs.filter(({v})=>status==='All episodes'||status===v.Status||status==='Unplayed'&&!v.Played||status==='Played'&&v.Played)
 if(order==='Newest'||order==='Oldest')xs.sort((a,b)=>recent(a,b)*(order==='Newest'?1:-1))
 xs=desk.sorted(selected,xs)
 if(!xs.length)return '<p>No episodes match this search and filter.</p><button data-do="clear">Clear filters</button>'
 if(order!=='Season')return episodeList(xs)
 return [...new Set(xs.map(x=>x.v.Season))].sort((a,b)=>b-a).map(n=>{
 const key=selected+'-'+n
 const season=xs.filter(x=>x.v.Season===n),done=season.filter(x=>x.v.Played).length
 return `<details data-season="${key}" ${pref(key,done===season.length?'closed':'open')==='open'?'open':''}><summary>${n?'Season '+n:'Unnumbered'} <span class="hubSeason">${done} / ${season.length} played</span> ${coverage({Episodes:xs.filter(x=>x.v.Season===n).map(x=>x.v)})}</summary><button data-tool="season" data-season-number="${n}">Select episodes</button>${episodeList(xs.filter(x=>x.v.Season===n))}</details>`
 }).join('')
}
$('main').addEventListener('toggle',e=>{if(e.target.dataset.season)remember(e.target.dataset.season,e.target.open?'open':'closed')},true)
$('main').addEventListener('change',e=>{if(e.target.dataset.option){remember(e.target.dataset.option,e.target.value);theme();render()}})
function podcastVideoProfile(c){
 const videos=prefs.Profiles.filter(p=>p.Kind==='Video')
 return videos.find(p=>p.ID===c.VideoProfileID)||videos.find(p=>p.Name===prefs.VideoProfile)
}
function videoProfileLabel(p){
 return p.Name+' · '+(p.Height?'Up to '+p.Height+'p':'Best available')
}
function editor(c,monitorOnly=false){
 const dialog=document.createElement('dialog')
 dialog.className="side"
 document.body.append(dialog)
 dialog.innerHTML=`<form><div class="spread"><h2>${monitorOnly?"Monitor podcast":c?"Edit podcast":"Bulk edit"}</h2><button type="button" aria-label="Close">${icon("close")}</button></div><div class="drawerBody">${c?`<div class="editorCover">${art(c)}<b>${esc(c.Title)}</b></div>${monitorOnly?"":`<label>Collection<input name="Collection" value="${esc(c.Collection)}"></label><label>Display title<input name="DisplayTitle" placeholder="Use feed title" value="${esc(c.DisplayTitle)}"></label><label>Cover URL<input type="url" name="CustomArt" placeholder="Leave blank for the original cover" value="${esc(c.CustomArt)}"></label>`}`:""}${c?'':library.filter(inCurrentLibrary).map(x=>`<label><input type="checkbox" name="shows" value="${x.ID}" ${marked.has(x.ID)?"checked":""}> ${esc(x.Title)}</label><br>`).join('')}${!c||monitorOnly?`<label>Download <select name="Policy">${podPolicies.map(x=>`<option value="${x}" ${x===(c?.Policy||(c?.Monitor?'Future':'Off'))?'selected':''}>${Number(x)?'Latest '+x:x}</option>`).join('')}</select></label><p>Future queues new arrivals. Missing restores lost files. All queues the full archive.</p><label>Episodes since<input name="Criterion" type="date" value="${esc(c?.Criterion)}"></label><label>Exclude title or type<input name="Exclude" placeholder="trailer, bonus, rerun, advert" value="${esc(c?.Exclude)}"></label>`:""}${monitorOnly?"":`<label>Tags<input name="Tags" value="${esc(c?.Tags)}"></label>`}<p>Saving replaces these fields for the selected shows. Existing queue entries stay in place.</p><p role="alert"></p></div><div class="spread"><button type="button">Cancel</button><button class="primary">Apply</button></div></form>`
 const policy=dialog.querySelector('[name=Policy]'),since=dialog.querySelector('[name=Criterion]')
 if(policy){
 policy.onchange=()=>{since.disabled=since.closest('label').hidden=policy.value!=='Since';since.required=!since.disabled}
 policy.onchange()
 if(c?.Policy==='Seasons')policy.closest('label').insertAdjacentHTML('afterend','<small>Saving replaces the old season filter. Choose a podcast policy or leave downloads off.</small>')
 }
 if(c?.Kind==='Video'&&!monitorOnly){
  const field=document.createElement('label')
  field.textContent='Quality profile'
  const select=document.createElement('select')
  select.name='VideoProfileID'
  select.add(new Option('Default · '+videoProfileLabel(podcastVideoProfile({VideoProfileID:''})),''))
  for(const p of prefs.Profiles.filter(p=>p.Kind==='Video'))select.add(new Option(videoProfileLabel(p),p.ID))
  select.value=c.VideoProfileID||''
  field.append(select)
  dialog.querySelector('.editorCover').after(field)
 }
 if(c&&!monitorOnly)dialog.querySelector('.editorCover').insertAdjacentHTML('afterend','<label>Storage path<input name="Directory" value="'+esc(mediaPath(c))+'"></label><small>Use a new folder name under the current or configured root on the same share. Saving moves the whole folder.</small>')
 dialog.querySelectorAll('button[type=button]').forEach(b=>b.onclick=()=>dialog.close())
 dialog.onclose=()=>dialog.remove()
 dialog.querySelector('form').onsubmit=async e=>{e.preventDefault();const f=new FormData(e.target),IDs=c?[c.ID]:f.getAll('shows');if(!IDs.length){dialog.querySelector("[role=alert]").textContent="Select at least one podcast";return}
 if(c&&!monitorOnly){
  const path=f.get('Directory').trim()
  if(path===mediaPath(c))f.delete('Directory')
  else{
   if(!path){dialog.querySelector('[role=alert]').textContent='Enter a storage path';return}
   if(!await arrConfirm('Move folder','Move the entire folder from '+mediaPath(c)+' to '+path+'?'))return
   f.set('Directory',path)
  }
 }
 try{await api('rules',{IDs,Customize:!!c&&!monitorOnly,MonitorOnly:monitorOnly,KeepMonitoring:!!c&&!monitorOnly,...Object.fromEntries(f)});marked.clear();bulkMode=false;dialog.close();load()}catch(err){dialog.querySelector("[role=alert]").textContent=err.message}}
 dialog.showModal()
}
$('main').addEventListener('click',async e=>{
 const b=e.target.closest('[data-tool],[data-publisher]');if(!b)return
 e.stopImmediatePropagation()
 const tool=b.dataset.tool,parent=b.closest('[data-id]'),ID=parent?.dataset.id||selected,Episode=parent?.dataset.episode,c=library.find(x=>x.ID===ID)
 try{
 if(['monthBack','monthForward','date','today'].includes(tool)){
 if(tool==='date')day=b.dataset.date
 else if(tool==='today'){month=new Date();day=dateKey(month)}
 else{month=new Date(month.getFullYear(),month.getMonth()+(tool==='monthBack'?-1:1),1);day=dateKey(month).slice(0,7)===dateKey(new Date()).slice(0,7)?dateKey(new Date()):''}
 render()
 const focus=tool==='date'?`[data-date="${day}"]`:`[data-tool="${tool}"]`
 $('main').querySelector(focus)?.focus({preventScroll:true})
 return
 }
 if(tool==='connections'){
  const start=performance.now(),results=Object.entries(await api('connections'))
  for(const [name,status] of results)desk.checked(name,/^2\d\d\b/.test(status))
  if($('linkState'))updateConnectionStatus()
  return sidePanel('Connection checks · '+Math.round(performance.now()-start)+' ms',results.map(x=>x.join(' · ')).join('\n')||'No endpoints configured.',[])
 }
 if(tool==='maintenance'&&!await confirmCleanup('Run maintenance','Run now',{},'Create a daily backup if due and apply the configured backup limit.'))return
 if(tool==='duplicates')return sidePanel('Possible duplicates',(await api('duplicates')).join('\n')||'No duplicate episode URLs')
 if(tool==='importFiles')return podcastImport({dataset:{import:view}})
 if(tool==='retryAll'&&!await sidePanel('Retry failed downloads','Requeue all failed episodes across both libraries?',['Retry all']))return
 if(tool==='versions')return sidePanel('Tool versions',Object.entries(await api('versions')).map(x=>x.join(' · ')).join('\n'))
 if(tool==='restore'){
 const backups=await api('backups');if(!backups.length)return notify('No backups yet')
 const Query=await sidePanel('Restore backup','Choose a database to restore on restart. The current database will be backed up first. Media files are unchanged.',backups.reverse())
  if(Query){await api('restore',{Query});notify('Restore scheduled for next restart')}return
 }
 if(['feed','revoke','token','disable'].includes(tool)){
 const Monitor=['feed','token'].includes(tool)
 if(!await sidePanel(Monitor?'Generate access key':'Revoke access','Any previous key will stop working.',[Monitor?'Generate key':'Revoke access']))return
 const key=await api('access',{ID:ID||'',Monitor})
 if(!ID)updateConnectionStatus()
 if(key)await sidePanel('Access details',ID?'Anyone with this URL can play downloaded episodes.':'Full API access. Store this key securely.',[],ID?location.origin+'/local/rss?id='+ID+'&key='+key:key)
 else notify('Access revoked')
 return
 }
 if(tool==='discoverPodcasts')return go('Discover')
 if(tool==='browseLibrary')return go('Library')
 if(tool==='menu')return showMenu(c)
 if(tool==='podInfo')return $('podDetailsDrawer').showModal()
 if(tool==='deleteDownload'){
  const v=c.Episodes.find(x=>x.ID===Episode)
  if(!v?.Managed||!v.File)return
  if(!await arrConfirm('Delete download','Permanently delete “'+v.Title+'” from disk? The episode stays in your library.\n'+v.File))return
  await api(tool,{ID,Episode,Query:v.File})
  await load()
  notify('Download deleted')
  return
 }
 if(tool==='enqueue'){enqueue(c,c.Episodes.find(v=>v.ID===Episode));displayLine();return}
 if(tool==='season')return seasonPicker(c,+b.dataset.seasonNumber)
 if(tool==='episode')return episodeInfo(c,c.Episodes.find(x=>x.ID===Episode))
 if(tool==='prev'||tool==='next')return browseShow(tool==='prev'?-1:1)
 if(tool==='bulkMode'||tool==='unmark'){bulkMode=tool==='bulkMode'&&!bulkMode;if(!bulkMode)marked.clear();return render()}
 if(tool==='monitor')return editor(c,true)
 if(tool==='rules')return editor(c)
 if(b.dataset.publisher){
 go('Discover');$('url').value=b.dataset.publisher;return lookupPodcast()
 }
 if(tool==='move'){
 const dest=prefs[c.Kind].Root
 const choice=await sidePanel('Move podcast',c.Title+' · '+dest,['Move managed files','Future downloads only'])
 if(!choice)return
 await api('move',{ID,Monitor:choice==='Move managed files'})
 }else if(tool==='plan'){
 const plan=await api('renamePlan',{ID})
 return renameDrawer(plan,async(Selected,Folder)=>{
  try{await api('rename',{ID,Query:plan.Token,Selection:{Selected,Folder}})}
  finally{await load()}
 })
 }else if(tool==='refreshAll'){
 b.disabled=true
 const failed=[]
 for(const x of library){try{await api('refresh',{ID:x.ID})}catch(err){failed.push(x.Title+' · '+err.message)}}
 if(failed.length)await sidePanel('Refresh failures',failed.join('\n'))
 else notify('All feeds refreshed')
 }
 else if(tool==='played'){
 const {Played,Position,PlayLength}=c.Episodes.find(x=>x.ID===Episode)
 await api('progress',{ID,Episode,Monitor:!Played})
 desk.undo(Played?'Marked unplayed':'Marked played',async()=>{await api('progress',{ID,Episode,Monitor:Played,Position,PlayLength});await load()})
 }
 else{const result=await api(tool,{ID,Episode});notify(tool==='backup'?result:tool==='match'?result.length+' matched':'Saved')}
 await load()
 }catch(err){notify(err.message,'error')}
},true)
let dragging=null
$('main').ondragstart=e=>{const el=e.target.closest('.row[draggable=true]');if(el){dragging={ID:el.dataset.id,Episode:el.dataset.episode};e.dataTransfer.setData('text/plain',el.dataset.episode)}}
$('main').ondragover=e=>{if(dragging&&e.target.closest('.row[draggable=true]'))e.preventDefault()}
$('main').ondragend=()=>dragging=null
$('main').ondrop=async e=>{
 const el=e.target.closest('.row[draggable=true]')
 if(!dragging||!el)return
 e.preventDefault()
 try{await api('reorder',{...dragging,IDs:[el.dataset.id],Query:el.dataset.episode});await load()}catch(err){notify(err.message,'error')}finally{dragging=null}
}

function meter(done,total,transfer=false){
 const ratio=total?Math.min(100,100*done/total):0
 const percent=ratio>0&&ratio<0.1?'&lt;0.1':ratio<100&&ratio>99.9?'99.9':+ratio.toFixed(1)
 const complete=total>0&&done>=total
 const label=transfer?(total?percent+'%':'Size unknown'):total?`${done} of ${total} saved`:'No episodes'
 return `<span role="progressbar" aria-label="${transfer?'Download':'Episodes saved'}" ${total?`aria-valuenow="${ratio.toFixed(2)}"`:''} class="meter ${transfer?'transfer':complete?'complete':''}" style="--pct:${ratio}%"><span>${label}</span></span>`
}
function coverage(c){
 return meter(c.Episodes.filter(v=>v.Status==='Downloaded').length,c.Episodes.length)
}
function artRevision(c){
 let n=0
 for(const x of c.CustomArt||c.Art||c.DirectoryArt||'')n=(n*31+x.charCodeAt(0))|0
 return n+'-'+(c.ArtVersion||0)
}
// Use a stable palette when a publisher provides no cover or the image fails.
function coverFallback(c){
 const words=c.Title.trim().split(/\s+/)
 const initials=words.filter(w=>/[\p{L}\p{N}]/u.test(w)).slice(0,2).map(w=>Array.from(w)[0]).join('').toUpperCase()||'♫'
 let hue=0
 for(const ch of c.Title)hue=(hue*31+ch.codePointAt(0))%360
 return `<span class="coverFallback" style="--hue:${hue}">${esc(initials)}</span>`
}
function art(c,v){
 if(prefs?.HideArt)return ''
 if(!v&&desk.artwork(c.ID))return '<span class="art"><img alt="" src="'+desk.artwork(c.ID)+'">'+mediaBadge(c.Kind)+'</span>'
 const ep=v?.Art||v?.Provider==='YouTube'?'&episode='+v.ID:''
 const src=ep||c.CustomArt||c.Art||c.DirectoryArt||c.Episodes[0]?.Provider==='YouTube'?`<img loading="lazy" alt="" src="/art?id=${c.ID}${ep}&rev=${artRevision(c)}">`:''
 return `<span class="art" aria-hidden="true">${coverFallback(c)}${src}${v?'':mediaBadge(c.Kind)}</span>`
}
$('main').addEventListener('click',e=>{
 if(e.target.closest('[data-reset-filters]')){
 for(const k of ['Filter','Provider','Collection','Tag'])remember(k,'All')
 render()
 }
})
function inCurrentLibrary(c){
 return view==='Library'||c.Kind===view
}
function libraryPage(){
 const source=podcastSource
 const combined=view==="Library"
 const items=library.filter(inCurrentLibrary)
 const providers=['All',...new Set(items.map(source))]
 if(!providers.includes(pref('Provider','All')))remember('Provider','All')
 const provider=pref('Provider','All')
 const filter=pref('Filter','All')
 const groups=['All',...new Set(items.map(x=>x.Collection).filter(Boolean))]
 const tags=['All',...new Set(items.flatMap(tagNames))]
 const group=pref('Collection','All'),tag=pref('Tag','All')
 const shows=items.filter(c=>{
 if(desk.hideDone(c))return false
 if(['Recently added','Unplayed','In progress'].includes(filter)&&!desk.inGroup(c,filter))return false
 if(filter==='Favorites'&&!c.Favorite||filter==='Pinned'&&!c.Pinned)return false
 if(groups.includes(group)&&group!=='All'&&c.Collection!==group||tags.includes(tag)&&tag!=='All'&&!tagNames(c).includes(tag))return false
 if(letter&&initial(c)!==letter)return false
 if(provider!=='All'&&provider!==source(c))return false
 if(filter==='Manual'&&c.Monitor||filter==='Monitored'&&!c.Monitor)return false
 if(filter==='Complete'||filter==='Missing'){
 const full=c.Episodes.length>0&&c.Episodes.every(v=>v.Status==='Downloaded')
 if(full!==(filter==='Complete'))return false
 }
 return matches([c.Title,c.Author,c.Tags,source(c)].join(' '))
 })
 if(pref('Sort')==='Title')shows.sort((a,b)=>a.Title.localeCompare(b.Title))
 if(pref('Sort')==='Updated'){
 const latest=new Map(shows.map(c=>[c,c.Episodes.reduce((date,v)=>v.Date>date?v.Date:date,'')]))
 shows.sort((a,b)=>latest.get(b).localeCompare(latest.get(a)))
 }
 if(pref('Sort','Added')==='Added')shows.reverse().sort((a,b)=>b.Added-a.Added)
 const downloads=c=>c.Episodes.filter(v=>v.Status==='Downloaded').length
 if(pref('Sort')==='Recently played'){
  const last=new Map(shows.map(c=>[c,c.Episodes.reduce((m,v)=>Math.max(m,v.LastPlayed||0),0)]))
  shows.sort((a,b)=>last.get(b)-last.get(a))
 }
 if(pref('Sort')==='Most downloaded')shows.sort((a,b)=>downloads(b)-downloads(a))
 shows.sort((a,b)=>Number(b.Pinned)-Number(a.Pinned))
 ordered=shows.map(c=>c.ID)
 const layouts=['Grid','Posters','Overview','List','Small','Shelves']
 const layout=layouts.includes(pref('Layout'))?pref('Layout'):'Grid'
 const field=(k,opts,label=k)=>`<label>${label}${choose(k,opts)}</label>`
 const add=`<button class="primary" data-do="add">+ Add new</button>`
 const tools=`<details class="moreActions libraryMenu"><summary aria-label="Library actions" title="Library actions">•••</summary><div>
 ${items.length?control('bulkMode',bulkMode?'Done':'Bulk edit'):''}
 ${combined?control("duplicates","Duplicates"):`${control('importFiles','Match files')}<button data-do="import">Import OPML</button><a href="/opml?kind=${view}" download>Export OPML</a>`}
 </div></details>`
 const header=`<div class="bar catalogue libbar">
 <h2>${combined?'Library':view+' Podcasts'} <span class="muted">${shows.length}</span></h2>
 <div class="actions libraryActions">${bulkMode?control('bulkMode','Done'):items.length?add:''}</div>
 <div class="actions viewOptions libraryControls">
 ${items.length?field('Sort',['Added','Title','Updated','Recently played','Most downloaded']):''}
 <details class="moreActions displayMenu"><summary>Display</summary><div>${field('Layout',layouts,'View')}${desk.posterControl()}${field('Theme',['Dark','Light','System'])}</div></details>
 ${items.length?`${desk.filters([filter,provider,group,tag],`${field('Filter',['All','Recently added','Unplayed','In progress','Favorites','Pinned','Monitored','Manual','Missing','Complete'])}${field('Provider',providers)}${groups.length>1?field('Collection',groups):''}${tags.length>1?field('Tag',tags):''}`)}`:''}${tools}
 </div></div>`
 const cardList=shows.map(c=>`<article class="pod ${c.Kind==='Video'?'Video':'Audio'}" data-id="${c.ID}">
 <input ${bulkMode?"":"hidden"} class="mark" type="checkbox" aria-label="Select ${esc(c.Title)}" data-mark="${c.ID}" ${marked.has(c.ID)?'checked':''}><button class="podOpen" data-do="open">${art(c)}<span class="info"><b>${c.Pinned?"Pinned · ":""}${c.Favorite?"♥ ":""}${esc(c.Title)}</b>
 <small>${combined?c.Kind+' · ':''}<span class="arrSource" data-source="${esc(source(c))}">${esc(source(c))}</span> · <span class="badge">${c.Monitor?'Monitored':'Manual'}</span> · ${c.Episodes.filter(v=>!v.Played).length}&nbsp;unplayed${layout==='Overview'&&c.Tags?' · '+esc(c.Tags):''}</small>
 ${layout==='Overview'?`<span class="synopsis">${plain(c.Description||'')}</span><small>${esc(c.Author)}</small>`:''}
 ${metadataIndicator(c)||coverage(c)}</span></button>${prefs?.HideArt?'':desk.playLink(c)}
 <div class="quick"><button class="danger" data-do="remove" title="Remove from library" aria-label="Remove podcast">×</button><button data-tool="menu" aria-label="Podcast options">•••</button><button data-do="refresh" title="Refresh & scan" aria-label="Refresh & scan">${icon("refresh")}</button><button data-tool="rules" title="Edit podcast" aria-label="Edit podcast">${icon("edit")}</button></div></article>`)
 const cards=layout==='Shelves'?desk.shelves(shows,cardList):desk.groupCards(shows,cardList,pref('Sort')==='Title')
 $('main').innerHTML=header+libraryTabs()+`<div class="body">${items.length>=12||letter?alphabet(items):''}<div id="selectionBar" hidden></div>${cards?`<div class="shelf scale${esc(pref("Scale","Standard"))} mode${layout} ${view.toLowerCase()}">${cards}</div>`:`<div class="empty libraryEmpty"><h2>${items.length?'No matching podcasts':combined?'Add your first podcast':'Add your first '+view.toLowerCase()+' podcast'}</h2><p>${items.length?'Try another search or clear your filters.':view==='Video'?'Search YouTube channels and playlists or paste a video feed link.':'Search by name or paste a podcast feed link.'}</p>${items.length?'<button data-do="clear">Clear search and filters</button>':add}</div>`}</div>`
 selectionBar()
}

async function confirmCleanup(title,action,data,note=''){
 try{
  const files=await api('cleanupPreview',data)
  const summary=files.length?'Episodes marked for permanent deletion ('+files.length+')':'No episodes currently qualify for deletion.'
  const message=[note,summary,...files,'Eligibility can change as playback and downloads continue.'].filter(Boolean).join('\n')
  return await sidePanel(title,message,[action])
 }catch(e){notify(e.message,'error');return false}
}
function sidePanel(title,text,choices=[],value=''){
 return new Promise(resolve=>{
 const d=document.createElement('dialog')
 d.className='side'
 d.setAttribute('aria-label',title)
 d.innerHTML=`<form method="dialog"><div class="spread"><h2>${esc(title)}</h2><button aria-label="Close">${icon("close")}</button></div><div class="drawerBody"><p class="lines">${esc(text)}</p>${value?`<textarea readonly rows="4">${esc(value)}</textarea>`:''}${choices.map((x,i)=>`<button class="choice" value="${i}">${esc(x)}</button>`).join('')}</div><div class="spread"><button>${choices.length?'Cancel':'Done'}</button></div></form>`
 d.onclose=()=>{resolve(choices[d.returnValue]);d.remove()}
 document.body.append(d);d.showModal()
 })
}
function summaryStrip(items){
 return '<div class="metrics">'+items.map(([a,b])=>`<div><small>${esc(a)}</small><b>${esc(b)}</b></div>`).join('')+'</div>'
}
function queueSummary(xs){
 const running=xs.filter(x=>x.v.Status==='Downloading')
 const rate=running.reduce((n,x)=>n+x.v.Rate,0)
 const bytes=running.reduce((n,x)=>n+x.v.Received,0)
 const total=running.length&&running.every(x=>x.v.Size>0)?running.reduce((n,x)=>n+x.v.Size,0):0
 return summaryStrip([['Downloading',running.length],['Waiting',xs.filter(x=>x.v.Status==='Queued').length],['Bandwidth',(size(rate)||'0 MiB')+'/s'],['Transferred',(size(bytes)||'0 MiB')+(total?' / '+size(total):'')]])+speedGraph()
}
function related(c){
 const words=x=>new Set([x.Author,...(x.Tags||'').split(','),...x.Title.split(/\s+/).filter(w=>w.length>3&&!/^(podcast|podcasts|podd)$/i.test(w))].map(w=>w?.trim().toLowerCase()).filter(Boolean))
 const terms=words(c)
 const list=library.filter(x=>x.ID!==c.ID&&[...words(x)].some(w=>terms.has(w))).slice(0,5)
 return list.length?'<h3>Similar shows in your library</h3><div class="actions">'+list.map(x=>`<button data-do="open" data-id="${x.ID}">${esc(x.Title)}</button>`).join('')+'</div>':''
}

function elapsed(seconds){
 const t=Math.max(0,Math.floor(seconds))
 const pad=n=>String(n).padStart(2,'0')
 return (t>=3600?Math.floor(t/3600)+':':'')+pad(Math.floor(t/60)%60)+':'+pad(t%60)
}
function transferStatus(v){
 if(v.Status==='Queued'&&v.Stage)return esc(v.Stage)
 if(v.Status!=='Downloading')return esc(v.Status)
 if(v.Stage)return esc(v.Stage)+' · '+(size(v.Received)||'')
 const eta=v.Rate&&v.Size>v.Received?' · '+elapsed(Math.ceil((v.Size-v.Received)/v.Rate))+' left · '+size(v.Size-v.Received)+' remaining · Finish '+new Date(Date.now()+1000*(v.Size-v.Received)/v.Rate).toLocaleTimeString():''
 return `Downloading${meter(v.Received,v.Size,true)}<span>${size(v.Received)||'0 B'}${v.Size?' / '+size(v.Size):''}</span><small>${v.Rate?size(v.Rate)+'/s'+eta:'Starting…'}</small>`
}

// During transfers only the speed, byte counts and ETA normally change.
function downloadBadge(all){
 desk.jobs(all.filter(x=>active(x.v)).map(({v})=>({speed:v.Status==='Downloading'?v.Rate||0:0,done:v.Received||0,size:v.Size||0})))
}
function updateTransfers(next){
 const index=new Map()
 if(library.length!==next.length)return false
 for(const [i,c] of next.entries()){
 const old=library[i]
 if(c.ID!==old.ID||c.Episodes.length!==old.Episodes.length)return false
 for(const [j,v] of c.Episodes.entries()){
 const prev=old.Episodes[j]
 if(v.ID!==prev.ID||v.Status!==prev.Status)return false
 if(active(v))index.set(c.ID+'/'+v.ID,v)
 }
 }
 library=next
 downloadBadge(next.flatMap(c=>c.Episodes.map(v=>({v}))))
 for(const state of document.querySelectorAll('#main .state.Downloading, #main .state.Queued')){
 const r=state.closest('[data-episode]').dataset
 const v=index.get(r.id+'/'+r.episode)
 if(v)state.innerHTML=transferStatus(v)
 }
 if(view==='Queue'){
 const metrics=$('main').querySelector('.metrics')
 const graph=$('main').querySelector('.speedGraph');if(graph)graph.remove()
 if(metrics)metrics.outerHTML=queueSummary(next.flatMap(c=>c.Episodes.map(v=>({v}))))
 }
 return true
}
function refreshView(){
 const main=$('main')
 const top=main.scrollTop,y=scrollY
 const opened=new Set([...main.querySelectorAll('details[open]')].map(detailKey))
 const focus=document.activeElement
 const controls='button,summary,select,input,a'
 const key=el=>[el.closest('[data-id]')?.dataset.id,el.closest('[data-episode]')?.dataset.episode,el.id,el.dataset.do,el.dataset.tool,el.dataset.option,el.tagName,el.tagName==='SELECT'?'':el.textContent].join('|')
 const target=main.contains(focus)&&focus.matches(controls)?key(focus):null
 function detailKey(d){
 const row=d.closest('[data-episode]')
 return row?row.dataset.id+'/'+row.dataset.episode:d.dataset.season||d.querySelector('summary')?.textContent
 }
 render()
 for(const d of main.querySelectorAll('details'))if(opened.has(detailKey(d)))d.open=true
 if(target)[...main.querySelectorAll(controls)].find(el=>key(el)===target)?.focus({preventScroll:true})
 main.scrollTop=top
 window.scrollTo(0,y)
}
function backToList(){
 const prev=returnPage
 if(!prev)return go(view)
 go(prev.view)
 $('search').value=prev.query
 render()
 $('main').scrollTop=prev.top
 window.scrollTo(0,prev.y)
 const card=$('main').querySelector(`[data-id="${prev.id}"] [data-do=open]`)
 card?.focus({preventScroll:true})
}
document.addEventListener('keydown',e=>{
 if(e.ctrlKey||e.altKey||e.metaKey||e.isComposing||document.querySelector('dialog[open]')||!$('finder').hidden)return
 if(e.key==='/'&&!$('search').hidden&&!e.target.matches('input,textarea,select')){
 e.preventDefault();$('search').focus();$('search').select()
 }
 if(e.key==='Escape'&&e.target===$('search')){
 e.preventDefault();$('search').value='';render();$('search').blur()
 }
})

const glyphs={edit:'M4 16L16 4L20 8L8 20H4ZM14 6L18 10',refresh:'M19 9A8 8 0 1 0 20 15M19 3V9H13',prev:'M15 5L8 12L15 19',next:'M9 5L16 12L9 19',close:'M5 5L19 19M19 5L5 19',add:'M12 4V20M4 12H20',library:'M4 3V21M9 3V21M14 3L21 21',pip:'M2 4H22V20H2ZM11 11H19V17H11Z',info:'M12 2A10 10 0 1 1 11.99 2M12 11V17M12 7V8'}
function icon(k){return `<svg width="18" height="18" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"><path d="${glyphs[k]}"/></svg>`}
function iconButton(action,label,k){return `<button data-tool="${action}" title="${label}" aria-label="${label}">${icon(k)}</button>`}
const playerBar=$('player')
let stopPlayer=null,sleepUntil=0
function playEpisode(c,v,restart=null){
 if(restart===null&&v.Position>0&&!v.Played&&desk.askResume())return resumeChoice(v.Title,v.Position,start=>playEpisode(c,v,start))
 if(stopPlayer)stopPlayer()
 const video=c.Kind==='Video'
 const tag=video?'video':'audio'
 playerBar.classList.remove('arrDock','cinema');playerBar.onpointermove=playerBar.onpointerdown=playerBar.onfocusin=null
 playerBar.classList.toggle('floatingVideo',video)
 playerBar.hidden=false
 document.body.classList.add('playing')
 playerBar.innerHTML=`<section id="nowPane"></section><button id="expandPlayer" aria-expanded="false" aria-controls="nowPane">Now playing</button>${video?'':`<div class="miniArt">${art(c,v)}</div>`}<div class="track"><small>${esc(c.Title)}</small><b>${esc(v.Title)}</b></div>
 <${tag} controls playsinline preload="metadata" src="/play?id=${c.ID}&episode=${v.ID}"></${tag}>
 <div class="transport"><button id="rewind" title="Rewind 15 seconds">−15s</button><button id="advance" title="Skip 30 seconds">+30s</button>
 <select aria-label="Playback speed" id="speed">${[0.5,0.75,1,1.25,1.5,1.75,2,2.5].map(x=>`<option value="${x}">${x}×</option>`).join('')}</select>
 <select aria-label="Sleep timer" id="sleep"><option value="end">End of episode</option>${[0,5,15,30,45,60].map(n=>`<option value="${n}">${n?n+' min':'Sleep off'}</option>`).join('')}</select>
 <label><input id="autonext" type="checkbox"> Auto next</label>
 ${video&&document.pictureInPictureEnabled?`<button aria-label="Picture in picture" id="pip">${icon('pip')}</button>`:''}</div>
 <button aria-label="Close player" id="stopPlayer">${icon('close')}</button>`
 const p=playerBar.querySelector(tag)
 if(!video)arrUI.controls(p)
 desk.playing(c,v,p)
 if(video)dockVideo(playerBar,p,playerBar.querySelector('.track'),'podarr.video.')
 else{
 const progress=document.createElement('progress')
 progress.setAttribute('aria-label','Playback position');progress.value=0
 playerBar.querySelector('.track').append(progress)
 p.addEventListener('timeupdate',()=>{if(p.duration)progress.value=p.currentTime/p.duration})
 }
 setupExpanded(c,v,p)
 let last=0
 const save=(ended=false)=>{
 if(!Number.isFinite(p.duration)||!p.duration)return
 v.Position=ended?0:p.currentTime;v.PlayLength=p.duration;v.Played=ended
 return api('progress',{ID:c.ID,Episode:v.ID,Position:v.Position,PlayLength:p.duration,Monitor:ended}).catch(e=>notify(e.message,'error'))
 }
 p.volume=Number(pref('Volume','1'))
 p.onvolumechange=()=>remember('Volume',p.volume)
 $('speed').value=pref('Speed.'+c.ID,'1')
 p.defaultPlaybackRate=p.playbackRate=Number($('speed').value)
 $('speed').onchange=e=>{p.playbackRate=Number(e.target.value);remember('Speed.'+c.ID,p.playbackRate)}
 $('autonext').checked=pref('AutoNext')==='yes'
 $('autonext').onchange=e=>remember('AutoNext',e.target.checked?'yes':'no')
 $('rewind').onclick=()=>p.currentTime=Math.max(0,p.currentTime-15)
 $('advance').onclick=()=>p.currentTime=Math.min(p.duration||0,p.currentTime+30)
 if($('pip'))$('pip').onclick=async()=>{try{if(document.pictureInPictureElement)await document.exitPictureInPicture();else await p.requestPictureInPicture()}catch(e){notify(e.message,'error')}}
 if(!video)silenceControl(p,c.ID,playerBar.querySelector('.transport'))
 $('sleep').onchange=e=>{sleepUntil=e.target.value==='end'?-1:Number(e.target.value)?Date.now()+60000*Number(e.target.value):0}
 $('sleep').value=sleepUntil===-1?'end':'0'
 if(sleepUntil>0)$('sleep').add(new Option('Timer on','active',true,true))
 const timer=setInterval(()=>{if(sleepUntil>0&&Date.now()>=sleepUntil){sleepUntil=0;$('sleep').value='0';p.pause();notify('Sleep timer finished')}},1000)
 const offsets=()=>{
  const [intro,outro]=desk.skip(c.ID)
  return Number.isFinite(p.duration)&&intro>=0&&outro>=0&&intro+outro<p.duration?[intro,outro]:[0,0]
 }
 p.onloadedmetadata=()=>{
  const [intro]=offsets()
  if(!restart&&v.Position&&v.Position<p.duration)p.currentTime=v.Position
  else if(intro)p.currentTime=intro
 }
 p.onerror=()=>{if(p.isConnected)notify('Unable to play this file. Check its location and media format.','error')}
 p.ontimeupdate=()=>{
 if(!p.paused&&!p.seeking&&p.duration>p.currentTime){
  const outro=offsets()[1]
  if(outro&&p.currentTime>=p.duration-outro){p.currentTime=p.duration;return}
 }
 if(!p.paused&&Date.now()-last>15000){last=Date.now();save()}}
 p.onpause=()=>{if(!p.ended)save()?.then(()=>load())}
 p.onended=async()=>{
 await save(true);await load()
 if(!p.isConnected)return
 if(sleepUntil===-1){sleepUntil=0;$('sleep').value='0';notify('Sleep timer finished');return}
 const queued=upNext.map(queuedTrack).find(Boolean)
 if(queued)return desk.countdown(p,queued.Title,advanceLine)
 if(!$('autonext').checked)return
 const show=library.find(x=>x.ID===c.ID)
 if(!show)return
 const next=show.Episodes.slice(show.Episodes.findIndex(x=>x.ID===v.ID)+1).find(x=>x.Status==='Downloaded'&&!x.Played)
 if(next)desk.countdown(p,next.Title,()=>playEpisode(show,next))
 }
 stopPlayer=()=>{
 p.releaseSilence?.();clearInterval(timer);p.onpause=null;p.ontimeupdate=null
 if(!p.ended&&!p.paused)save()?.then(()=>load())
 p.pause();if(navigator.mediaSession){navigator.mediaSession.metadata=null;for(const k of ['play','pause','seekbackward','seekforward','nexttrack'])try{navigator.mediaSession.setActionHandler(k,null)}catch{}}
 playerBar.replaceChildren();playerBar.hidden=true;document.body.classList.remove('playing');stopPlayer=null
 }
 $('stopPlayer').onclick=()=>{sleepUntil=0;playerBar.classList.remove('expanded');stopPlayer()}
 p.play().catch(()=>{if(p.isConnected)notify('Press Play to start. If playback fails, check browser format support.','warning')})
}
function episodeInfo(c,v){
 const d=document.createElement('dialog')
 d.className='side'
 d.innerHTML=`<form method="dialog"><div class="spread"><h2>Episode details</h2><button aria-label="Close">${icon('close')}</button></div><div class="drawerBody"><div class="editorCover">${art(c,v)}<div><small>${esc(c.Title)}</small><h2>${esc(v.Title)}</h2></div></div><p>${esc([episodeSource(c,v),v.Date,v.Duration,v.Type,v.Status,v.Status==='Downloaded'?desk.stats(v):size(v.Size),v.Season?'Season '+v.Season:'',v.Episode?'Episode '+v.Episode:''].filter(Boolean).join(' · '))}</p><p>${desk.rich(v.Description)||'No description supplied.'}</p><code>${esc(v.File)}</code>${[v.Transcript,v.Chapters].map((x,i)=>/^https:\/\//i.test(x)?`<p><a rel="noopener noreferrer" target="_blank" href="${esc(x)}">${i?'Chapters':'Transcript'}</a></p>`:'').join('')}</div><div class="spread"><button>Done</button>${v.Status==='Downloaded'?'<button value="play" class="primary">Play episode</button>':''}</div></form>`
 if(['Available','Failed','Missing','Expired'].includes(v.Status)){
 const choices=c.Kind==='Audio'?[96,128,192,256]:v.Provider?[360,480,720,1080]:[]
 if(choices.length)d.querySelector('.drawerBody').insertAdjacentHTML('beforeend',`<label>${c.Kind==='Audio'?'Audio format':'Maximum resolution'} <select id="quality"><option value="0">${esc(c.Kind==='Audio'?prefs.Convert?prefs.Convert.toUpperCase()+' · '+(prefs.Bitrate||160)+' kbps':'Original':videoProfileLabel(podcastVideoProfile(c)))} (default)</option>${choices.map(n=>`<option value="${n}">${n}${c.Kind==='Audio'?' kbps · '+(prefs.Convert||'MP3').toUpperCase():'p maximum'}</option>`).join('')}</select></label>`)
 d.querySelector('.spread:last-child').insertAdjacentHTML('beforeend','<button class="primary" value="download">Download</button>')
 }
 const earlier=c.Episodes.filter(x=>x.Date&&x.Date<v.Date&&!x.Played).length
 if(earlier)d.querySelector('.drawerBody').insertAdjacentHTML('beforeend','<button value="previous">Mark '+earlier+' earlier episodes played</button>')
 desk.neighbors(c,v,d.querySelector('.drawerBody'),item=>{d.close();episodeInfo(c,item)})
 d.onclose=async()=>{d.remove();if(d.returnValue==='play')playEpisode(c,v)
 if(d.returnValue==='previous'&&await arrConfirm('Mark played','Mark '+earlier+' earlier episodes played? This may sync to connected servers.'))try{await api('previous',{ID:c.ID,Episode:v.ID});await load()}catch(e){notify(e.message,'error')}
 if(d.returnValue==='download')try{await api('download',{ID:c.ID,Episode:v.ID,Quality:Number(d.querySelector('#quality')?.value||0)});await load()}catch(e){notify(e.message,'error')}}
 document.body.append(d);d.showModal()
}
let ordered=[],letter='',marked=new Set()
function browseShow(dir){
 const ids=ordered.includes(selected)?ordered:library.filter(inCurrentLibrary).map(x=>x.ID)
 if(ids.length<2)return notify('No other podcasts in this view')
 go(view,ids[(ids.indexOf(selected)+dir+ids.length)%ids.length])
}
function alphabet(items){return desk.alphabet(items,letter)}
function initial(c){return desk.letter(c.Title)}
let bulkMode=false
function selectionBar(){
 const bar=$('selectionBar')
 if(!bar)return
 bar.hidden=!marked.size
 bar.innerHTML=`<b>${marked.size} selected</b>${control('rules','Edit selected')}${control('unmark','Clear')}`
}
$('main').addEventListener('change',e=>{
 const id=e.target.dataset.mark
 if(!id)return
 if(e.target.checked)marked.add(id);else marked.delete(id)
 selectionBar()
})

function rail(label,xs){
 if(!xs.length)return ''
 return `<h3>${label}</h3><div class="rail">${xs.slice(0,20).map(({c,v})=>`<button class="${c.Kind==='Video'?'wideCard':''}" title="${esc(v.Title)}" data-id="${c.ID}" data-episode="${v.ID}" data-do="${v.Status==='Downloaded'?'Play':'open'}">${art(c,v)}<small>${esc(c.Title)}</small><b>${esc(v.Title)}</b>${v.Played?'':desk.remaining(v.Position,v.PlayLength)}</button>`).join('')}</div>`
}
function dashboard(xs,today){
 if(!library.length)return `<div class="empty libraryEmpty"><h2>Start your library</h2><p>Search for a podcast or paste a feed link to follow your first show.</p><button class="primary" data-tool="discoverPodcasts">Find a podcast</button></div>`
 if(!xs.length&&$('search').value)return '<div class="empty"><h2>No matching episodes</h2><button data-do="clear">Clear search</button></div>'
 const transfers=xs.filter(x=>active(x.v))
 const upcoming=xs.filter(x=>x.v.Date>today&&x.v.Date.length===10).reverse().slice(0,5)
 const saved=xs.filter(x=>x.v.Status==='Downloaded')
 const storage=k=>size(saved.reduce((n,x)=>n+(x.c.Kind===k?x.v.Size:0),0))||'0 B'
 const seenResume=new Set()
 const resume=saved.filter(x=>x.v.Position&&!x.v.Played).sort((a,b)=>b.v.LastPlayed-a.v.LastPlayed).filter(x=>!seenResume.has(x.c.ID)&&seenResume.add(x.c.ID))
 const added=($('search').value?[...new Set(xs.map(x=>x.c))]:[...library]).sort((a,b)=>b.Added-a.Added)
 return desk.home({
 'Library and storage':summaryStrip([['Podcasts',$('search').value?added.length:library.length],['Audio storage',storage('Audio')],['Video storage',storage('Video')],['In queue',transfers.length]]),
 'Continue listening':rail('Continue listening',resume.filter(x=>x.c.Kind==='Audio')),
 'Continue watching':rail('Continue watching',resume.filter(x=>x.c.Kind==='Video')),
 'Active downloads':transfers.length?'<h3>Active downloads</h3><div data-total-rate>'+desk.total()+'</div>'+episodeList(transfers.slice(0,5)):'',
 'Recently added':'<h3>Recently added</h3><div class="rail">'+added.slice(0,12).map(c=>`<button class="${c.Kind==='Video'?'wideCard':''}" data-id="${c.ID}" data-do="open">${art(c)}<b>${esc(c.Title)}</b></button>`).join('')+'</div>',
 'Recently downloaded':rail('Recently downloaded',saved.sort((a,b)=>b.v.Managed-a.v.Managed)),
 'Recently published':rail('Recently published',xs.filter(x=>x.v.Date&&x.v.Date<=today)),
 'Upcoming releases':upcoming.length?'<h3>Upcoming releases</h3>'+episodeList(upcoming):''
 },arrUI.greeting(added.length,'podcast',resume.length))
}
let month=new Date(),day=month.toLocaleDateString('sv-SE')
const dateKey=d=>d.toLocaleDateString('sv-SE')
function calendarPage(xs,today){
 const groups=new Map()
 for(const x of xs){if(!x.v.Date)continue;if(!groups.has(x.v.Date))groups.set(x.v.Date,[]);groups.get(x.v.Date).push(x)}
 const select=choose('CalendarMode',['Month','Agenda']).replace('aria-label="CalendarMode"','aria-label="Calendar view"')
 if(pref('CalendarMode')==='Agenda')return '<div class="spread calendarTools"><h2>All releases</h2>'+select+'</div>'+([...groups].map(([d,list])=>'<h3>'+esc(d)+'</h3>'+episodeList(list)).join('')||'<p>No dated episodes in this library.</p>')
 const y=month.getFullYear(),m=month.getMonth()
 const start=(new Date(y,m,1).getDay()+6)%7
 let html=`<div class="spread calendarTools"><h2>${month.toLocaleString('en',{month:'long',year:'numeric'})}</h2><div class="actions">${iconButton('monthBack','Previous month','prev')}${control('today','Today')}${iconButton('monthForward','Next month','next')}${select}</div></div><div class="month">${['Mon','Tue','Wed','Thu','Fri','Sat','Sun'].map(x=>'<small>'+x+'</small>').join('')}`
 for(let i=1;i<=new Date(y,m+1,0).getDate();i++){
 const date=dateKey(new Date(y,m,i)),list=groups.get(date)||[]
 html+=`<button data-tool="date" data-date="${date}" aria-label="${date}, ${list.length} ${list.length===1?'episode':'episodes'}" ${date===today?'aria-current="date"':''} aria-pressed="${day===date}" class="${date===today?'today':''}" style="${i===1?'grid-column:'+(start+1):''}"><span>${i}</span>${list.length?`<b>${list.length}</b><small>${esc(list[0].c.Title)}</small>`:''}</button>`
 }
 const list=groups.get(day)||[]
 const label=day?new Date(day+'T12:00:00').toLocaleDateString('en',{weekday:'long',month:'long',day:'numeric'}):'Select a day to see episodes'
 return html+`</div><div class="dateSummary" aria-live="polite">${label}${day?`<small>${list.length} ${list.length===1?'episode':'episodes'}</small>`:''}</div>`+(list.length?episodeList(list):'')
}
const speeds=[]
function speedGraph(){
 if(!speeds.length)return ''
 const peak=Math.max(1,...speeds)
 return `<div class="speedGraph"><small>Recent bandwidth · peak ${size(peak)}/s</small><svg role="img" aria-label="Recent download speed" viewBox="0 0 300 44" preserveAspectRatio="none">${speeds.map((n,i)=>`<rect x="${i*5}" y="${43-42*n/peak}" width="4" height="${1+42*n/peak}" rx="1"/>`).join('')}</svg></div>`
}
function sampleSpeed(items){
 const rate=items.reduce((sum,c)=>sum+c.Episodes.reduce((n,v)=>n+(v.Status==='Downloading'?v.Rate:0),0),0)
 if(rate||speeds.length){speeds.push(rate);if(speeds.length>60)speeds.shift()}
}
new ResizeObserver(()=>document.body.style.setProperty('--playerHeight',(playerBar.matches('.expanded,.floatingVideo')?0:playerBar.offsetHeight)+'px')).observe(playerBar)
$('close').innerHTML=icon('close')
$('libraryBack').innerHTML=icon('prev')+' Library'

const pagePositions=new Map()
try{for(const [id,value] of JSON.parse(localStorage.getItem('podarr.positions')||'[]'))pagePositions.set(id,value)}catch{}
window.addEventListener('pagehide',()=>{if($('finder').hidden)trackPage()})
function trackPage(){
 const main=$('main')
 pagePositions.set(view+selected,{top:main.scrollTop,y:scrollY,open:[...main.querySelectorAll('details[open]')].map(x=>x.closest('[data-episode]')?.dataset.episode||x.className).filter(Boolean)})
 try{localStorage.setItem('podarr.positions',JSON.stringify([...pagePositions].slice(-60)))}catch{}
}
function restorePage(){
 const state=pagePositions.get(view+selected)
 if(!state)return
 for(const d of $('main').querySelectorAll('details'))if(state.open.includes(d.closest('[data-episode]')?.dataset.episode||d.className))d.open=true
 $('main').scrollTop=state.top;window.scrollTo(0,state.y)
}
function compactNav(){
 document.body.classList.toggle('slim',pref('Slim')==='yes')
 $('fold').setAttribute('aria-expanded',String(pref('Slim')!=='yes'))
 $('fold').innerHTML=icon(pref('Slim')==='yes'?'next':'prev')
}
$('fold').onclick=()=>{remember('Slim',pref('Slim')==='yes'?'no':'yes');compactNav()}
compactNav()

async function showMenu(c){
 const choices=[c.Favorite?'Remove favorite':'Add favorite',c.Pinned?'Unpin':'Pin to top','Edit podcast','Refresh feed','Recover artwork','Remove podcast…']
 const result=await sidePanel(c.Title,mediaPath(c),choices)
 if(!result)return
 const action=['favorite','pin','rules','refresh','recoverArt','remove'][choices.indexOf(result)]
 if(action==='remove'&&!await arrConfirm('Remove podcast','Remove '+c.Title+' and its queued episodes? Downloaded files stay on disk.'))return
 if(action==='rules')return editor(c)
 try{await api(action,{ID:c.ID});await load()}catch(e){notify(e.message,'error')}
}
$('main').addEventListener('contextmenu',e=>{
 const card=e.target.closest('.pod')
 if(card){e.preventDefault();showMenu(library.find(x=>x.ID===card.dataset.id))}
})
const tagNames=c=>(c.Tags||'').split(',').map(x=>x.trim()).filter(Boolean)
function feedStatus(c){
 if(c.InitialScan)return ""
 const next=c.NextCheck?new Date(c.NextCheck*1000).toLocaleString():'Pending'
 return `<small class="feedStatus">Last successful check · ${c.Refreshed?new Date(c.Refreshed*1000).toLocaleString():'Unknown'} · Next · ${next}${c.RedirectHost?' · Redirected to '+esc(c.RedirectHost):''}${c.RefreshFailed?' · Refresh failed, check the source and retry':''}</small>`
}
function statisticsPage(xs){
 const counts=kind=>{
 const group=xs.filter(x=>x.c.Kind===kind),saved=group.filter(x=>x.v.Status==='Downloaded')
 return {shows:$('search').value?new Set(group.map(x=>x.c.ID)).size:library.filter(c=>c.Kind===kind).length,
 episodes:group.length,saved:saved.length,played:group.filter(x=>x.v.Played).length,bytes:saved.reduce((n,x)=>n+x.v.Size,0)}
 }
 const audio=counts('Audio'),video=counts('Video')
 const total=audio.bytes+video.bytes
 const rows=[['Podcasts','shows'],['Episodes','episodes'],['Downloaded','saved'],['Played','played']]
 const format=n=>n.toLocaleString()
 return `<div class="statsPage">${arrUI.insights(xs,true)}<h3>Episodes last played</h3><p>${[1,7,30].map(n=>n+' day'+(n===1?'':'s')+' · '+xs.filter(x=>x.v.LastPlayed>Date.now()/1000-n*86400).length).join(' &nbsp; / &nbsp; ')}</p>
 <section class="panel storageChart"><h2>Download storage</h2><strong>${size(total)||'0 B'}</strong>
 <div class="storageTrack" aria-hidden="true">${total?`<span style="width:${100*audio.bytes/total}%"></span>`:''}</div>
 <div class="storageKey"><span>Audio <b>${size(audio.bytes)||'0 B'}</b></span><span>Video <b>${size(video.bytes)||'0 B'}</b></span></div></section>
 <section class="panel"><table aria-label="Podcast statistics"><thead><tr><th>Library</th><th>Audio</th><th>Video</th><th>Total</th></tr></thead>
 <tbody>${rows.map(([label,k])=>`<tr><th scope="row">${label}</th><td>${format(audio[k])}</td><td>${format(video[k])}</td><td>${format(audio[k]+video[k])}</td></tr>`).join('')}</tbody></table></section>
 </div>`
}
function systemPage(){
 const groups=[
 ['Library',control('scanAll','Scan library')+control('refreshAll','Refresh feeds')+control('duplicates','Duplicate episodes')],
 ['Maintenance',control('backup','Back up database')+control('restore','Restore backup')+control('maintenance','Run maintenance')],
 ['Connections',control('connections','Test connections')+control('token','Create API key')+control('disable','Revoke API key')]
 ]
 return `<div class="systemHeading spread"><b>PodArr 0.1-0088</b><button data-reports>Library activity</button><button data-cache-tools>Cache</button><button data-audit-disk>Check files</button><button data-health>Live health</button></div>
 <div class="systemTools">${groups.map(([label,tools])=>`<section class="panel"><h2>${label}</h2><div class="actions">${tools}</div></section>`).join('')}</div>
 <h2 class="diagnosticTitle">Diagnostics</h2><div class="panel diagnostics" id="diagnostics">Checking system…</div>`
}

const historyFilters={}
function historyTable(host,events){
 const records=events.map(([stamp,name,message])=>{
 const action=/refresh/i.test(message)?'Refresh':/^(Downloaded|Failed|Paused|Queued|Expired)/.test(message)?'Transfer':'Other'
 const status=message.match(/^(Refresh failed|Notification failed|Import skipped|Old copy retained|Expired by retention|[^ ]+)/)?.[0]||'Other'
 const severity=/failed|error/i.test(message)?'Error':'Info'
 return {stamp,name,message,status,action,severity}
 })
 const select=(key,label,options)=>`<label>${label}<select data-filter="${key}"><option value="">All</option>${options.map(([value,title])=>`<option value="${esc(value)}">${esc(title)}</option>`).join('')}</select></label>`
 const choices=values=>values.map(v=>[v,v])
 host.innerHTML=`<div class="historyTools">
 ${select('pod','Podcast',library.map(c=>[c.OriginalTitle||c.Title,c.Title]))}
 ${select('action','Action',choices(['Transfer','Refresh','Other']))}
 ${select('status','Status',choices([...new Set(records.map(x=>x.status))].sort()))}
 <label>Date (UTC)<input type="date" data-filter="date"></label>
 ${select('severity','Severity',choices(['Info','Error']))}
 </div><div class="eventCount spread"><small role="status"></small><button>Clear filters</button></div><div class="eventDays"></div>`
 const fields=Array.from(host.querySelectorAll('[data-filter]'))
 for(const field of fields){
 const value=historyFilters[field.dataset.filter]||''
 field.value=value
 if(field.selectedIndex===-1)field.value=''
 }
 function draw(){
 for(const field of fields)historyFilters[field.dataset.filter]=field.value
 const {pod,action,status,date,severity}=historyFilters
 const filtered=records.filter(x=>(!pod||x.name===pod||x.name.startsWith(pod+' · '))&&(!action||action===x.action)&&(!status||x.status===status)&&(!severity||severity===x.severity)&&x.stamp.startsWith(date)&&matches([x.stamp,x.name,x.message].join(' ')))
 host.querySelector('.eventCount small').textContent=filtered.length+' of '+records.length+' events'
 host.querySelector('.eventCount button').disabled=!fields.some(f=>f.value)&&!$('search').value
 let lastDay=''
 host.lastElementChild.innerHTML=filtered.map(x=>{
 const d=x.stamp.slice(0,10),title=d!==lastDay?`<h3>${esc(d)} · UTC</h3>`:''
 lastDay=d
 const tone=x.severity==='Error'?'error':/^(Downloaded|Refreshed)$/.test(x.status)?'success':'neutral'
 return title+`<details><summary><time>${esc(x.stamp.slice(11))}</time><span>${esc(x.name)}</span><b class="${tone}">${esc(x.status)}</b></summary><p>${esc(x.message)}</p></details>`
 }).join('')||`<p class="muted">${records.length?'No matching events.':'No events recorded yet.'}</p>`
 }
 host.onchange=draw
 host.querySelector('.eventCount button').onclick=()=>{fields.forEach(f=>f.value='');$('search').value='';draw()}
 draw()
}

let upNext=JSON.parse(pref('UpNext','[]'))
function saveLine(){remember('UpNext',JSON.stringify(upNext))}
function queuedShow(x){return library.find(c=>c.ID===x.show)}
function queuedTrack(x){return queuedShow(x)?.Episodes.find(v=>v.ID===x.id&&v.Status==='Downloaded')}
function enqueue(c,v){
 upNext.push({show:c.ID,id:v.ID});saveLine();notify('Added to Up next','success')
}
function advanceLine(){
 while(upNext.length){
 const x=upNext.shift(),v=queuedTrack(x);saveLine()
 if(v){playEpisode(queuedShow(x),v);return true}
 }
 return false
}
function displayLine(){
 const box=$('playlist')
 if(!box)return
 upNext=upNext.filter(queuedTrack);saveLine()
 const saved=JSON.parse(pref('SavedLists','[]')),bar=$('savedLists')
 const persist=()=>{remember('SavedLists',JSON.stringify(saved));displayLine()}
 const button=(name,action)=>{const b=document.createElement('button');b.textContent=name;b.onclick=action;bar.append(b);return b}
 bar.replaceChildren()
 button('Save playlist',()=>{const name=prompt('Playlist name')?.trim();if(name){saved.push({name,items:upNext.slice()});persist()}}).disabled=!upNext.length
 saved.forEach(({name,items},i)=>{
  button('Append '+name,()=>{const available=items.filter(queuedTrack);upNext.push(...available);displayLine();notify(available.length+' added to Up next')})
  button('×',async()=>{if(await arrConfirm('Remove playlist','Remove saved playlist '+name+'?')){saved.splice(i,1);persist()}}).setAttribute('aria-label','Remove '+name)
 })
 box.innerHTML=upNext.map((x,i)=>`<div draggable="true" data-index="${i}" class="row"><button data-move="play" class="grow">${esc(queuedTrack(x).Title)}</button>${i?'<button data-move="up">Move up</button>':''}<button data-move="remove">Remove</button></div>`).join('')||'<p>Use <b>Queue next</b> on a downloaded episode to add it here.</p>'
 let from
 box.ondragstart=e=>{from=+e.target.closest('[data-index]').dataset.index;e.dataTransfer.setData('text/plain',String(from))}
 box.ondragover=e=>e.preventDefault()
 box.ondrop=e=>{e.preventDefault();const el=e.target.closest('[data-index]');if(el&&Number.isInteger(from)){upNext.splice(+el.dataset.index,0,upNext.splice(from,1)[0]);displayLine()}}
 box.onclick=e=>{
 const b=e.target.closest('button');if(!b)return
 const i=+b.parentElement.dataset.index,x=upNext.splice(i,1)[0]
 if(b.dataset.move==='play'){saveLine();playEpisode(queuedShow(x),queuedTrack(x));return}
 if(b.dataset.move==='up')upNext.splice(Math.max(0,i-1),0,x)
 displayLine()
 }
}
function setupExpanded(c,v,p){
 const pane=$('nowPane')
 pane.innerHTML=`<div class="nowGrid">
 <div class="currentTrack">${art(c,v)}<div class="nowCaption"><small>${esc(c.Title)}</small><h2>${esc(v.Title)}</h2></div>
 ${v.Chapters||v.Transcript?`<div class="actions">${v.Chapters?'<button data-read="Chapters">Chapters</button>':''}${v.Transcript?'<button data-read="Transcript">Transcript</button>':''}</div>`:''}
 <div id="reading"></div></div>
 <div class="playQueue"><h2>Up next</h2><div id="savedLists" class="auditBar"></div><div id="playlist"></div>
 ${v.Description?`<section class="nowNotes"><h2>Show notes</h2>${desk.rich(v.Description)}</section>`:''}</div></div>`
 const toggle=$('expandPlayer')
 const sync=()=>{
 const expanded=playerBar.classList.contains('expanded')
 toggle.textContent=expanded?'Minimize':'Now playing'
 toggle.setAttribute('aria-expanded',expanded)
 }
 sync()
 toggle.onclick=()=>{
 const expanded=playerBar.classList.toggle('expanded')
 if(expanded&&$('notice').dataset.kind==='success')$('notice').textContent=''
 sync();displayLine()
 }
 displayLine()
 for(const b of pane.querySelectorAll('[data-read]'))b.onclick=async()=>{
 const box=$('reading'),Kind=b.dataset.read
 box.textContent='Loading…'
 try{
 const text=await api('material',{ID:c.ID,Episode:v.ID,Kind})
 if(Kind==='Transcript'){
 try{const doc=JSON.parse(text);box.textContent=doc.segments?.map(x=>x.body||x.text).join('\n')||text}catch{box.textContent=text.replace(/<[^>]*>/g,' ')}
 }else{
 const list=JSON.parse(text).chapters
 box.innerHTML=list.filter(x=>Number.isFinite(x.startTime)).map(x=>`<button data-seek="${x.startTime}">${elapsed(x.startTime)} · ${esc(x.title)}</button>`).join('')||'No timed chapters.'
 box.onclick=e=>{if(e.target.dataset.seek)p.currentTime=+e.target.dataset.seek}
 }
 }catch{box.textContent='Unable to display this file. Open the publisher link in episode details.'}
 }
 if(navigator.mediaSession){
 navigator.mediaSession.metadata=new MediaMetadata({title:v.Title,artist:c.Title})
 for(const [name,fn] of Object.entries({play:()=>p.play(),pause:()=>p.pause(),seekbackward:()=>$('rewind').click(),seekforward:()=>$('advance').click(),nexttrack:advanceLine})){
 try{navigator.mediaSession.setActionHandler(name,fn)}catch{}
 }
 }
}
document.addEventListener('keydown',e=>{
 const p=playerBar.querySelector('audio,video')
 if(!p||e.ctrlKey||e.altKey||e.metaKey||document.querySelector('dialog[open]')||e.target.matches('input,textarea,button,select,summary,[contenteditable]'))return
 if(e.key===' '){e.preventDefault();p.paused?p.play():p.pause()}
 if(e.key==='ArrowLeft')$('rewind').click()
 if(e.key==='ArrowRight')$('advance').click()
})

function recentTerms(){return JSON.parse(pref('Terms','[]'))}
function rememberTerm(q){
 if(!q||linkQuery()||$('directory').value==='Charts')return
 if(view==='Discover')sessionStorage.setItem('podarr.lastQuery',q)
 remember('Terms',JSON.stringify([q,...recentTerms().filter(x=>x!==q)].slice(0,8)))
}
const podcastHosts={
 'sr.se':'SR','sverigesradio.se':'SR','podme.com':'Podme','podme.se':'Podme',
 'acast.com':'Acast','acastcdn.com':'Acast','podspace.io':'Podspace',
 'spotify.com':'Spotify','anchor.fm':'Spotify','megaphone.fm':'Megaphone',
 'omny.fm':'Omny Studio','podbean.com':'Podbean','libsyn.com':'Libsyn',
 'simplecast.com':'Simplecast','buzzsprout.com':'Buzzsprout','transistor.fm':'Transistor',
 'spreaker.com':'Spreaker','soundcloud.com':'SoundCloud','twit.tv':'TWiT',
 'yle.fi':'Yle','nrk.no':'NRK','dr.dk':'DR','bbc.co.uk':'BBC',
 'youtube.com':'YouTube','youtu.be':'YouTube','vimeo.com':'Vimeo'
}
function hostedBy(raw){
 if(!raw)return ''
 try{
  const url=new URL(raw)
  if(!['http:','https:'].includes(url.protocol))return ''
  const host=url.hostname.replace(/\.$/,'').split('.')
  for(let i=0;i<host.length-1;i++){
   const name=podcastHosts[host.slice(i).join('.')]
   if(name)return name
  }
 }catch{}
 return ''
}
function podcastSource(c){
 const first=c.Episodes?.[0]
 return first?.Provider||hostedBy(c.Source)||hostedBy(first?.URL)||'RSS'
}
function episodeSource(c,v){
 return v.Provider||hostedBy(v.URL)||hostedBy(c.Source)||'RSS'
}
function sourceLabel(h){
 try{
 const host=new URL(h.FeedURL).hostname
 if(/(^|\.)youtube\.com$/.test(host))return ''
 if(/(^|\.)(twit\.tv|sverigesradio\.se|sr\.se|yle\.fi|nasa\.gov)$/.test(host))return 'Publisher feed · '+host
 return (hostedBy(h.FeedURL)||'RSS')+' · '+host
 }catch{return ''}
}
function discoverShelves(){
 const area=document.createElement('div')
 $('explore').prepend(area)
 const chips=document.createElement('div')
 chips.className='actions arrChips'
 $('explore').prepend(chips)
 const terms=recentTerms()
 chips.innerHTML=terms.map(t=>`<button data-author="${esc(t)}">${esc(t)}</button>`).join('')
 for(const [i,b] of [...chips.children].entries()){
  const remove=document.createElement('button');remove.textContent='×';remove.type='button';remove.setAttribute('aria-label','Forget '+terms[i]);b.after(remove)
  remove.onclick=()=>{remember('Terms',JSON.stringify(recentTerms().filter(x=>x!==terms[i])));remove.remove();b.remove();for(const option of $('suggestions').options)if(option.value===terms[i])option.remove()}
 }
 if(terms.length){
 const clear=document.createElement('button');clear.textContent='Clear recent searches';clear.onclick=()=>{remember('Terms','[]');chips.remove()};chips.append(clear)
 }
 const country=$('country').value
 const categories=[['Top podcasts',''],['Technology','1318'],['Comedy','1303'],
  ...Array.from($('genre').options).filter(o=>o.value&&!['1318','1303'].includes(o.value)).map(o=>[o.text,o.value])]
 if(prefs.NoApple)categories.length=0
 const interests=prefs.NoApple?[]:arrUI.interests($('explore'),'podarr',categories.slice(1).map(x=>x[0]),()=>refreshDiscovery())
 const priority=label=>interests.includes(label)?interests.indexOf(label):99
 categories.sort((a,b)=>priority(a[0])-priority(b[0]))
 const more=document.createElement('button')
 more.type='button';more.textContent='Discover more categories'
 area.after(more)
 const cache=new Map()
 const status=document.createElement('div')
 status.setAttribute('role','status')
 status.className='discoverProgress'
 area.before(status)
 const failures=new Set()
 let pending=0
 const progress=()=>{
  status.hidden=!pending&&!failures.size
  status.classList.toggle('fetching',pending>0)
  status.textContent=[pending?'Loading recommendations…':'',failures.size?'Unavailable · '+[...failures].join(', '):''].filter(Boolean).join(' ')
 }
 const draw=()=>{
  if(!area.isConnected)return
  const offsets=new Map([...area.querySelectorAll('.rail')].map(r=>[r.dataset.label,{left:r.scrollLeft,count:r.childElementCount}]))
  area.replaceChildren()
  chips.querySelectorAll('[data-jump]').forEach(b=>b.remove())
  const seen=new Set()
  function shelf(label,hits,feature=false){
   const fresh=newPodcasts(hits).filter(hit=>{
    const key=hit.CollectionID||discoveryFeed(hit.FeedURL)
    if(seen.has(key))return false
    seen.add(key);return true
   })
   if(!fresh.length)return
   const section=area.appendChild(document.createElement('section'))
   section.innerHTML=`<div class="shelfTitle"><h3>${esc(label)}${label==='Video podcasts'?'':' · '+esc(country)}</h3></div><div class="rail"></div>`
   const host=section.lastElementChild
   host.dataset.label=label
   const jump=chips.appendChild(document.createElement('button'))
   jump.type='button';jump.dataset.jump='';jump.textContent=label
   jump.onclick=()=>{section.scrollIntoView({block:'start'});host.querySelector('button')?.focus({preventScroll:true})}
   if(feature&&fresh.length>1&&fresh[0].ArtworkURL100){
    const hit=fresh.shift()
    arrUI.feature(area,{click:()=>drawer(hit)},hit.CollectionName,hit.ArtistName,hit.ArtworkURL100.replace('100x100','600x600'))
    area.querySelector('.arrFeature small')?.insertAdjacentHTML('beforeend',' '+mediaBadge(hitKind(hit)))
   }
   arrUI.shelf(host,label)
   arrUI.discoveryPage(host,label,fresh,hit=>{
    if(existing(hit))return
    const b=host.appendChild(document.createElement('button'))
    b.type='button'
    b.innerHTML=`<span class="art">${coverFallback({Title:hit.CollectionName||""})}${hit.ArtworkURL100?`<img loading="lazy" referrerpolicy="no-referrer" alt="" src="${esc(hit.ArtworkURL100.replace('100x100','300x300'))}">`:''}${mediaBadge(hitKind(hit))}</span><b>${esc(hit.CollectionName)}</b><small>${esc(hit.ArtistName)}</small>`
    b.onclick=()=>drawer(hit)
   },12,offsets.get(label)?.count)
   host.scrollLeft=offsets.get(label)?.left||0
  }
  shelf('Video podcasts',[...(cache.get('YouTube')||[]),...(cache.get('Featured')||[])])
  for(const label of interests)shelf(label,cache.get(label),!area.querySelector('.arrFeature'))
  const top=newPodcasts(cache.get('Top podcasts'))
  const publishers=new Set(library.map(c=>publisherKey(c.Author)).filter(Boolean))
  const rising=top.filter(h=>/↑/.test(h.Source))
  const related=top.filter(h=>publishers.has(publisherKey(h.ArtistName)))
  const extra=new Set([...rising,...related].slice(0,Math.min(12,Math.max(0,top.length-8))))
  shelf('Top podcasts',top.filter(h=>!extra.has(h)),!area.querySelector('.arrFeature'))
  shelf('Climbing the charts',rising.filter(h=>extra.has(h)))
  shelf('From publishers you follow',related.filter(h=>extra.has(h)))
  for(const [label,hits] of cache)if(!['Top podcasts','YouTube','Featured'].includes(label)&&!interests.includes(label))shelf(label,hits)
  if(!area.children.length){if(pending)area.innerHTML=arrUI.loading();else area.textContent='No new recommendations. Try another category or search by title.'}
 }
 $('explore').refreshPicks=draw
 async function pick(label,params){
  try{
   const hits=await api('search',params)
   cache.set(label,hits||[])
  }catch{failures.add(label)}
  finally{
   pending--
   if(area.isConnected){progress();draw()}
  }
 }
 async function nextCategories(first=false){
  more.disabled=true
  const batch=categories.splice(0,first?Math.max(3,interests.length+1):3)
  more.hidden=!categories.length
  const youtube=first&&!prefs.NoYouTube
  pending+=batch.length+Number(first)+Number(youtube)
  progress();draw()
  if(first)pick('Featured',{Kind:'Video',Directory:'Featured'})
  if(youtube)pick('YouTube',{Kind:'Video',Directory:'YouTube playlists',Query:(interests[0]||'video')+' podcast'})
  // Finish each two-request chart before starting the next provider lookup.
  for(const [label,Genre] of batch){
   if(!area.isConnected||view!=='Discover')return
   await pick(label,{Kind:'Both',Directory:'Charts',Country:country,Genre})
  }
  more.disabled=false
 }
 more.onclick=()=>nextCategories()
 nextCategories(true)
}
function discoveryGroups(hits){
 const groups=new Map()
 for(const h of hits){
 const key=h.CollectionName.toLowerCase().replace(/\s*(\((hd )?(audio|video)\)|[-–:] (audio|video))$/,'').trim()
 const list=groups.get(key)||[]
 list.push(h);groups.set(key,list)
 }
 for(const [title,group] of groups){
 const mixed=new Set(group.map(hitKind)).size>1
 const el=document.createElement('section')
 if(mixed){el.className='editions';el.innerHTML=`<h3>${esc(title)} · Audio and video editions</h3>`}
 for(const h of group){
 const b=document.createElement('button')
 b.innerHTML=podcastInfo(h)+`<span class="tail">${existing(h)?'In library':icon('add')}</span>`
 b.discoveryHit=h;b.dataset.discoveryHit='';b.onclick=()=>drawer(h);el.append(b)
 }
 $('results').append(el)
 }
}
function addSamples(hit,kind){
 const box=document.createElement('section')
 $('podInfo').append(box)
 box.innerHTML='<button type="button">Preview episodes</button>'
 box.firstChild.onclick=async()=>{
 box.textContent='Checking episodes…'
 try{
 const {episodes,count}=await api('samples',{Kind:kind,URL:hit.FeedURL})
 const dates=episodes.map(x=>Date.parse(x.Date)).filter(Number.isFinite).sort((a,b)=>b-a)
 const gap=dates.length>1?Math.round((dates[0]-dates.at(-1))/(86400000*(dates.length-1))):0
 box.innerHTML=`<p>${count} episodes${dates.length?' · Latest '+new Date(dates[0]).toISOString().slice(0,10):''}${gap?' · About every '+gap+' days':''}</p>`
 for(const ep of episodes.slice(0,3)){
 const line=document.createElement('details')
 line.innerHTML=`<summary>${esc(ep.Title)}</summary><p>${esc([ep.Date,ep.Duration].filter(Boolean).join(' · '))}</p><p>${plain(ep.Description)}</p>`
 if(/^https:\/\//i.test(ep.URL)){
 if(ep.Provider)line.innerHTML+=`<a href="${esc(ep.URL)}" rel="noreferrer" target="_blank">Preview on ${esc(ep.Provider)}</a>`
 else line.innerHTML+=`<${kind.toLowerCase()} controls preload="none" src="${esc(ep.URL)}"></${kind.toLowerCase()}>`
 }
 box.append(line)
 }
 }catch(e){box.textContent=e.message+' Try the other library or another source.'}
 }
}

function patchSpeeds(rows){
 const map=new Map((rows||[]).map(r=>[r.Show+'/'+r.ID,r]))
 let count=0
 for(const c of library)for(const v of c.Episodes)if(active(v)){
 const change=map.get(c.ID+'/'+v.ID)
 if(!change||change.Status!==v.Status)return false
 Object.assign(v,{Stage:change.Stage,Received:change.Received,Size:change.Size,Rate:change.Rate});count++
 }
 if(count!==map.size)return false
 sampleSpeed(library)
 return updateTransfers(library)
}

function virtualRows(xs){
 if(xs.length<=80)return xs.map(({c,v})=>row(c,v)).join('')
 const batch=document.createElement('div'),id='batch'+(++batchNum)
 for(let i=0;i<xs.length;i+=40){
 const section=document.createElement('section')
 section.id=id+'-'+i
 if(i===0)section.innerHTML=xs.slice(0,40).map(({c,v})=>row(c,v)).join('');else section.style.minHeight=(Math.min(40,xs.length-i)*95)+'px'
 batch.append(section)
 }
 queueMicrotask(()=>{
 for(let i=0;i<xs.length;i+=40){
 const el=$(id+'-'+i)
 if(!el)continue
 el.draw=()=>xs.slice(i,i+40).map(({c,v})=>row(c,v)).join('')
 lazyRows.observe(el)
 }
 })
 return batch.innerHTML
}
let batchNum=0
const lazyRows=new IntersectionObserver(entries=>{
 for(const {target:el,isIntersecting} of entries){
 if(!el.isConnected){lazyRows.unobserve(el);continue}
 if(isIntersecting&&!el.childElementCount){
 el.innerHTML=el.draw();el.style.minHeight='';for(const d of el.querySelectorAll('details'))if(pagePositions.get(view+selected)?.open.includes(d.closest('[data-episode]')?.dataset.episode))d.open=true
 }else if(!isIntersecting&&el.childElementCount&&el.offsetHeight&&!el.querySelector('details[open],:focus')){
 el.style.minHeight=el.offsetHeight+'px';el.replaceChildren()
 }
 }
},{rootMargin:'900px'})
function failureHint(message){
 if(/space|reserve|quota/i.test(message))return 'Check the destination share and the minimum free space setting.'
 if(/permission|denied/i.test(message))return 'Check that the service account can write to the library folder.'
 if(/ffmpeg|conversion/i.test(message))return 'Try the original format or check FFmpeg under System.'
 if(/mp4|m4a|stream/i.test(message))return 'Open episode details and try a different quality or check the provider link.'
 return 'Refresh the feed and retry the download.'
}

function seasonPicker(c,season){
 const episodes=c.Episodes.filter(v=>v.Season===season&&['Available','Missing','Failed'].includes(v.Status))
 if(!episodes.length)return notify('All episodes in this group are downloaded or already queued.')
 const d=document.createElement('dialog')
 d.className='side'
 d.innerHTML=`<form><div class="spread"><h2>${season?'Season '+season:'Unnumbered episodes'}</h2><label><input id="pickAll" type="checkbox"> Select all</label></div><div class="drawerBody">${episodes.map(v=>`<label><input type="checkbox" name="episode" value="${v.ID}"> ${esc(v.Title)}</label>`).join('')}<small role="alert"></small></div><div class="spread"><button type="button">Cancel</button><button class="primary" disabled>Download selected</button></div></form>`
 const form=d.querySelector('form'),submit=form.querySelector('.primary'),all=form.querySelector('#pickAll')
 const fields=[...form.querySelectorAll('[name=episode]')]
 form.onchange=e=>{
 if(e.target===all)fields.forEach(x=>x.checked=all.checked)
 const count=fields.filter(x=>x.checked).length
 all.checked=count===fields.length;all.indeterminate=count>0&&!all.checked
 submit.disabled=!count;submit.textContent='Download selected · '+count
 }
 form.querySelector('button').onclick=()=>d.close()
 form.onsubmit=async e=>{
 e.preventDefault();submit.disabled=true
 const ids=new FormData(form).getAll('episode')
 try{
 for(let i=0;i<ids.length;i+=300)await api('season',{ID:c.ID,Keep:season,IDs:ids.slice(i,i+300)})
 d.close();await load()
 }catch(err){form.querySelector('[role=alert]').textContent=err.message;submit.disabled=false}
 }
 d.onclose=()=>d.remove();document.body.append(d);d.showModal()
}

function manageMenu(){return `<details class="moreActions"><summary aria-label="Manage podcast">•••</summary><div class="actions"><button data-do="scan" title="Check local files without refreshing metadata">Scan files</button><button class="danger" data-do="remove">Remove podcast…</button><button data-cover-id="${selected}">Artwork</button>${control('recoverArt','Recover artwork')}${control('plan','Rename preview')+control('move','Move podcast')}${control('match','Match existing files')+control('feed','Private RSS')+control('revoke','Revoke RSS')}</div></details>`}
