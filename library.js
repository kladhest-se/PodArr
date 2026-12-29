const $=id=>document.getElementById(id)
const esc=s=>String(s??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
let returnPage=null, polling=false
let library=[],view='Audio',selected='',timer,seq=0
const active=v=>['Queued','Downloading'].includes(v.Status)
const matches=s=>s.toLowerCase().includes($('search').value.trim().toLowerCase())
const size=n=>!n?'':n<1024?n+' B':n<1048576?(n/1024).toFixed(1)+' KiB':n>=1073741824?(n/1073741824).toFixed(2)+' GiB':(n/1048576).toFixed(1)+' MiB'
function notify(msg,kind='info'){$('notice').dataset.kind=kind;clearTimeout(timer);$('notice').textContent=msg;timer=setTimeout(()=>$('notice').textContent='',6000)}
const metadataRequests=new Map()
async function api(Action,data={}){
 const id=Action==='refresh'&&data?.ID
 if(id){
  metadataRequests.set(id,(metadataRequests.get(id)||0)+1)
  paintMetadata(id)
 }
 try{return await requestAPI(Action,data)}
 finally{
  if(id){
   const left=metadataRequests.get(id)-1
   if(left)metadataRequests.set(id,left)
   else metadataRequests.delete(id)
   paintMetadata(id)
  }
 }
}
async function requestAPI(Action,data={}){
 const r=await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({Action,...data})})
 if(r.status===401&&document.documentElement.dataset.accessMode==="protected")location.reload()
 if(!r.ok)throw Error(await r.text())
 return r.json()
}
async function load(background=false){
 if(background&&(polling||dragging||view==='Updates'||view==='Settings'||!$('finder').hidden||document.querySelector('dialog[open]')))return
 polling=true
 const n=++seq
 try{
 if(background==='transfer'){
 const delta=await api('transfers')
 if(n!==seq||patchSpeeds(delta))return
 }
 const next=await api('list')||[]
 for(const c of next)c.Episodes??=[]
 const completed=[]
 if(library.length)for(const c of next){
 const old=library.find(x=>x.ID===c.ID)
 if(!old)continue
 const pending=new Set(old.Episodes.filter(active).map(v=>v.ID))
 for(const v of c.Episodes)if(pending.has(v.ID)&&v.Status==='Downloaded')completed.push(v.Title)
 }
 if(completed.length)notify(completed.length===1?'Downloaded · '+completed[0]:completed.length+' episodes downloaded','success')
 for(const c of next)c.OriginalTitle=c.Title
 for(const c of next)if(c.DisplayTitle)c.Title=c.DisplayTitle
 if(n!==seq||background&&(dragging||document.querySelector('dialog[open]')))return
 if(background==='transfer')sampleSpeed(next)
 if(background==='transfer'&&!completed.length&&updateTransfers(next))return
 library=next
 if(view!=='Settings'&&$('finder').hidden)refreshView()
 }catch(e){notify(e.message,'error')}finally{if(n===seq)polling=false}
}
function go(next,id=''){
 if($('finder').hidden)trackPage()
 if(!id)returnPage=null
 if(!selected&&['Audio','Library','Video'].includes(view))sessionStorage.setItem('podarr.search.'+view,$('search').value)
 if(next!==view){letter='';ordered=[];marked.clear();bulkMode=false}
 leaveFinder();view=next;selected=id;$('search').value=id?'':sessionStorage.getItem('podarr.search.'+view)||'';render();$('main').scrollTop=0;window.scrollTo(0,0);if($('finder').hidden)restorePage()
}
const libraryViews=['Library','Audio','Video','Listen','Downloads']
function libraryTabs(){
 return `<div class="libraryTabs" role="group" aria-label="Library views">${libraryViews.map(key=>`<button data-library="${key}" aria-pressed="${view===key}">${key==='Library'?'All':key}</button>`).join('')}</div>`
}
document.querySelector('nav').onclick=e=>{
 const b=e.target.closest('button[data-view]')
 if(!b)return
 closeMenu()
 if(b.dataset.view==='Settings')section=''
 if(!narrowNav.matches&&document.body.classList.contains('slim')&&['Settings','System'].includes(b.dataset.view)){
 remember('Slim','no');compactNav()
 }
 navigate(b.dataset.view)
}
$('search').oninput=()=>{
 const log=document.querySelector('#main .eventLog')
 if(view==='History'&&log)log.dispatchEvent(new Event('filterhistory'))
 else render()
}
function row(c,v){
 const facts=[episodeSource(c,v),v.Season&&v.Episode?'S'+v.Season+' E'+v.Episode:v.Season?'Season '+v.Season:v.Episode?'Episode '+v.Episode:'',v.Date,prefs?.HideDuration?'':v.Duration,(v.Status==='Downloaded'?v.File.split('.').pop():v.Ext).toUpperCase(),v.Status==='Downloading'?'':size(v.Size)].filter(Boolean).join(' · ')
 const action=v.Status==='Processing'?'':v.Status==='Downloaded'?'Play':v.Status==='Queued'?'Cancel':v.Status==='Downloading'?'Cancel':v.Status==='Paused'?'':v.Status==='Failed'?'Retry':'Download'
 return `<div class="row" draggable="${view==='Queue'&&v.Status==='Queued'}" data-id="${c.ID}"  data-episode="${v.ID}">${desk.rowArt(c,v,art(c,v))}<div class="grow">${selected?'':`<button class="link" data-do="open">${esc(c.Title)}</button>`}<button class="episodeTitle" data-tool="episode">${esc(v.Title)}</button>${v.Position&&v.PlayLength&&!v.Played?`<progress class="listenProgress" aria-label="Playback" max="${v.PlayLength}" value="${v.Position}"></progress>`:''}<small>${desk.tags(facts.split(' · '))} ${v.Played?' · Played':v.Position?' · Resume at '+elapsed(v.Position):''}</small>${view!=='Queue'&&v.Description?'<details><summary>Show notes</summary>'+desk.rich(v.Description)+'</details>':''}${view!=='Queue'&&v.Error?desk.tech(v,c):''}${v.RetryAt&&v.Status==='Queued'?'<small>Retry '+new Date(v.RetryAt*1000).toLocaleTimeString()+'</small>':''}${v.Error?'<small class="danger">'+esc(v.Error)+'</small><small>'+failureHint(v.Error)+'</small>':''}<div class="state ${v.Status}">${transferStatus(v)}</div></div><div class="episodeActions">${v.Status==='Downloaded'?arrUI.more(control('enqueue','Queue next')+control('played',v.Played?'Mark unplayed':'Mark played')+(v.Managed&&v.File?control('deleteDownload','Delete download…'):'')):v.Status==='Queued'?control('pause','Pause')+arrUI.more(control('first','Move first')):v.Status==='Downloading'?control('pause','Pause'):v.Status==='Paused'?control('pause','Resume'):''}${action?`<button data-do="${action}">${action}</button>`:''}</div></div>`
}

$('main').addEventListener('error',e=>{if(e.target.tagName==='IMG')e.target.remove()},true)
function render(){
 desk.transition()
 if(!$('finder').hidden)return
 lazyRows.disconnect()
 const current=library.find(c=>c.ID===selected);$('search').placeholder=current?'Search episodes':['Home','Audio','Video','Library'].includes(view)?'Search library':'Search this page'
 const all=library.flatMap(c=>c.Episodes.map(v=>({c,v})))
 downloadBadge(all)
 $('count').textContent=all.filter(x=>active(x.v)).length||''
 const failed=all.filter(x=>x.v.Status==='Failed').length
 $('failedCount').textContent=failed||''
 $('failedCount').title=failed===1?'1 failed download':failed+' failed downloads'
 const category=current?.Kind||view
 const inLibrary=libraryViews.includes(view)
 const parentLibrary=document.querySelector('nav [data-view="Library"]')
 parentLibrary.setAttribute('aria-expanded',String(inLibrary))
 document.querySelectorAll('nav .prefLinks').forEach(el=>el.remove())
 if(inLibrary){
  const links=document.createElement('div')
  links.className='prefLinks libraryCategories'
  for(const kind of kinds){
   const b=document.createElement('button')
   b.dataset.view=kind
   b.innerHTML=sidebarIcon(kind==='Audio'?'M3 10v4m4-8v12m5-15v18m5-15v12m4-8v4':'M3 5h18v14H3zM10 9l5 3-5 3z')+kind+' Podcasts'
   links.append(b)
  }
  parentLibrary.after(links)
 }
 const currentPage=inLibrary?(kinds.includes(category)?category:'Library'):['Updates','System'].includes(view)?'Settings':view
 document.querySelectorAll('nav button[data-view]').forEach(b=>{
 const active=b.dataset.view===currentPage
 b.classList.toggle('active',active)
 if(active)b.setAttribute('aria-current','page')
 else b.removeAttribute('aria-current')
 })
 $('search').hidden=view==='Settings'
 const settingsLink=document.querySelector('nav [data-view="Settings"]')
 if(settingsLink){
  settingsLink.setAttribute('aria-expanded',currentPage==='Settings')
  if(currentPage==='Settings'){
   const links=document.createElement('div')
   links.className='prefLinks';settingsLink.after(links)
   for(const [title,items] of podGroups){
    const group=document.createElement('details')
    group.className='settingsGroup';group.name='preferences'
    const summary=document.createElement('summary')
    summary.innerHTML=sidebarIcon(groupIcons[title])+title;group.append(summary);links.append(group)
    for(const [name,,path] of items){
     const b=document.createElement('button')
     b.innerHTML=sidebarIcon(path)+name;b.dataset.section=name;group.append(b)
     b.onclick=e=>{e.stopPropagation();closeMenu();openPreference(name)}
    }
   }
   markPreference(view==='System'?'Status':view==='Updates'?'Updates':section)
  }
 }
 if(view==='Updates'){
 $('main').innerHTML='<div class="bar"><h2>Settings · Updates</h2></div><div class="body workspace" id="releasePanel"></div>'
 updatePanel($('releasePanel'),'podarr',document.documentElement.dataset.arrBuild);return
 }
 if(view==='Settings'){settingsPage();return}
 if(view==='Discover')return openFinder()
 if(customPage(all))return
 const isLibrary=['Audio','Video','Library'].includes(view)
 const title=view==='Library'?'Library':isLibrary?view+' Podcasts':view==='Downloads'?'Library':view
 let html=`<div class="bar${current?' showBar':''}">${current?`<button data-do="back">${icon("prev")} <span>${returnPage&&returnPage.view!==view?returnPage.view:title}</span></button><span class="crumb">/ ${esc(current.Title)}</span><div class="actions">${iconButton("prev","Previous podcast","prev")}${iconButton("next","Next podcast","next")}<button data-tool="rules">${icon("edit")} Edit</button><button data-tool="monitor">${current.Monitor?"Monitoring · "+esc(current.Policy||"Future"):"Set up monitoring"}</button><button data-do="scan" title="Check local files without refreshing metadata">Scan files</button><button data-do="refresh" aria-label="Refresh and scan" title="Refresh and scan">${icon("refresh")}<span> Refresh & scan</span></button>${manageMenu()}</div>`:`<h2>${title}</h2>${isLibrary?`<div class="actions"><button data-do="import">Import OPML</button><a href="/opml?kind=${view}" download>Export OPML</a><button class="primary" data-do="add">${icon("add")} Add podcast</button></div>`:''}`}</div>`
 let content=''
 if(current){
 html+=`<section class="hero podcastHero">${!prefs.HideArt&&(current.CustomArt||current.Art||current.DirectoryArt||current.Episodes[0]?.Provider==="YouTube")?`<img class="backdrop" alt="" src="/art?id=${current.ID}&rev=${artRevision(current)}">`:""}<div class="showCover">${art(current)}${coverage(current)}</div><div class="podSummary">
 <small>${esc([podcastSource(current),current.Author!==current.Title&&current.Author,current.Tags].filter(Boolean).join(' · '))}</small>
 <h1>${esc(current.Title)}</h1>${metadataSlot(current)}
 <div class="actions">${desk.playLink(current,true)}<button data-tool="podInfo">Podcast details</button></div>
 ${current.RefreshFailed?'<small class="danger">Refresh failed</small>':''}
 </div></section>
 <dialog id="podDetailsDrawer" class="arrTrace" aria-label="Podcast details">
 <header><h2>Podcast details</h2><form method="dialog"><button aria-label="Close">×</button></form></header>
 <strong>${esc(current.Title)}</strong>
 <div class="podDescription">${desk.rich(current.Description||'')}</div>
 ${current.Author?'<button data-publisher="'+esc(current.Author)+'">More by '+esc(current.Author)+'</button>':''}<details class="arrPath"><summary>Storage path</summary><p class="muted"><span>${esc([current.Base,current.Folder].filter(Boolean).join('/'))}</span></p></details><details class="hubManage"><summary>Retention &amp; downloads</summary><div class="actions"><button data-do="bulk">Download all missing</button><label>Keep <select id="keep">${[0,5,10,25,50].map(n=>`<option value="${n}" ${n===(current.Keep||0)?'selected':''}>${n?'latest '+n:'all downloads'}</option>`).join('')}</select></label></div></details>
 <button data-skip-times="${current.ID}">Intro &amp; outro</button>
 ${feedStatus(current)}</dialog>
 ${showTools(current)}`
 }
 if(isLibrary&&!current)return libraryPage()
 {
 const entries=all.filter(({c,v})=>(current?c.ID===selected:isLibrary?c.Kind===view:view==='Queue'?active(v)||['Paused','Failed'].includes(v.Status):v.Status==='Downloaded')&&matches([current?'':c.Title,v.Title,v.Date].join(' ')))
 if(!isLibrary)entries.sort((a,b)=>view==='Queue'?a.v.Queued-b.v.Queued:b.v.Queued-a.v.Queued)
 content=current?desk.details(current.ID,desk.sorted(current.ID,entries.map(x=>x.v)),'Episodes',()=>grouped(entries)+related(current)):entries.length?`<div class="panel">${entries.map(({c,v})=>row(c,v)).join('')}</div>`:$('search').value
 ?'<div class="empty"><h2>No matches</h2><button data-do="clear">Clear search</button></div>'
 :`<div class="empty"><h2>${view==='Queue'?'Queue is empty':'No downloads yet'}</h2><p>Choose an episode from your library to download it.</p><button data-tool="browseLibrary">Browse library</button></div>`
 }
 if(view==='Queue'){
 const actions=['<button data-queue-clock>Pause new downloads until…</button>']
 if(all.some(({v})=>v.Status==='Failed'))actions.push(control('retryAll','Retry failed'))
 if(all.some(({v})=>active(v)&&!v.Hold))actions.push(control('pauseAll','Pause all'))
 if(all.some(({v})=>v.Status==='Paused'||v.Hold))actions.push(control('resumeAll','Resume all'))
 const pause=prefs.Pause?'<small>New downloads are paused in Settings → Downloads.</small>':''
 const stats=all.some(({v})=>active(v))?queueSummary(all)+`<div data-total-rate>${desk.total()}</div>`:''
 if(actions.length||pause)content=`<div class="actions queueTools">${pause}${actions.join('')}</div>`+stats+content
 }
 $('main').innerHTML=html+(view==='Downloads'&&!current?libraryTabs():'')+'<div class="body">'+content+'</div>'
 if(view==='Queue')for(const row of $('main').querySelectorAll('.row[data-episode]')){
  const link=document.createElement('button')
  link.type='button';link.className='arrTraceLink';link.textContent='Details ›'
  link.onclick=e=>{e.stopPropagation();arrUI.jobProgress(true,row.dataset.id,row.dataset.episode)}
  row.querySelector('.grow')?.append(link)
  row.addEventListener('click',e=>{
   if(!e.target.closest('button,a,input,select,details,label,[data-action]')&&!window.getSelection()?.toString()){e.stopPropagation();link.click()}
  })
 }
 if(view==='Queue')arrUI.conversions($('main').querySelector('.queueTools'),true,true)
}
$('main').onchange=async e=>{if(e.target.id==='keep'){
 const Keep=Number(e.target.value)
 const ID=selected
 if(await confirmCleanup('Change retention',Keep?'Keep latest '+Keep:'Keep all',{ID,Keep},'Played and age rules apply first. Storage limits still apply.')){
 try{await api('retention',{ID,Keep})}catch(err){notify(err.message)}
 }
 await load();return
 }
}
$('main').onclick=async e=>{
 if(view==='Settings')return
 const b=e.target.closest('button');if(!b)return
 if(b.dataset.library)return navigate(b.dataset.library)
 const action=b.dataset.do, parent=b.closest('[data-id]'),ID=parent?.dataset.id||selected,Episode=parent?.dataset.episode
 const c=library.find(c=>c.ID===ID)
 if(b.dataset.letter){letter=b.dataset.letter==='All'?'':b.dataset.letter;render();return}
 if(!action)return
 if(action==='clear'){letter='';$('search').value='';remember('Collection','All');remember('Tag','All');remember('Filter','All');remember('Provider','All');remember('Status','All episodes');render();return}
 if(action==='import')return $('import').click()
 if(action==='bulk'){
 const total=c.Episodes.filter(v=>['Available','Missing','Failed'].includes(v.Status)).length
 if(!total)return notify('Nothing missing')
 if(c.Keep)return notify('Choose Keep all downloads before downloading the full catalogue.')
 if(!await sidePanel('Download missing episodes','Queue '+total+' episodes from '+c.Title+'?',['Queue episodes']))return
 }
 if(action==='open'){
 if(!selected)returnPage={view,query:$('search').value,top:$('main').scrollTop,y:scrollY,id:ID}
 return go(view==='Library'?view:c.Kind,ID)
 }
 if(action==='back')return backToList()
 if(action==='add'){
 if(view==='Library')return go('Discover')
 openFinder();return
 }
 if(action==='Play')return playEpisode(c,c.Episodes.find(v=>v.ID===Episode))
 if(action==='remove'&&!await sidePanel('Remove podcast',c.Title+' and its queued episodes will leave your library. Downloaded files will stay on disk.',['Remove subscription']))return
 b.disabled=true
 try{
 if(action==='refresh'){
  await api('scan',{ID})
  await load()
  notify('Files scanned · Refreshing metadata')
 }
 await api(({Download:'download',Retry:'download',Cancel:'cancel'})[action]||action,{ID,Episode})
 if(action==='scan')notify('Local files scanned')
 if(action==='remove')go(view)
 }catch(err){notify(err.message)}
 await load()
}

$('import').onchange=async e=>{
 const file=e.target.files[0],Kind=view
 e.target.value=''
 if(!file)return
 if(file.size>2097152)return notify('OPML file exceeds 2 MiB')
 const doc=new DOMParser().parseFromString(await file.text(),'application/xml')
 const urls=[...new Set([...doc.querySelectorAll('outline[xmlUrl]')].map(n=>n.getAttribute('xmlUrl')).filter(u=>/^https?:\/\//i.test(u)))]
 if(doc.querySelector('parsererror')||!urls.length)return notify('No valid feeds in this OPML file')
 if(!await sidePanel('Import OPML','Import '+urls.length+' feeds into '+Kind+' Podcasts? '+(prefs[Kind].Monitor?'Only future episodes will be downloaded.':'Automatic downloads will be off.'),['Import feeds']))return
 let failed=0
 for(const [i,URL] of urls.entries()){
 notify('Checking feed '+(i+1)+' of '+urls.length)
 try{await api('add',{Kind,URL,Monitor:prefs[Kind].Monitor})}catch{failed++}
 }
 await load();notify((urls.length-failed)+' feeds added or already present · '+failed+' unavailable or incompatible')
}
let requestNumber=0,searchDelay,chosen
function leaveFinder(){
 clearTimeout(searchDelay);requestNumber++
 $('finder').hidden=true;$('main').hidden=false
 if($('add').open)$('add').close()
}
function refreshDiscovery(){
 $('explore').refreshPicks=null
 const publishers=[...new Set(library.map(x=>x.Author).filter(Boolean))].slice(0,12)
 $('explore').innerHTML=`<h3>Top podcasts by category</h3><div class="actions">${Array.from($('genre').options,o=>`<button data-genre="${o.value}">${esc(o.text)}</button>`).join('')}</div>${publishers.length?'<h3>More from your publishers</h3><div class="actions">'+publishers.map(x=>`<button data-author="${esc(x)}">${esc(x)}</button>`).join('')+'</div>':''}`
 discoverShelves()
 load().then(()=>{if(view==='Discover')$('explore').refreshPicks?.()})
}
function openFinder(){
 $('lookup').reset();$('options').open=false
 $('heading').textContent='Add '+view.toLowerCase()+' podcast'
 $('country').value=prefs.Country;$('language').value=prefs.Language
 if(view==='Video')$('directory').value='YouTube'
 $('directory').querySelector('[value=SR]').disabled=view==='Video'
 $('hint').textContent=view==='Video'?'Search YouTube channels and playlists, or paste an @handle, playlist, Vimeo or video RSS link.':'Search by title or paste an Apple Podcasts or RSS link.'
 $('url').placeholder='Podcast name or link'
 const combined=view==='Discover'
 $('explore').hidden=!combined
 if(combined){
 $('heading').textContent='Discover podcasts'
 $('hint').textContent='Search audio and video together, or paste a feed, YouTube @handle, channel or playlist link.'
 $('url').placeholder='Podcast name or link'
 refreshDiscovery()
 }
 $('url').setAttribute('list','suggestions');$('suggestions').innerHTML=[...new Set([...recentTerms(),...(combined?[]:library.map(c=>c.Title))])].map(x=>`<option value="${esc(x)}"></option>`).join('')
 $('main').hidden=true;$('finder').hidden=false;$('finder').scrollTop=0
 $('search').hidden=true;resetPreview();$('url').focus()
 const recent=sessionStorage.getItem('podarr.lastQuery')
 if(combined&&recent&&recentTerms().includes(recent)){$('url').value=recent;lookupPodcast()}
}
$('libraryBack').onclick=()=>go(view==='Discover'?'Library':view)
$('explore').onclick=e=>{
 const b=e.target.closest('button');if(!b||!b.hasAttribute('data-author')&&!b.hasAttribute('data-genre'))return
 if(b.dataset.author){$('directory').value='All';$('url').value=b.dataset.author}
 else{$('directory').value='Charts';$('genre').value=b.dataset.genre;$('options').open=true}
 lookupPodcast()
}
function resetPreview(){
 clearTimeout(searchDelay);requestNumber++
 const source=$('directory').value,charts=source==='Charts'
 $('hint').hidden=charts; $('url').hidden=charts;$('url').required=!charts
 $('genre').hidden=!charts;$('country').hidden=source==='SR'||source.startsWith('YouTube')
 $('language').hidden=source.startsWith('YouTube')
 const chosen=[$('directory').selectedOptions[0].text]
 if(!$('country').hidden)chosen.push($('country').value)
 if(!$('language').hidden&&$('language').value)chosen.push($('language').selectedOptions[0].text)
 $('options').querySelector('summary').textContent=chosen.join(' · ')
 $('submit').textContent=charts?'Browse charts':linkQuery()?'Look up':'Search'
 $('results').replaceChildren();$('feedback').textContent='';$('explore').hidden=view!=='Discover'||charts||!!$('url').value
}
const linkQuery=()=>$('url').value.trim().startsWith('@')||/^https?:\/\//i.test($('url').value.trim())
$('url').oninput=()=>{
 resetPreview()
 if(!$('url').value.trim())sessionStorage.removeItem('podarr.lastQuery')
 if(!linkQuery()&&$('url').value.trim().length>=2)searchDelay=setTimeout(lookupPodcast,500)
}
for(const id of ['genre','directory','country','language'])$(id).onchange=()=>{
 if(id==='country'&&view==='Discover')refreshDiscovery()
 resetPreview()
 if($('directory').value==='Charts'||$('url').value.trim().length>=2&&!linkQuery())lookupPodcast()
}
$('lookup').onsubmit=e=>{e.preventDefault();lookupPodcast()}
function podcastInfo(h){
 const art=/^https:\/\//i.test(h.ArtworkURL100)?`<img loading="lazy" referrerpolicy="no-referrer" alt="" src="${esc(h.ArtworkURL100)}">`:'<span class="placeholder">'+icon('library')+'</span>'
 return `${art}<span><b>${esc(h.CollectionName)}</b><small>${esc(h.ArtistName)}</small>${mediaBadge(hitKind(h))} <span class="badge">${esc([h.Source,h.PrimaryGenreName,h.Language,h.TrackCount?h.TrackCount+' episodes':'',sourceLabel(h)].filter(Boolean).join(' · '))}</span></span>`
}
function hitKind(h){
 if(['Audio','Video'].includes(h.Kind))return h.Kind
 if(/youtube|youtu\.be|vimeo|_video_|video podcast|hd video|\.(mp4|m4v|webm)([?#]|$)/i.test([h.Source,h.CollectionName,h.FeedURL].join(' ')))return 'Video'
 return view==='Video'?'Video':'Audio'
}
function mediaBadge(kind){
 return kind==='Video'?'<span class="mediaKind videoKind">Video</span>':'<span class="mediaKind">Audio</span>'
}
function discoveryFeed(raw){
 if(!raw)return ''
 try{
  const url=new URL(raw)
  url.hash=''
  const host=url.hostname.replace(/^(www|m|music)\./,'')
  const path=url.pathname.replace(/\/+$/,'')
  if(host==='youtube.com'){
   if(url.searchParams.get('list'))return 'list:'+url.searchParams.get('list')
   const channel=path.match(/^\/(channel\/[^/]+|@[^/]+)/)
   if(channel)return 'youtube:'+channel[1]
  }
  if(host==='rss.pdrl.fm'){
   const match=path.match(/^\/[^/]+\/feeds\.twit\.tv\/(.+)$/)
   if(match)return 'feeds.twit.tv/'+match[1]
  }
  for(const name of [...url.searchParams.keys()])if(/^utm_/i.test(name))url.searchParams.delete(name)
  return url.host+path+url.search
 }catch{return raw}
}
const podcastName=s=>(s||'').normalize('NFC').toLowerCase().replace(/&/g,' och ').replace(/[^\p{L}\p{N}]+/gu,' ').trim()
function publisherKey(s){
 const name=podcastName((s||'').split(/[|·]/)[0])
 return name==='sr'?'sveriges radio':name
}
function existing(h,kind=hitKind(h)){
 const feed=discoveryFeed(h.FeedURL),title=podcastName(h.CollectionName),publisher=publisherKey(h.ArtistName)
 return library.find(c=>{
  if(c.Kind!==kind&&['Audio','Video'].includes(h.Kind))return false
  if(h.ID&&c.ID===h.ID||feed&&discoveryFeed(c.Source)===feed)return true
  if(h.CollectionID&&c.CollectionID)return h.CollectionID===c.CollectionID
  if(h.CollectionID&&discoveryFeed(c.Source).startsWith('podcasts.apple.com/')&&c.Source.match(/\/id(\d+)/)?.[1]===String(h.CollectionID))return true
  if(c.Kind!==kind||!title||title!==podcastName(c.OriginalTitle||c.Title))return false
  if(publisher&&publisherKey(c.Author)===publisher)return true
  return publisher==='sveriges radio'&&/(^|\.)(sr\.se|sverigesradio\.se)\//i.test(discoveryFeed(c.Source))
 })
}
function newPodcasts(hits){
 return (hits||[]).filter(h=>!existing(h))
}
function showResults(hits){
 $('feedback').textContent=hits.length?hits.length+' results':'No matches. Try another title or paste a feed link.'
 $('results').replaceChildren()
 if(view==='Discover')return discoveryGroups(hits||[])
 for(const hit of hits||[]){
 const b=document.createElement('button')
 b.innerHTML=podcastInfo(hit)+'<span class="tail">'+(existing(hit)?'In library':icon('add'))+'</span>'
 b.onclick=()=>drawer(hit)
 $('results').append(b)
 }
}
async function lookupPodcast(){
 resetPreview()
 const n=requestNumber,Query=$('url').value.trim().replace(/^@/,'https://www.youtube.com/@'),Directory=$('directory').value,Kind=view==='Discover'?'Both':view
 $('feedback').textContent='Searching…';$('results').innerHTML='<div class="loading" aria-hidden="true"></div>'; $('explore').hidden=true
 try{
 if(Directory!=='Charts'&&linkQuery()){
 let kind=Kind==='Both'?hitKind({FeedURL:Query}):Kind
 let c
 try{c=await api('summary',{Kind:kind,URL:Query})}catch(err){
 if(n!==requestNumber||!err.message.includes('enclosures'))throw err
 kind=kind==='Audio'?'Video':'Audio';c=await api('summary',{Kind:kind,URL:Query})
 }
 if(n!==requestNumber)return
 $('feedback').textContent=''
 $('results').replaceChildren();drawer({Kind:kind,ID:c.ID,CollectionName:c.Title,ArtistName:c.Author,ArtworkURL100:c.Art,FeedURL:c.Source,Source:new URL(c.Source).hostname,Description:c.Description})
 return
 }
 rememberTerm(Query)
 let hits=await api('search',{Query,Country:$('country').value,Directory,Genre:$('genre').value,Kind})
 if(n!==requestNumber)return
 if(Kind==='Both'&&hits?.length){
  hits=newPodcasts(hits)
  if(!hits.length){
   $('results').replaceChildren()
   $('feedback').textContent='All matching podcasts are already in your library.'
   return
  }
 }
 const language=$('language').hidden?'':$('language').value
 if(!language)return showResults(hits||[])
 const preferred=[],unknown=[]
 for(const hit of hits||[]){
 const lang=(hit.Language||'').toLowerCase().split(/[-_]/)[0]
 if(!lang)unknown.push(hit)
 else if(lang===language||language==='no'&&['nb','nn'].includes(lang))preferred.push(hit)
 }
 showResults([...preferred,...unknown])
 if(unknown.length)$('feedback').textContent+=' · '+unknown.length+' with unspecified language'
 }catch(e){if(n===requestNumber){$('results').replaceChildren();$('feedback').textContent=e.message+' Try another directory or paste a direct feed link.'}}
}
const podPolicies=['Off','Future','All','Missing','1','5','10','25','50','Since']
function policyFields(){
 const policy=$('monitor').value,input=$('criterion'),date=policy==='Since'
 $('criterionLabel').hidden=input.disabled=!date
 input.required=!input.disabled
 input.type='date'
 $('criterionLabel').firstElementChild.textContent='Episodes since'
 $('policyHelp').textContent=({Future:'Queue only new arrivals.',Off:'Download manually.',All:'Queue the full archive and new arrivals.',Missing:'Restore missing downloads.',Since:'Queue episodes published on or after this date.'})[policy]||'Queue the latest '+policy+' and new arrivals.'
}
$('monitor').onchange=()=>{$('criterion').value='';policyFields()}
function drawer(hit,kind=hitKind(hit)){
 chosen={...hit,Kind:kind}
 const lib=prefs[kind],saved=existing(hit,kind)
 $('subscribe').reset()
 $('podInfo').innerHTML='<div class="showHeader">'+podcastInfo({...hit,Kind:kind})+'</div><p>'+plain(hit.Description)+'</p>'
 addSamples(hit,kind)
 $('addFields').hidden=!!saved
 $('monitor').replaceChildren(...podPolicies.map(x=>new Option(Number(x)?'Latest '+x:x,x)))
 $('monitor').value=lib.Monitor?'Future':'Off'
 policyFields()
 $('addError').textContent=''
 $('drawerHeading').textContent=$('confirmAdd').textContent=saved?'Open in library':'Add to library'
 if(!$('add').open)$('add').showModal()
}
$('close').onclick=$('cancelAdd').onclick=()=>$('add').close()
$('add').onclose=()=>$('podInfo').replaceChildren()
$('add').oncancel=e=>{if($('confirmAdd').disabled)e.preventDefault()}
$('subscribe').onsubmit=async e=>{
 e.preventDefault()
 const Kind=chosen.Kind,saved=existing(chosen,Kind),button=$('confirmAdd')
 if(saved)return go(saved.Kind,saved.ID)
 if(button.disabled)return
 button.disabled=$('close').disabled=$('cancelAdd').disabled=true
 button.textContent='Adding…';$('addError').textContent=''
 try{
 const job=await api('add',{Background:true,AutoKind:true,CollectionID:chosen.CollectionID,Query:chosen.CollectionName,Kind,URL:chosen.FeedURL,Artwork:chosen.ArtworkURL100,Monitor:$('monitor').value!=='Off',Policy:$('monitor').value,Criterion:$('criterion').disabled?'':$('criterion').value.trim(),SeasonMode:$('seasonMode').value})
 $('add').close();watchLibraryAdd(job.Token,chosen.CollectionName||Kind)
 if(view==='Discover'){
  await load()
  for(const card of $('finder').querySelectorAll('[data-discovery-hit]')){
   if(existing(card.discoveryHit)){
    const section=card.closest('section')
    card.remove()
    if(section&&!section.querySelector('button,.discoverMore'))section.remove()
   }
  }
  $('explore').refreshPicks?.()
  if($('explore').hidden)$('feedback').textContent=$('results').querySelectorAll('[data-discovery-hit]').length+' results'
 }else{go(Kind);await load()}
 }catch(err){$('addError').textContent=err.message}
 finally{button.disabled=$('close').disabled=$('cancelAdd').disabled=false;button.textContent='Add to library'}
}

const addNotices=new Map()
function watchLibraryAdd(token,title){
 if(addNotices.has(token))return
 const storageKey='podarr.scan.'+token
 try{sessionStorage.setItem(storageKey,title)}catch{}
 let tray=document.getElementById('scanNotices')
 if(!tray){
  tray=document.createElement('div');tray.id='scanNotices'
  tray.style.cssText='position:fixed;right:16px;bottom:16px;z-index:10000;max-width:min(420px,90vw);max-height:40vh;overflow:auto'
  document.body.append(tray)
 }
 const row=document.createElement('div'),label=document.createElement('span'),close=document.createElement('button')
 row.style.cssText='display:flex;align-items:center;gap:12px;padding:12px;margin-top:6px;border:1px solid #455669;border-radius:10px;background:#192532;color:#eef6ff;overflow-wrap:anywhere'
 label.setAttribute('role','status');label.textContent=title+' · Refreshing metadata…'
 close.textContent='×';close.setAttribute('aria-label','Dismiss scan notice');close.onclick=()=>row.remove()
 row.append(label,close);tray.append(row);addNotices.set(token,row)
 async function check(){
  let job
  try{job=await api('add-status',{ID:token})}
  catch{label.textContent=title+' · Reconnecting to scan…';setTimeout(check,5000);return}
  if(!job.Done){label.textContent=title+' · Refreshing metadata…';setTimeout(check,2000);return}
  addNotices.delete(token)
  try{sessionStorage.removeItem(storageKey)}catch{}
  tray.append(row)
  if(job.Error){load();label.style.color='#ffada6';label.textContent=title+' · '+job.Error;return}
  label.textContent=title+' · Metadata refreshed'
  setTimeout(()=>row.remove(),6000)
  await load()
  if(view==='Discover')$('explore').refreshPicks?.()
 }
 setTimeout(check,750)
}
try{
 for(const k of Object.keys(sessionStorage))if(k.startsWith('podarr.scan.'))watchLibraryAdd(k.split('.').pop(),sessionStorage.getItem(k))
}catch{}

function metadataSlot(c){
 return '<div data-metadata-id="'+esc(c.ID)+'">'+metadataIndicator(c)+'</div>'
}
function metadataIndicator(c){
 if(!metadataRequests.has(c.ID)){
  if(!c.InitialScan)return ''
  if(c.InitialScan==='failed')return '<span role="status" style="color:#ffada6">Refresh failed · Retry with Refresh</span>'
 }
 return '<span class="metadataBusy" role="status">Refreshing metadata…</span>'
}
function paintMetadata(id){
 const c=library.find(x=>x.ID===id)
 for(const slot of document.querySelectorAll('[data-metadata-id]')){
  if(slot.dataset.metadataId===id)slot.innerHTML=c?metadataIndicator(c):''
 }
}
