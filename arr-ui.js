// Shared by PodArr and PlayArr. Keep this file and arr-ui.css together.
const arrUI=(()=>{
 function greeting(count,noun,resume){
  const h=new Date().getHours()
  return '<div class="arrWelcome"><strong>Good '+(h<12?'morning':h<18?'afternoon':'evening')+'</strong><span>'+count+' '+noun+(count===1?'':'s')+' in your library'+(resume?' · '+resume+' in progress':'')+'</span></div>'
 }
 function loading(){
  return '<div class="arrLoading" role="status" aria-label="Loading recommendations">'+'<i></i>'.repeat(8)+'</div>'
 }
 function feature(host,card,title,source,src){
  if(!src||host.querySelector('.arrFeature'))return
  const b=document.createElement('button')
  b.type='button';b.className='arrFeature'
  b.innerHTML='<img alt="" referrerpolicy="no-referrer"><span><small>Featured</small><strong></strong><span></span></span>'
  const img=b.firstChild
  img.onerror=()=>b.remove()
  // A second, blurred copy also colors banners for cross-origin artwork.
  img.onload=()=>{
   const haze=img.cloneNode()
   haze.className='arrHaze'
   b.prepend(haze)
  }
  img.src=src
  b.querySelector('strong').textContent=title
  b.lastChild.lastChild.textContent=source
  b.onclick=()=>{b.focus({preventScroll:true});card.click()}
  host.prepend(b)
 }
 // Sample local artwork only. Remote artwork uses the theme accent.
 document.addEventListener('load',e=>{
  const img=e.target
  if(!(img instanceof HTMLImageElement))return
  const host=img.closest('.hero,.arrFeature,#nowPane')
  if(!host||img.classList.contains('arrHaze')||!(img.currentSrc.startsWith(location.origin+'/')||img.currentSrc.startsWith('data:image/')))return
  try{
   const canvas=document.createElement('canvas')
   canvas.width=canvas.height=12
   const ctx=canvas.getContext('2d')
   ctx.drawImage(img,0,0,12,12)
   const data=ctx.getImageData(0,0,12,12).data
   let r=0,g=0,b=0,sum=0
   for(let i=0;i<data.length;i+=4){
    const w=data[i+3]*(1+Math.max(data[i],data[i+1],data[i+2])-Math.min(data[i],data[i+1],data[i+2]))
    r+=w*data[i];g+=w*data[i+1];b+=w*data[i+2];sum+=w
   }
   if(sum)host.style.setProperty('--cover-tone','rgb('+[r,g,b].map(n=>Math.round(n/sum)).join(',')+')')
  }catch{/* An artwork redirect may prevent canvas access. */}
 },true)
 document.addEventListener('pointerover',e=>{
  const b=e.target.closest('button[aria-label]')
  if(b&&!b.title&&!b.textContent.trim().match(/[a-z]{2}/i))b.title=b.getAttribute('aria-label')
 })
 function controls(p){
  if(p.tagName!=='AUDIO')return
  const bar=document.createElement('section')
  bar.className='arrTransport'
  bar.innerHTML='<button type="button"></button><time></time><input type="range" min="0" step="1" value="0" aria-label="Seek"><time></time><button type="button"></button><input type="range" aria-label="Volume" min="0" max="1" step=".01">'
  const [toggle,elapsed,seek,duration,mute,volume]=bar.children
  const clock=t=>Math.floor(t/60)+':'+String(Math.floor(t%60)).padStart(2,'0')
  function label(b,text,symbol){
   b.title=text;b.setAttribute('aria-label',text);b.textContent=symbol
  }
  function position(){
   const end=Number.isFinite(p.duration)?p.duration:0
   seek.disabled=!end;seek.max=end;seek.value=p.currentTime
   elapsed.textContent=clock(p.currentTime);duration.textContent=end?clock(end):'–:––'
   seek.setAttribute('aria-valuetext',elapsed.textContent+' of '+duration.textContent)
   seek.style.setProperty('--played',(end?100*p.currentTime/end:0)+'%')
  }
  function state(){
   label(toggle,p.paused?'Play':'Pause',p.paused?'▶':'Ⅱ')
   volume.value=p.muted?0:p.volume
   label(mute,+volume.value?'Mute':'Unmute','')
   const waves=+volume.value?'M15 8q4 4 0 8m3-11q7 7 0 14':'M16 9l6 6m0-6-6 6'
   mute.innerHTML='<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M3 9h4l5-4v14l-5-4H3z '+waves+'"/></svg>'
  }
  toggle.onclick=()=>p.paused?p.play().catch(state):p.pause()
  seek.oninput=()=>{p.currentTime=+seek.value;position()}
  mute.onclick=()=>{if(!p.volume){p.volume=1;p.muted=false}else p.muted=!p.muted}
  volume.oninput=()=>{p.muted=false;p.volume=+volume.value}
  for(const name of ['durationchange','timeupdate','loadedmetadata'])p.addEventListener(name,position)
  for(const name of ['play','pause','volumechange'])p.addEventListener(name,state)
  position();state();p.after(bar)
  p.controls=false;p.hidden=true
 }
 return {greeting,loading,feature,controls}
})()
// Keep the popover aligned while lists scroll and restore keyboard focus.
document.addEventListener('click',e=>{
 const trigger=e.target.closest('.arrMore')
 if(!trigger){
  const menu=e.target.closest('.arrMenu')
  if(menu?.matches(':popover-open'))menu.hidePopover()
  return
 }
 const menu=trigger.nextElementSibling
 if(menu.matches(':popover-open'))return menu.hidePopover()
 const events=new AbortController()
 const signal=events.signal
 function place(){
  const rect=trigger.getBoundingClientRect()
  if(!trigger.isConnected||rect.bottom<0||rect.top>innerHeight){
   events.abort()
   if(menu.matches(':popover-open'))menu.hidePopover()
   return
  }
  menu.style.left=Math.max(6,Math.min(innerWidth-menu.offsetWidth-6,rect.right-menu.offsetWidth))+'px'
  menu.style.top=(rect.bottom+menu.offsetHeight+6>innerHeight?Math.max(6,rect.top-menu.offsetHeight-4):rect.bottom+4)+'px'
 }
 menu.addEventListener('beforetoggle',ev=>{
  if(ev.newState==='closed'){events.abort();trigger.setAttribute('aria-expanded','false')}
 },{signal})
 menu.addEventListener('keydown',ev=>{
  if(ev.key==='Escape'){ev.preventDefault();menu.hidePopover();trigger.focus({preventScroll:true});return}
  if(!['ArrowDown','ArrowUp','Home','End'].includes(ev.key))return
  ev.preventDefault()
  const items=[...menu.querySelectorAll('button:enabled')]
  const i=items.indexOf(document.activeElement)
  items[ev.key==='Home'?0:ev.key==='End'?items.length-1:(i+items.length+(ev.key==='ArrowDown'?1:-1))%items.length]?.focus()
 },{signal})
 menu.showPopover({source:trigger})
 trigger.setAttribute('aria-expanded','true')
 place()
 document.addEventListener('scroll',place,{capture:true,passive:true,signal})
 window.addEventListener('resize',place,{signal})
 menu.querySelector('button')?.focus({preventScroll:true})
})
arrUI.more=buttons=>buttons&&typeof HTMLElement.prototype.showPopover==='function'
 ?'<button class="arrMore" aria-expanded="false" type="button" aria-label="More episode actions">•••</button><div class="arrMenu" popover>'+buttons+'</div>'
 :buttons
arrUI.resolutions=(current=0)=>[...new Set([0,360,480,720,1080,1440,2160,current||0])]
 .sort((a,b)=>a-b).map(n=>[n,n?'Up to '+n+'p':'Best available'])

// A shelf without overflow needs no paging controls.
arrUI.shelf=(track,title)=>{
 const heading=track.previousElementSibling
 const steps=document.createElement('span')
 steps.className='arrSteps'
 heading.append(steps)
 for(const dir of [-1,1]){
  const button=document.createElement('button')
  button.type='button'
  button.setAttribute('aria-label',(dir<0?'Previous ':'Next ')+title)
  button.innerHTML='<svg aria-hidden="true" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="'+(dir<0?'M15 5l-7 7 7 7':'M9 5l7 7-7 7')+'"/></svg>'
  button.onclick=()=>track.scrollBy({left:dir*track.clientWidth*.85,behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'})
  steps.append(button)
 }
 function update(){
  const end=track.scrollWidth-track.clientWidth
  steps.hidden=end<=1
  steps.firstChild.disabled=track.scrollLeft<=1
  steps.lastChild.disabled=track.scrollLeft>=end-1
 }
 track.addEventListener('scroll',update,{passive:true})
 const resize=new ResizeObserver(update)
 resize.observe(track)
 new MutationObserver(update).observe(track,{childList:true})
 requestAnimationFrame(update)
}

function libraryReview({pod,source,tracks,drawer,read,write,played,position,artwork},page){
 const html=`
 <div class="audit">
 <div role="status"></div>
 <div class="auditBar"><input aria-label="Search collection" type="search" placeholder="Search titles, tags, genres…"><select aria-label="Filter library"></select><button data-save>Save collection</button></div>
 <div class="auditBar" data-saved></div>
 <details><summary>Playback sync · Plex and Jellyfin</summary>
 <div data-mappings></div><p data-report role="status"></p><p>Sync uses your download folder automatically. Compare files previews exact paths. Saved links and unique metadata matches also work during sync.</p>
 <div class="auditBar"><select aria-label="Media server"><option>Plex</option><option>Jellyfin</option></select><button data-find>Find libraries</button></div>
 <fieldset hidden><label>Library<select data-lib></select></label><label>Jellyfin user<select data-user></select></label>
 <label>Download folder<select data-root></select></label>
 <details data-override><summary>Different server path</summary><label>Server folder (optional)<input data-map list="remotePaths"></label><datalist id="remotePaths"></datalist><small>Only needed when the same files appear at a different path, for example in Docker.</small></details>
 <button data-check>Compare files</button></fieldset>
 <p role="status" data-note></p><button hidden data-sync>Import progress</button><div data-options hidden><label>Check for changes<select data-minutes><option value="1">Every minute</option><option value="5" selected>Every 5 minutes</option><option value="15">Every 15 minutes</option><option value="30">Every 30 minutes</option><option value="60">Every hour</option></select></label><button class="primary" data-enable>Enable two-way sync</button><small>One shared playback profile per app. Only connect your own accounts. For podcasts, enable track progress on Plex.</small></div><div data-files></div></details>
 <label>Poster size <input type="range" min="110" max="260" step="10" value="${read('poster',160)||160}"></label>
 <div data-rows></div></div>`
 const d=page||drawer('Library review',html)
 if(page)page.innerHTML=html
 const $=s=>d.querySelector(s),btn=(label,fn)=>{const b=document.createElement('button');b.type='button';b.textContent=label;b.onclick=fn;return b}
 const filter=$('select'),search=$('input'),saved=read('collections',[])
 const fmt=n=>n>=2**30?(n/2**30).toFixed(2)+' GiB':Math.ceil(n/2**20)+' MiB'
 const seen=new Map(),files=[],roots=new Set()
 const rows=source().map(c=>{
  const all=tracks(c)||[],flags=[],name=c.Title||'',ids=c.Details?.Externals||{}
  const signatures=[c.Kind+' '+name.toLowerCase().replace(/[^\p{L}\p{N}]+/gu,' ')]
  if(ids.TheTVDB)signatures.push('tvdb:'+ids.TheTVDB)
  if(pod&&c.Source)signatures.push('feed:'+c.Source)
  for(const s of signatures)seen.set(s,(seen.get(s)||0)+1)
  if(!artwork(c.ID)&&!(c.CustomArt||c.DirectoryArt||c.Art||c.Avatar||c.Details?.Image?.Medium))flags.push('Missing artwork')
  if(pod?!c.Author:(!ids.TheTVDB&&c.Kind==='TV Shows'))flags.push('Missing metadata')
  if(all.some(v=>v.Missing||v.Status==='Failed'))flags.push('Missing or failed')
  if(all.some(v=>v.Status==='Downloaded'&&!played(c,v)))flags.push('Unfinished')
  let bytes=0,n=0,days=Infinity
  for(const v of all){
   if(v.Status!=='Downloaded'){
    if(v.Expires){const diff=Math.ceil((Date.parse(v.Expires)-Date.parse(new Date().toISOString().slice(0,10)))/86400000);if(diff>=0)days=Math.min(days,diff)}
    continue
   }
   bytes+=Number(pod?v.Size:v.Bytes)||0;n++
   const path=pod?v.File:v.LocalPath&&[c.Folder,v.LocalPath].join('/')
   if(path){const base=c.Base||(pod?prefs[c.Kind]?.Root:destination(c))||'Default';roots.add(base);files.push({c,v,path,base})}
  }
  if(days<=7)flags.push('Expires within a week')
  return {c,name,flags,bytes,n,days,signatures,text:[name,c.Author,c.Tags,c.Language,c.Details?.Language,c.Details?.Genres,c.Kind,pod?'':service(c)].join(' ').toLowerCase()}
 }).sort((a,b)=>b.bytes-a.bytes)
 if(page){
  const section=$('.audit details')
  section.querySelector('summary').replaceWith(Object.assign(document.createElement('h3'),{textContent:'Playback sync'}))
  const block=document.createElement('div')
  block.className='mediaServer'
  block.append(...section.childNodes)
  $('.audit').replaceChildren(block)
  const override=block.querySelector('[data-override]')
  override.querySelector('summary').remove()
  override.replaceWith(...override.childNodes)
  block.querySelectorAll('button').forEach(b=>b.type='button')
  block.addEventListener('keydown',e=>{if(e.key==='Enter'&&e.target.tagName==='INPUT')e.preventDefault()})
 }else{
 const duplicates=new Map(),duplicateShows=new Set()
 for(const f of files){
  const size=Number(pod?f.v.Size:f.v.Bytes)
  const title=(f.v.Title||'').trim().toLowerCase()
  const keys=['path:'+f.base+'/'+f.path]
  if(size>0&&title)keys.push('episode:'+title+'|'+size)
  for(const key of keys){
   const other=duplicates.get(key)
   if(other){for(const x of [other,f])duplicateShows.add(x.c.ID)}
   else duplicates.set(key,f)
  }
 }
 for(const r of rows)if(duplicateShows.has(r.c.ID))r.flags.push('Repeated file or episode')
 for(const r of rows)if(!r.c.Monitor)r.flags.push('Unmonitored')
 for(const r of rows)if(r.signatures.some(s=>seen.get(s)>1))r.flags.push('Possible duplicate')
 for(const option of ['All titles','Missing artwork','Missing metadata','Possible duplicate','Repeated file or episode','Unmonitored','Missing or failed','Unfinished',...(pod?[]:['Expires within a week'])])filter.add(new Option(option))
 function paint(){
  const list=rows.filter(r=>r.text.includes(search.value.trim().toLowerCase())&&(!filter.selectedIndex||r.flags.includes(filter.value)))
  $('[role=status]').textContent=list.length+(list.length===1?' title':' titles')+' · '+list.reduce((n,r)=>n+r.n,0)+' downloaded · '+fmt(list.reduce((n,r)=>n+r.bytes,0))
  const host=$('[data-rows]');host.replaceChildren()
  if(!list.length)host.textContent='No titles match these filters.'
  for(const {c,name,n,bytes,flags,days} of list){
   const el=document.createElement('article'),label=document.createElement('div'),meta=document.createElement('small')
   label.textContent=name;meta.textContent=[n+' files',fmt(bytes),...flags.map(f=>f.startsWith('Expires')?'Expires '+(days? 'in '+days+'d':'today'):f)].join(' · ')
   label.append(meta)
   el.append(label,btn(pod?'Edit':c.Kind==='TV Shows'||c.Kind==='Movies'?'Fix match':'Edit',()=>{d.close();if(pod)editor(c);else configureItem(c,false,true)}))
   host.append(el)
  }
 }
 function collections(){
  const bar=$('[data-saved]');bar.replaceChildren()
  saved.forEach(({name,q,f},i)=>{
   const remove=btn('×',()=>{saved.splice(i,1);write('collections',saved);collections()})
   remove.setAttribute('aria-label','Remove '+name)
   bar.append(btn(name,()=>{search.value=q;filter.value=f;paint()}),remove)
  })
 }
 $('[data-save]').onclick=()=>{const name=prompt('Collection name',search.value||filter.value)?.trim();if(name){saved.push({name,q:search.value,f:filter.value});write('collections',saved);collections()}}
 search.oninput=filter.onchange=paint;paint();collections()
 $('[type=range]').oninput=e=>{write('poster',+e.target.value);document.body.style.setProperty('--review-size',e.target.value+'px');document.body.classList.add('sized')}
 }
 const server=$('[aria-label="Media server"]'),lib=$('[data-lib]'),user=$('[data-user]'),local=$('[data-root]'),map=$('[data-map]'),note=$('[data-note]'),out=$('[data-files]'),sync=$('[data-sync]'),fields=$('fieldset')
 const query=Index=>pod?api('mediaIndex',{Index}):api('media-index',Index)
 const norm=s=>s.replaceAll('\\','/').replace(/\/+/g,'/').replace(/\/$/,'')
 let data,epoch=0
 function clear(){epoch++;sync.hidden=true;$('[data-options]').hidden=true;out.replaceChildren();note.textContent='';fields.disabled=false}
 function reset(){clear();fields.hidden=true}
 if(page?.dataset.provider){
  server.value=page.dataset.provider
  server.hidden=true
 }
 server.onchange=reset
 for(const root of roots)local.add(new Option(root))
 const syncHost=$('[data-mappings]'),syncMsg=$('[data-report]'),enabler=$('[data-enable]')
 const requestSync=q=>pod?api('playbackSync',{Sync:q}):api('playback-sync',q)
 const describe=m=>(m.Played?'Played':'Unplayed')+(m.MS?' · '+Math.floor(m.MS/60000)+':'+String(Math.floor(m.MS/1000)%60).padStart(2,'0'):'')
 function renderLinks(el,review,action){
  const search=document.createElement('input'),list=document.createElement('div')
  search.type='search';search.placeholder='Filter by file or match method';search.setAttribute('aria-label',search.placeholder)
  const rows=[...(review.Rows||[])].sort((a,b)=>Number(!!a.ID)-Number(!!b.ID))
  const options=review.Options||[]
  function paintRows(limit=30){
   list.replaceChildren()
   const q=search.value.toLowerCase()
   const filtered=rows.filter(x=>[x.Path,x.Target,x.Method].join(' ').toLowerCase().includes(q))
   if(!filtered.length)list.textContent='No matching files.'
   for(const row of filtered.slice(0,limit)){
    const card=document.createElement('div'),label=document.createElement('strong'),target=document.createElement('small')
    card.className='mediaLink';label.textContent=row.Path
    target.textContent=row.Method+(row.ID?' · '+row.Target+' · ID '+row.ID:'')
    card.append(label,target)
    const Key=row.Key
    if(row.ID)card.append(btn('Unlink',()=>action('unlink',{Key})))
    else if(row.Method==='Excluded')card.append(btn('Allow matching',()=>action('auto',{Key})))
    else if(options.length){
     const details=document.createElement('details'),summary=document.createElement('summary')
     const find=document.createElement('input'),select=document.createElement('select')
     summary.textContent=row.Suggest?'Review suggested match':'Choose server file'
     find.type='search';find.placeholder='Search server files';find.setAttribute('aria-label',find.placeholder)
     select.setAttribute('aria-label','Server file for '+row.Path)
     const link=btn('Link file',async()=>{
      const v=options.find(x=>x.ID===select.value)
      if(v&&await arrConfirm('Link file','Sync playback for these files on the next check?\n\n'+row.Path+'\n↔ '+ (v.Path||v.Title||v.ID)))action('link',{Key,Target:v.ID,TargetPath:v.Path})
     })
     function results(){
      const query=find.value.toLowerCase()
      const choices=options.filter(x=>(x.Path+' '+x.Title+' '+x.ID).toLowerCase().includes(query)).slice(0,60)
      const suggested=!query&&options.find(x=>x.ID===row.Suggest)
      if(suggested&&!choices.includes(suggested))choices.unshift(suggested)
      select.replaceChildren(new Option('Choose a file',''),...choices.map(x=>new Option((x.Path||x.Title||'Server item')+' · '+x.ID,x.ID)))
      select.value=suggested?suggested.ID:'';link.disabled=!select.value
     }
     details.ontoggle=()=>{if(details.open&&!select.length)results()}
     find.oninput=results;select.onchange=()=>link.disabled=!select.value
     details.append(summary,find,select,link);card.append(details)
    }
    list.append(card)
   }
   if(filtered.length>limit)list.append(btn('Show more',()=>paintRows(limit+30)))
  }
  search.oninput=()=>paintRows();paintRows();el.append(search,list)
 }
 function showMappings(list){
  if(page?.dataset.provider)list=(list||[]).filter(x=>x.Query.Server===server.value)
  syncHost.replaceChildren()
  if(!list?.length)syncHost.textContent='No libraries connected for playback sync.'
  for(const entry of list||[]){
   const el=document.createElement('section'),buttons=document.createElement('div')
   buttons.className='auditBar'
   const text=(tag,s)=>{const a=document.createElement(tag);a.textContent=s;el.append(a)}
   text('b',entry.Label+' · '+(entry.Paused?'Paused':'Every '+entry.Minutes+' min'))
   text('small',(entry.Host?entry.Host+' · ':'')+entry.Local+(entry.Remote!==entry.Local?' ↔ '+entry.Remote:''))
   text('small',entry.Checked?new Date(entry.Checked*1000).toLocaleString()+' · '+entry.Matched+' matched · '+entry.Imported+' received · '+entry.Exported+' sent · '+entry.Skipped+' unmatched':'Waiting for first check')
   if(entry.Error)text('p',entry.Error)
   const action=(Op,extra={})=>changeSync({Op,ID:entry.ID,...extra})
   const interval=$('[data-minutes]').cloneNode(true)
   interval.removeAttribute('data-minutes');interval.value=entry.Minutes
   interval.setAttribute('aria-label','Sync interval for '+entry.Label)
   interval.onchange=()=>action('interval',{Minutes:Number(interval.value)})
   buttons.append(interval,btn('Review matches',()=>action('inspect')))
   if(!entry.Paused)buttons.append(btn('Sync now',()=>action('run')))
   buttons.append(btn(entry.Paused?'Resume':'Pause',()=>action(entry.Paused?'resume':'pause')),btn('Disconnect',async()=>{if(await arrConfirm('Disconnect','Stop syncing '+entry.Label+'? Playback history will be kept.'))action('remove')}))
   el.append(buttons)
   if(entry.Review)renderLinks(el,entry.Review,action)
   if(entry.History?.length){
    const history=document.createElement('details'),title=document.createElement('summary')
    title.textContent='Sync history';history.append(title)
    for(const h of entry.History){
     const line=document.createElement('small')
     line.textContent=new Date(h.Time*1000).toLocaleString()+' · '+h.Matched+' matched · '+h.Skipped+' unmatched · '+h.Imported+' received · '+h.Exported+' sent · '+h.Conflicts+' conflicts '+(h.Error||'')
     history.append(line)
    }
    el.append(history)
   }
   for(const issue of entry.Conflicts||[]){
    text('p','Conflicting changes · '+issue.Path)
    const row=document.createElement('div');row.className='auditBar'
    for(const [Choice,name,m] of [['push','Keep local',issue.Local],['pull','Keep server',issue.Remote]]){
     const control=btn(name+' · '+describe(m),()=>action('resolve',{Choice,Conflict:issue.ID}))
     control.disabled=entry.Paused;row.append(control)
    }
    el.append(row)
   }
   syncHost.append(el)
  }
 }
 async function changeSync(q){
  syncHost.inert=true;syncMsg.textContent='Checking playback…'
  try{
   let list=await requestSync(q)
   if(q.Op==='enable'){
    showMappings(list)
    const entry=list.find(x=>x.Local===q.Local&&x.Query.Server===q.Server&&x.Query.Library===q.Library)
    if(entry)list=await requestSync({Op:'run',ID:entry.ID})
   }
   showMappings(list);syncMsg.textContent=''
   if(['enable','run','resolve','remove'].includes(q.Op)){if(pod)await load();else await syncLibraryPlayback()}
  }catch(e){syncMsg.textContent=e.message}
  finally{syncHost.inert=false}
 }
 requestSync({Op:'status'}).then(showMappings).catch(e=>syncMsg.textContent=e.message)
 enabler.onclick=async()=>{
  const plex=server.value==='Plex'
  const Label=server.value+' · '+lib.selectedOptions[0].text+' · '+(plex?'Connected account':user.selectedOptions[0].text)
  if(!await arrConfirm('Enable sync','Enable two-way playback sync for '+Label+'? This shares the app’s library history with this account. Progress on only one side will copy to the other. Conflicting histories require review.'+(!pod?' Existing playback in this browser will seed files without server history.':'')))return
  const root=local.value
  const q={Op:'enable',Machine:data.Machine||'',Server:server.value,Library:lib.value,Kind:data.Libraries[lib.selectedIndex].Kind,User:user.value,Local:root,Remote:map.value.trim(),Minutes:Number($('[data-minutes]').value),Label}
  enabler.disabled=fields.disabled=server.disabled=$('[data-find]').disabled=true
  try{
   if(!pod)for(const {c,v,base} of files){
    if(base!==root||!v.LocalRevision||v.WatchRevision===v.LocalRevision)continue
    const saved=localStorage.getItem(positionKey(c,v))
    if(saved==='done'||Number(saved)>0)await saveWatch(c,v,saved,true)
   }
   await changeSync(q)
  }catch(e){syncMsg.textContent=e.message}
  finally{enabler.disabled=fields.disabled=server.disabled=$('[data-find]').disabled=false}
 }
 const serverFolder=()=>map.value.trim()||local.value
 function suggest(){
  clear()
  const paths=data.Libraries[lib.selectedIndex]?.Paths||[]
  $('#remotePaths').replaceChildren(...paths.map(p=>new Option(p,p)))
  local.parentElement.hidden=roots.size===1
  map.value='';map.placeholder=local.value
  if(!page)$('[data-override]').open=false
 }
 lib.onchange=()=>{
  const paths=data.Libraries[lib.selectedIndex]?.Paths||[]
  const candidates=[...roots].filter(r=>paths.some(p=>norm(r)===norm(p)||norm(r).startsWith(norm(p)+'/')))
  if(candidates.length===1)local.value=candidates[0]
  suggest()
 }
 local.onchange=suggest;user.onchange=map.oninput=clear
 $('[data-find]').onclick=async()=>{
  reset();const id=epoch
  d.querySelector('.serverInfo')?.remove();note.textContent='Finding libraries…'
  try{
   const begin=performance.now(),result=await query({Server:server.value})
   if(id!==epoch)return
   data=result
   try{localStorage.setItem((pod?'podarr':'playarr')+'.lastServer.'+server.value,new Date().toISOString())}catch{}
   const info=d.querySelector('.serverInfo')||document.createElement('small')
   info.className='serverInfo';note.before(info)
   info.textContent=[server.value,result.Version,Math.round(performance.now()-begin)+' ms','Connected '+new Date().toLocaleString()].filter(Boolean).join(' · ')
   if(!data.Libraries?.length)throw Error('No libraries found.')
   lib.replaceChildren(...data.Libraries.map(l=>new Option(l.Name,l.ID)))
   user.parentElement.hidden=server.value==='Plex'
   user.replaceChildren(...(data.Users||[]).map(u=>new Option(u.Name,u.ID)))
   if(!user.parentElement.hidden&&!user.length)throw Error('No accessible Jellyfin users.')
   if(!roots.size)throw Error('Download a file before comparing libraries.')
   fields.hidden=false;lib.onchange()
  }catch(e){if(id===epoch){
   const last=localStorage.getItem((pod?'podarr':'playarr')+'.lastServer.'+server.value)
   note.textContent=e.message+(last?' · Last connection in this browser '+new Date(last).toLocaleString():'')
  }}
 }
 $('[data-check]').onclick=async()=>{
  clear();const id=epoch,remote=new Map(),changes=[],plex=server.value==='Plex'

  fields.disabled=true
  try{
   let Offset=0
   do{
    note.textContent='Checking files… '+Offset
    const batch=await query({Server:server.value,Library:lib.value,Kind:data.Libraries[lib.selectedIndex].Kind,User:user.value,Offset})
    if(id!==epoch||!(page?d.isConnected:d.open))return
    for(const item of batch.Items||[]){const path=norm(item.Path);remote.set(path,remote.has(path)?null:item)}
    Offset=batch.Next
   }while(Offset)

   let found=0
   const subset=files.filter(f=>f.base===local.value)
   for(const {c,v,path} of subset){
    const target=norm(serverFolder()+'/'+path),item=remote.get(target),row=document.createElement('p')
    row.textContent=(item?(item.Played?'Played':'Available'):item===null?'Ambiguous':'Not found')+' · '+path+' '
    if(item){
     const here=played(c,v)?'Played':position(c,v)>0?Math.floor(position(c,v))+'s':'Unplayed'
     row.textContent=path+' · Local '+here+' ↔ '+server.value+' '+(item.Played?'Played':item.Seconds>0?Math.floor(item.Seconds)+'s':'Unplayed')+' '
     found++
     if(!played(c,v)&&(item.Played||item.Seconds>(position(c,v)||0)))changes.push({c,v,item})
     if(item.ID&&(!plex||data.Machine)){
      const a=document.createElement('a');a.target='_blank';a.rel='noopener noreferrer';a.textContent='Open ↗'
      a.href=data.Base+(plex?'/web/index.html#!/server/'+encodeURIComponent(data.Machine)+'/details?key='+encodeURIComponent('/library/metadata/'+item.ID):'/web/index.html#!/details?id='+encodeURIComponent(item.ID))
      row.append(a)
     }
    }
    out.append(row)
   }
   note.textContent=found+' of '+subset.length+' exact paths · '+changes.length+' playback updates'
   $('[data-options]').hidden=!subset.length
   sync.hidden=!changes.length
   sync.onclick=async()=>{
    if(!await arrConfirm('Import progress','Import '+changes.length+' playback updates '+(pod?'into PodArr?':'into PlayArr?')))return
    sync.hidden=true;let done=0
    try{
     for(const {c,v,item} of changes){
      if(id!==epoch||!(page?d.isConnected:d.open))break
      if(pod)await api('progress',{ID:c.ID,Episode:v.ID,RemoteImport:true,Monitor:item.Played,Position:item.Played?0:item.Seconds,PlayLength:v.PlayLength})
      else {const value=item.Played?'done':String(item.Seconds);localStorage.setItem(positionKey(c,v),value);await saveWatch(c,v,value)}
      done++
     }
     if(id===epoch)note.textContent='Imported '+done+' updates.'
    }catch(e){note.textContent=done+' imported. '+e.message}finally{if(pod)await load();else render()}
   }
  }catch(e){if(id===epoch)note.textContent=e.message}finally{if(id===epoch)fields.disabled=false}
 }
}

function libraryDock({pod,read}){
 const dock=document.createElement('div')
 dock.className='libraryDock'
 const posterSize=Number(read('poster',0))
 if(Number.isFinite(posterSize)&&posterSize>0){
  document.body.style.setProperty('--review-size',posterSize+'px')
  document.body.classList.add('sized')
 }
 for(const name of ['Home','Discover','Library','Queue']){
  const b=document.createElement('button')
  b.textContent=name
  b.onclick=()=>document.querySelector('nav ['+(pod?'data-view':'data-act')+'="'+name+'"]')?.click()
  dock.append(b)
 }
 document.body.append(dock)
 return view=>{for(const b of dock.children)b.setAttribute('aria-current',String(b.textContent===view||(b.textContent==='Library'&&['Audio','Video','All'].includes(view))))}
}

function playerMarks(d,p,c,v,read,write){
 const key='marks.'+JSON.stringify([c.ID,v.ID]),marks=read(key,[])
 const bar=document.createElement('div'),add=document.createElement('button'),list=document.createElement('div')
 bar.className='auditBar';list.className='auditBar';add.textContent='Bookmark position'
 d.querySelector('.neighbors').after(bar,list);bar.append(add)
 function paint(){
  list.replaceChildren()
  for(const stamp of marks){
   const jump=document.createElement('button'),remove=document.createElement('button')
   jump.textContent=Math.floor(stamp/60)+':'+String(stamp%60).padStart(2,'0')
   jump.onclick=()=>{p.currentTime=stamp;d.close()}
   remove.textContent='×';remove.setAttribute('aria-label','Remove bookmark at '+jump.textContent)
   remove.onclick=()=>{marks.splice(marks.indexOf(stamp),1);write(key,marks);paint()}
   list.append(jump,remove)
  }
 }
 add.onclick=()=>{const t=Math.floor(p.currentTime);if(!marks.includes(t)){marks.push(t);marks.sort((a,b)=>a-b);write(key,marks);paint()}}
 paint()
 if(p.tagName!=='AUDIO'||!window.AudioContext)return
 const skip=document.createElement('button')
 bar.append(skip)
 function label(){skip.textContent=p.silence?.enabled?'Disable silence compression':'Shorten silence';skip.setAttribute('aria-pressed',String(!!p.silence?.enabled))}
 label()
 skip.onclick=async()=>{
  try{
   if(!p.silence){
    const ctx=new AudioContext(),meter=ctx.createAnalyser(),src=ctx.createMediaElementSource(p)
    src.connect(ctx.destination);src.connect(meter)
    const s=p.silence={ctx,enabled:false},data=new Float32Array(meter.fftSize)
    let quiet=0
    const timer=setInterval(()=>{
     if(!p.isConnected){clearInterval(timer);ctx.close();return}
     if(!s.enabled||ctx.state!=="running"||p.seeking||p.paused||p.ended||p.readyState<3){quiet=0;return}
     meter.getFloatTimeDomainData(data)
     if(data.some(x=>Math.abs(x)>.006))quiet=0
     else if(++quiet>6&&p.currentTime+.12<p.duration){p.currentTime+=.08}
    },60)
   }
   await p.silence.ctx.resume();p.silence.enabled=!p.silence.enabled;label()
  }catch{skip.textContent='Audio analysis unavailable';skip.disabled=true}
 }
}

// Each poster settles independently, including cached and lazy-loaded images.
;(()=>{
 const selector='.art>img,.discoveryCard .cover>img,.libopen>img,.arrFeature>img:not(.arrHaze),.hero>img.cover'
 function track(img){
  if(!img.matches(selector))return
  const pending=!img.complete&&!!img.getAttribute('src')
  img.classList.toggle('arrArtPending',pending)
  if(pending)img.setAttribute('aria-busy','true')
  else img.removeAttribute('aria-busy')
 }
 function settle(e){
  const img=e.target
  if(!(img instanceof HTMLImageElement))return
  const wasPending=img.classList.contains('arrArtPending')
  track(img)
  if(wasPending&&e.type==='load'&&img.animate&&!matchMedia('(prefers-reduced-motion: reduce)').matches)img.animate([{opacity:.15},{opacity:1}],{duration:220,easing:'ease-out'})
 }
 document.addEventListener('load',settle,true)
 document.addEventListener('error',settle,true)
 new MutationObserver(records=>{
  for(const record of records){
   if(record.type==='attributes'){
    if(record.target instanceof HTMLImageElement)track(record.target)
    continue
   }
   for(const node of record.addedNodes){
    if(node instanceof HTMLImageElement)track(node)
    else if(node.nodeType===1)node.querySelectorAll('img').forEach(track)
   }
  }
 }).observe(document.body,{childList:true,subtree:true,attributes:true,attributeFilter:['src']})
})()

function renameDrawer(plan,apply){
 const files=plan.Files||[],d=document.createElement('dialog')
 d.className='arrDrawer extraPanel renameDrawer'
 d.setAttribute('aria-label','Rename preview')
 d.innerHTML=`<header><h2>Rename preview</h2><button type="button">Close</button></header>
 <section><p>${esc([plan.Base,plan.Current].filter(Boolean).join('/'))}</p>
 ${plan.Folder?`<label class="renameRow folderChange"><input type="checkbox" data-folder><span><b>Rename folder</b><small>${esc(plan.Current)}</small></span><span>${esc(plan.Folder)}</span></label><small>Renaming the folder moves everything inside it, including unselected files.</small>`:''}
 ${files.length?`<label class="renameRow renameAll"><input type="checkbox" data-all><b>Select all files</b><b>Proposed name</b></label>`: '<p>No filename changes.</p>'}
 ${files.map((f,i)=>`<label class="renameRow"><input type="checkbox" data-index="${i}" ${f.Note?'disabled':''}><span>${esc(f.Current)}</span><span>${esc(f.Proposed||'—')}${f.Note?'<small>'+esc(f.Note)+'</small>':''}</span></label>`).join('')}
 </section><footer><span role="status"></span><button class="primary" disabled>Rename selected</button></footer>`
 const get=s=>d.querySelector(s),all=get('[data-all]'),folder=get('[data-folder]'),submit=get('footer button'),status=get('[role=status]')
 const choices=[...d.querySelectorAll('[data-index]:enabled')]
 const selected=()=>choices.filter(el=>el.checked).map(el=>Number(el.dataset.index))
 function refresh(){
  const n=selected().length
  if(all){all.disabled=!choices.length;all.checked=n>0&&n===choices.length;all.indeterminate=n>0&&n<choices.length}
  status.textContent=n+' of '+choices.length+' files selected'+(folder?.checked?' + folder':'')
  submit.disabled=!n&&!folder?.checked
 }
 if(all)all.onchange=()=>choices.forEach(el=>el.checked=all.checked)
 d.onchange=refresh
 get('header button').onclick=()=>d.close()
 d.onclose=()=>d.remove()
 submit.onclick=async()=>{
  const indexes=selected(),to=folder?.checked?plan.Folder:''
  if(!await arrConfirm('Rename','Rename '+[indexes.length?indexes.length+' selected file'+(indexes.length===1?'':'s'):'',to?'the entire folder to “'+to+'”':''].filter(Boolean).join(' and ')+' on disk?'))return
  submit.disabled=true;get('section').inert=true;status.textContent='Renaming…'
  try{await apply(indexes,to);d.close()}catch(e){status.textContent=e.message+' Reopen the preview to retry.'}
 }
 document.body.append(d);refresh();d.showModal()
}


// A single, cached snapshot for the dashboard, title and queue.
function libraryHub({pod,root,drawer,source,tracks,read,write}){
 const request=(Op,fields={})=>pod?api('playbackSync',{Sync:{Op,...fields}}):api('playback-sync',{Op,...fields})
 const stamp=t=>t?new Date(t*1000).toLocaleString(undefined,{dateStyle:'short',timeStyle:'short'}):'Waiting for sync'
 const message=e=>pod?notify(e.message,'error'):error(e)
 let snapshot,updated=0,pending
 const nodes=()=>root.querySelectorAll('[data-linked-poster],[data-server-title],[data-queue-clock],[data-library-health]')
 function paint(){
  if(!snapshot)return
  const h=snapshot,linked=new Map(),last=new Map()
  for(const l of h.Links||[]){
   if(!linked.has(l.Show))linked.set(l.Show,new Set())
   linked.get(l.Show).add(l.Server)
   const k=l.Show+'|'+l.Server;last.set(k,Math.max(last.get(k)||0,l.Checked||0))
  }
  for(const node of nodes()){
   if(node.hasAttribute('data-linked-poster')){
    const names=linked.get(node.dataset.linkedPoster)
    node.hidden=!names;node.textContent=names?[...names].join(' · '):''
    if(names)node.title=[...names].map(server=>server+' · '+stamp(last.get(node.dataset.linkedPoster+'|'+server))).join(' / ')
   }else if(node.matches('[data-queue-clock]')){
    const held=h.Until>Date.now()/1000
    node.textContent=held?'New downloads paused until '+stamp(h.Until)+' · Resume':'Pause new downloads until…'
    node.dataset.resume=held?'yes':'no'
   }else if(node.hasAttribute('data-library-health')){
    const warnings=[h.Missing&&h.Missing+' missing',h.Issues&&h.Issues+' sync errors',h.Skipped&&h.Skipped+' unmatched',h.Conflicts&&h.Conflicts+' conflicts'].filter(Boolean)
    const capacity=Object.entries(h.Free||{}).map(([path,n])=>{
     const used=h.Used?.[path]||0,count=h.FileCount?.[path]||0
     const estimate=count&&used?' · About '+Math.floor(n/(used/count)).toLocaleString()+' more files at the current average size':''
     return '<small>'+esc(path)+' · '+(used/1073741824).toFixed(2)+' GiB tracked · '+(n/1073741824).toFixed(1)+' GiB free'+estimate+'</small>'
    }).join('')
    node.innerHTML='<h3>Library health</h3>'+capacity+'<div class="actions"><button data-health>Live health</button><button data-audit-disk>Check files</button><button data-to-servers>Connections</button></div>'+(warnings.length?'<p class="hubWarning">'+warnings.join(' · ')+'</p>':'')
   }else{
    const id=node.dataset.serverTitle,links=(h.Links||[]).filter(l=>l.Show===id)
    node.hidden=!links.length
    if(!links.length)continue
    const target=node.dataset.next
    const servers=[...new Set(links.map(l=>l.Server))]
    const chosen=servers.map(s=>links.find(l=>l.Server===s&&l.Item===target)||links.find(l=>l.Server===s))
    const actions=chosen.map(l=>l.Link&&l.Item===target?'<a class="hubLink" rel="noopener noreferrer" target="_blank" href="'+esc(l.Link)+'">Open in '+esc(l.Server)+' ↗</a>':'<span class="hubLink">'+esc(l.Server)+' linked</span>').join('')
    const seen=chosen.filter(l=>l.Item===target&&l.Origin).sort((a,b)=>b.Checked-a.Checked)[0]
    node.innerHTML=actions+'<button data-linked-files>Linked files</button>'+(links.some(x=>!x.Paused)?'<button data-hub-run title="Check the linked libraries">Sync now</button>':'<small>Sync paused</small>')+'<small>Last check · '+stamp(Math.max(...chosen.map(x=>x.Checked)))+(seen?' · From '+esc(seen.Origin):'')+'</small>'
   }
  }
 }
 async function refresh(force=false){
  if(!nodes().length)return
  if(!force&&snapshot&&Date.now()-updated<45000){paint();return}
  if(pending)return pending
  pending=request('capacity').then(h=>{snapshot=h;updated=Date.now();paint()}).catch(()=>{for(const n of nodes())if(!snapshot)n.textContent='Library status unavailable'}).finally(()=>pending=null)
  return pending
 }
 let page=''
 let frame
 const schedule=()=>{
  if(frame)return
  frame=requestAnimationFrame(()=>{
  frame=0
  for(const el of root.querySelectorAll('.libopen[data-c],.podOpen')){
   const id=el.dataset.c||el.closest('[data-id]')?.dataset.id
   const quick=el.closest('article')?.querySelector('.quick')
   if(!quick||quick.querySelector('[data-peek]'))continue
   const b=document.createElement('button');b.type='button';b.dataset.peek=id
   b.title='Quick preview';b.setAttribute('aria-label','Quick preview')
   b.innerHTML='<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M2 12Q12 -3 22 12Q12 27 2 12Z"/><circle cx="12" cy="12" r="3"/></svg>'
   b.onclick=e=>{
    e.preventDefault();e.stopPropagation()
    const c=source().find(x=>x.ID===id);if(!c)return
    const list=tracks(c),saved=list.filter(v=>v.Status==='Downloaded')
    const panel=drawer(c.Title,'<p style="overflow-wrap:anywhere">'+esc(mediaPath(c))+'</p><p>'+esc([c.Kind,c.Author,c.Monitor?c.Mode||'Monitored':'Manual'].filter(Boolean).join(' · '))+'</p><p>'+esc(String(c.Description||c.Overview||'').slice(0,800))+'</p><p>'+saved.length+' of '+list.length+' downloaded</p><button class="primary">Open details</button>')
    panel.querySelector('.primary').onclick=()=>{panel.close();el.click()}
   }
   quick.append(b)
  }
  const next=root.querySelector('.startHere[data-track]')?.dataset.track
  if(next)for(const row of root.querySelectorAll('.row[data-v],.row[data-episode]'))row.classList.toggle('resumeRow',(row.dataset.v||row.dataset.episode)===next)
  const current=root.querySelector('[data-server-title]')?.dataset.serverTitle||''
  const changed=page!==current
  page=current
  refresh(changed)
 })
 }
 setInterval(()=>{if(!document.hidden&&nodes().length)refresh()},45000)
 function chooseTime(){
  const d=drawer('Pause new downloads','<p>Active downloads will finish. The queue resumes automatically, even if this browser closes. Individually paused items stay paused.</p><label>Resume at<input type="datetime-local"></label><p role="status"></p><button class="primary">Pause queue</button>')
  const field=d.querySelector('input'),future=new Date(Date.now()+3600000)
  field.value=new Date(+future-future.getTimezoneOffset()*60000).toISOString().slice(0,16)
  d.querySelector('.primary').onclick=async()=>{
   try{const Until=Math.floor(new Date(field.value).getTime()/1000)
    if(!Until||Until<=Date.now()/1000)throw Error('Choose a time in the future.')
    await request('timer',{Until});d.close();await refresh(true)
   }catch(e){d.querySelector('[role=status]').textContent=e.message}
  }
 }
 async function audit(){
  const d=drawer('Library file check','<p role="status">Checking tracked files and folder permissions…</p><div class="hubReport"></div>')
  const report=d.querySelector('.hubReport'),status=d.querySelector('[role=status]')
  try{
   const h=await request('audit')
   status.textContent=h.Limited?'Showing the first 150 findings.':h.Findings?.length?h.Findings.length+' findings. Review untracked files before importing.':'No file or permission issues found in title folders.'
   for(const text of h.Findings||[]){const p=document.createElement('p');p.textContent=text;report.append(p)}
  }catch(e){status.textContent=e.message}
 }
 function review(id,links){
  const c=source().find(x=>x.ID===id)
  if(!c)return
  const d=drawer('Linked files','<p>Playback links for '+esc(c.Title)+'</p><div class="hubReport"></div>')
  const list=d.querySelector('.hubReport'),names=new Map(tracks(c).map(v=>[v.ID,v.Title]))
  list.innerHTML=links.map(l=>'<p><b>'+esc(names.get(l.Item)||l.Item)+'</b><br>'+(l.Link?'<a rel="noopener noreferrer" target="_blank" href="'+esc(l.Link)+'">Open in '+esc(l.Server)+' ↗</a>':esc(l.Server))+' · '+stamp(l.Checked)+(l.Origin?' · From '+esc(l.Origin):'')+'</p>').join('')
 }
 root.addEventListener('click',async e=>{
  const b=e.target.closest('[data-queue-clock],[data-audit-disk],[data-hub-run],[data-linked-files],[data-to-servers],[data-skip-times],[data-retry-failed],[data-cache-tools],[data-guide],[data-reports]')
  if(!b)return
  e.preventDefault();e.stopImmediatePropagation()
  try{
   if(b.hasAttribute('data-guide'))return guide()
   if(b.hasAttribute('data-reports'))return reports()
   if(b.hasAttribute('data-cache-tools')){
    const {Cached}=await request('cache')
    const label=pod?'cached podcast covers':'cached provider catalogues'
    const d=drawer('Cache management','<p>'+Number(Cached)+' '+label+'. Clearing the cache fetches fresh data on demand. Library records, downloaded media and custom covers are kept.</p><p role="status"></p><button class="primary" '+(Cached?'':'disabled')+'>Clear cache</button>')
    const clear=d.querySelector('.primary')
    clear.onclick=async()=>{clear.disabled=true
     try{await request('clearCache');d.querySelector('[role=status]').textContent='Cache cleared.'}
     catch(err){d.querySelector('[role=status]').textContent=err.message;clear.disabled=false}
    }
    return
   }
   if(b.hasAttribute('data-to-servers')){
    if(pod){section='Connections';await navigate('Settings')}
    else {document.querySelector('nav [data-act="Settings"]').click();root.querySelector('[data-act="links"]')?.click()}
    return
   }
   if(b.hasAttribute('data-skip-times')){
    const key='skip.'+b.dataset.skipTimes,values=read(key,[0,0])
    const d=drawer('Skip intro and outro','<p>Applies to this podcast in this browser. Set either value to zero to turn it off.</p>'+['Intro','Outro'].map((s,i)=>'<label>'+s+' in seconds<input type="number" min="0" max="3600" required value="'+Number(values[i])+'"></label>').join('')+'<button class="primary">Save</button>')
    d.querySelector('.primary').onclick=()=>{const fields=[...d.querySelectorAll('input')];if(fields.every(x=>x.reportValidity())){write(key,fields.map(x=>x.valueAsNumber));d.close()}}
    return
   }
   if(b.hasAttribute('data-retry-failed')){
    const failed=source().flatMap(c=>tracks(c).filter(v=>v.Status==='Failed').map(v=>({Channel:c.ID,Video:v.ID})))
    if(!failed.length||!await arrConfirm('Retry all','Retry all '+failed.length+' failed downloads?'))return
    b.disabled=true
    let errors=0
    for(const job of failed)try{await command({Op:'queue',...job})}catch{errors++}
    await sync(true)
    if(errors)throw Error(errors+' downloads could not be queued. Check the source settings.')
    notifySuccess('Queued '+failed.length+' retries');return
   }
   if(b.hasAttribute('data-audit-disk'))return audit()
   if(b.hasAttribute('data-queue-clock')){
    if(b.dataset.resume!=='yes')return chooseTime()
    await request('timer',{Until:0});await refresh(true);return
   }
   const id=b.closest('[data-server-title]').dataset.serverTitle
   const links=snapshot.Links.filter(l=>l.Show===id)
   if(b.hasAttribute('data-linked-files'))return review(id,links)
   b.disabled=true;b.textContent='Syncing…'
   let problem=''
   for(const ID of new Set(links.filter(l=>!l.Paused).map(l=>l.Mapping))){
    const list=await request('run',{ID})
    problem=list.find(x=>x.ID===ID)?.Error||problem
   }
   if(pod)await load();else await sync(true)
   await refresh(true)
   if(problem)throw Error(problem)
  }catch(err){message(err)}finally{b.disabled=false;if(b.hasAttribute('data-hub-run'))b.textContent='Sync now'}
 },true)
 async function reports(){
  const d=drawer('Library activity','Loading…'),body=d.querySelector('section')
  try{
   const h=await request('reports'),points=(h.Samples||[]).reverse(),max=Math.max(1,...points.map(p=>p.Bytes))
   const size=n=>(n/1048576).toFixed(1)+' MiB'
   const list=items=>(items||[]).map(x=>'<p class="reportRow">'+(x.Bytes?'<button data-restore="'+esc(x.Name)+'">Restore</button>':'')+'<strong>'+esc(x.Name)+'</strong> '+esc(x.Outcome||[x.Kind,size(x.Bytes)].filter(Boolean).join(' · '))+'<small>'+stamp(x.At)+(x.Elapsed?' · '+x.Elapsed+' ms':'')+'</small></p>').join('')||'<p>No records yet.</p>'
   body.innerHTML='<h3>Downloaded media · '+size(points.at(-1)?.Bytes||0)+'</h3><div class="historyBars">'+points.map(p=>'<i style="height:'+Math.max(2,100*p.Bytes/max)+'%" title="'+new Date(p.At*1000).toISOString().slice(0,10)+' · '+size(p.Bytes)+'"></i>').join('')+'</div><small>Daily totals · '+points.length+' of 90 days recorded</small><h3>Database backups</h3>'+list(h.Snapshots)+'<h3>Installed builds</h3>'+list(h.Builds)+'<h3>Recent tasks</h3>'+list(h.Tasks)
   body.onclick=async e=>{
    const name=e.target.dataset.restore
    if(!name||!await arrConfirm('Restore on restart','Replace the current database with '+name+' on restart? A backup will be made first. Media files stay unchanged.'))return
    try{await request('restoreSnapshot',{Key:name});body.textContent='Backup verified. Restart the app to restore it.'}catch(err){message(err)}
   }
  }catch(err){body.textContent=err.message}
 }
 function guide(step=0){
  const steps=[['Library folders','Choose where to store downloads.','Media Management',()=>setup()],['Services','Review your preferred services.','Services',()=>dashboard('Providers')],['Downloads','New titles default to Future monitoring. Review download preferences here.','Downloads',()=>dashboard('Downloads')],['Plex and Jellyfin','Optional. Connect a server to refresh your library and sync playback.','Connections',()=>preferences('links')]]
  document.getElementById('resumeSetup')?.remove()
  const [title,desc,page,open]=steps[step]
  const d=drawer('Setup · '+(step+1)+' of 4','<h3>'+title+'</h3><p>'+desc+'</p><button data-config>Configure</button> '+(!step?'<button data-probe>Check access</button>':'')+'<p role="status"></p>'+(step?'<button data-back>Back</button> ':'')+'<button class="primary" data-next>'+(step===3?'Finish':'Next')+'</button>')
  d.querySelector('[data-config]').onclick=async()=>{
   d.close()
   const resume=document.createElement('button')
   resume.id='resumeSetup';resume.textContent='Resume setup';resume.onclick=()=>guide(step);document.body.append(resume)
   if(pod){section=page;await navigate('Settings')}else await open()
  }
  d.querySelector('[data-next]').onclick=()=>{d.close();if(step<3)guide(step+1)}
  if(step)d.querySelector('[data-back]').onclick=()=>{d.close();guide(step-1)}
  else d.querySelector('[data-probe]').onclick=async()=>{
   const out=d.querySelector('[role=status]');out.textContent='Checking…'
   try{out.textContent=(await request('folders')).Findings?.join(' · ')||'Configured folders are writable.'}catch(err){out.textContent=err.message}
  }
 }
 return {guide,schedule,skip:id=>read('skip.'+id,[0,0])}
}

function arrConfirm(label,message,{drawer=false}={}){
 return new Promise(resolve=>{
  const d=document.createElement('dialog')
  d.className='arrConfirm';d.setAttribute('aria-label',label)
  d.innerHTML='<h2></h2><p></p><div><button type="button" autofocus>Cancel</button><button type="button" class="primary"></button></div>'
  d.querySelector('h2').textContent=label
  d.querySelector('p').textContent=message
  const [cancel,accept]=d.querySelectorAll('button')
  if(drawer){
   d.classList.add('updateDrawer')
   const head=document.createElement('header'),close=document.createElement('button')
   close.type='button';close.setAttribute('aria-label','Close');close.textContent='×'
   close.onclick=()=>d.close()
   head.append(d.querySelector('h2'),close);d.prepend(head)
  }
  accept.textContent=label;accept.onclick=()=>d.close('yes');cancel.onclick=()=>d.close()
  d.onclose=()=>{d.remove();resolve(d.returnValue==='yes')}
  document.body.append(d);d.showModal()
 })
}
// Browser preferences stay local to the person using this player.
function playbackChoices(d,p,read,write){
 const block=document.createElement('div')
 block.className='playerChoices'
 block.innerHTML='<label>Next episode delay <select>'+[3,5,8,15,30].map(n=>'<option value="'+n+'">'+n+' seconds</option>').join('')+'</select></label><label><input type="checkbox"> Ask before resuming</label>'
 const select=block.querySelector('select'),ask=block.querySelector('input')
 select.value=String(read('nextDelay',8));select.onchange=()=>write('nextDelay',Number(select.value))
 ask.checked=read('askResume',false);ask.onchange=()=>write('askResume',ask.checked)
 d.querySelector('.neighbors').after(block)
 if(p.audioTracks?.length>1){
  const label=document.createElement('label'),audio=document.createElement('select')
  label.textContent='Audio track ';label.append(audio);block.append(label)
  Array.from(p.audioTracks).forEach((t,i)=>audio.add(new Option(t.label||t.language||'Track '+(i+1),String(i),false,t.enabled)))
  audio.onchange=()=>{const t=p.audioTracks[+audio.value];t.enabled=true;write('audioTrack',t.language||t.label||'')}
 }
}
function rememberTracks(p,read){
 const restore=()=>{
  const text=read('captionTrack',null),audio=read('audioTrack','')
  const tracks=Array.from(p.textTracks||[]).filter(t=>['subtitles','captions'].includes(t.kind))
  const chosen=tracks.find(t=>text&&(t.language||t.label)===text)
  if(chosen||text==='off')for(const t of tracks)t.mode=t===chosen?'showing':'disabled'
  const match=Array.from(p.audioTracks||[]).find(t=>audio&&(t.language||t.label)===audio)
  if(match)match.enabled=true
 }
 p.addEventListener('loadedmetadata',restore)
 p.textTracks?.addEventListener('addtrack',restore)
}
function resumeChoice(title,pos,launch){
 const d=document.createElement('dialog')
 d.className='arrConfirm'
 d.innerHTML='<h2></h2><p></p><div><button>Cancel</button><button>Start over</button><button class="primary">Resume</button></div>'
 d.querySelector('h2').textContent=title
 d.querySelector('p').textContent='Continue from '+Math.floor(pos/60)+':'+String(Math.floor(pos%60)).padStart(2,'0')+'?'
 const [cancel,start,resume]=d.querySelectorAll('button')
 cancel.onclick=()=>d.close()
 start.onclick=()=>{d.close();launch(true)}
 resume.onclick=()=>{d.close();launch(false)}
 d.onclose=()=>d.remove();document.body.append(d);d.showModal()
}
function silenceControl(p,id,host){
 if(!window.AudioContext||!host)return
 const label=document.createElement('label'),box=document.createElement('input')
 box.type='checkbox';label.append(box,' Shorten silence');host.append(label)
 label.title='Speed up quiet passages after half a second'
 let ctx,timer,normal=1,fast=false,quiet=0
 function reset(){if(fast)p.playbackRate=normal;fast=false;quiet=0}
 function stop(){clearInterval(timer);reset()}
 function toggle(){
  stop()
  if(!box.checked)return
  try{
   if(!ctx){
    ctx=new AudioContext()
    const src=ctx.createMediaElementSource(p)
    src.connect(ctx.destination)
    const meter=ctx.createAnalyser();src.connect(meter)
    const samples=new Float32Array(meter.fftSize)
    ctx.sampleQuiet=()=>{meter.getFloatTimeDomainData(samples);return samples.every(n=>Math.abs(n)<0.003)}
   }
   ctx.resume().catch(()=>{box.checked=false;stop()})
   timer=setInterval(()=>{
    if(!p.isConnected){stop();ctx.close();return}
    if(p.paused||p.seeking||p.readyState<3||ctx.state!=='running'||!ctx.sampleQuiet()){reset();return}
    if(++quiet>=10&&!fast){normal=p.playbackRate;fast=true;p.playbackRate=Math.max(3,normal)}
   },50)
  }catch{box.checked=false;box.disabled=true;label.title='Audio analysis unavailable'}
 }
 p.addEventListener('pause',reset)
 p.releaseSilence=()=>{stop();if(ctx&&ctx.state!=='closed')ctx.close()}
 p.addEventListener('emptied',p.releaseSilence,{once:true})
 host.querySelector('#speed')?.addEventListener('change',()=>{fast=false;quiet=0})
 box.onchange=()=>{toggle();remember('Shorten.'+id,box.checked?'yes':'no')}
 if(pref('Shorten.'+id)==='yes'){box.checked=true;toggle()}
}
// Fit wide artwork without clipping faces or lettering on portrait cards.
document.addEventListener('load',e=>{
 const img=e.target
 if(!(img instanceof HTMLImageElement)||!img.matches('.libopen>img,.podOpen .art>img,.discoveryCard .cover>img'))return
 if(!img.naturalHeight||!img.clientWidth)return
 const ratio=img.naturalWidth/img.naturalHeight,frame=img.clientWidth/img.clientHeight
 if(!frame||Math.max(ratio/frame,frame/ratio)<1.32)return
 img.classList.add('fitArtwork')
 const canvas=document.createElement('canvas');canvas.width=32;canvas.height=32
 const ctx=canvas.getContext('2d')
 if(!ctx)return
 ctx.filter='blur(3px) brightness(50%)'
 ctx.drawImage(img,-6,-6,44,44)
 try{img.style.backgroundImage='url('+canvas.toDataURL()+')'}catch{img.style.backgroundColor='#172432'}
},true)
const retriedArtwork=new WeakSet()
document.addEventListener('error',e=>{
 const img=e.target
 if(!(img instanceof HTMLImageElement)||!img.matches('.libopen>img,.podOpen .art>img,.discoveryCard .cover>img')||retriedArtwork.has(img)||!img.src||img.src.startsWith('data:'))return
 retriedArtwork.add(img);e.stopImmediatePropagation()
 const src=img.src
 setTimeout(()=>{if(img.isConnected&&img.src===src&&!img.naturalWidth)img.src=src},1500)
},true)

// Keep the draft local until Apply. A slow preview must never validate newer input.
function editMediaNames(title,fields,example,apply){
 const dialog=document.createElement('dialog')
 dialog.className='arrDrawer mediaNames'
 dialog.setAttribute('aria-label',title+' naming')
 dialog.innerHTML='<header><h2></h2></header><section></section><footer><button type="button">Cancel</button><button type="button" class="primary" disabled>Apply</button></footer>'
 dialog.querySelector('h2').textContent=title+' naming'
 const body=dialog.querySelector('section'),save=dialog.querySelector('.primary')
 const inputs={},output=document.createElement('code')
 let revision=0,timer,values
 function update(){
  clearTimeout(timer)
  save.disabled=true
  const n=++revision
  values={}
  for(const {key,label,tokens,optional} of fields){
   const el=inputs[key]
   if(el.type==='checkbox'){values[key]=el.checked;continue}
   const value=values[key]=el.value.trim()
   if(!value&&optional)continue
   const rest=tokens.reduce((s,t)=>s.replaceAll('{'+t+'}',''),value)
   if(rest===value||/[{}\\/]/.test(rest)){output.textContent=label+' needs a listed variable and no path separators.';return}
  }
  output.textContent='Updating…'
  timer=setTimeout(async()=>{
   try{
    const path=await example(values)
    if(n===revision){output.textContent=path;save.disabled=false}
   }catch(e){if(n===revision)output.textContent=e.message}
  },160)
 }
 for(const f of fields){
  const block=document.createElement('div')
  block.className='namePart'
  const label=document.createElement('label'),input=document.createElement('input')
  inputs[f.key]=input
  label.textContent=f.label
  input.dataset.pattern=f.key
  label.append(input);block.append(label);body.append(block)
  if(!f.tokens){input.type='checkbox';input.checked=f.value;continue}
  input.value=f.value||'';input.spellcheck=false;input.maxLength=f.limit||220
  input.placeholder=f.optional?'Use built-in naming':''
  const help=document.createElement('small');help.textContent=f.help||''
  const tools=document.createElement('div');tools.className='nameTools'
  block.append(help,tools)
  function action(text,fn){
   const b=document.createElement('button');b.type='button';b.textContent=text;b.onclick=()=>{fn();input.focus();update()};tools.append(b)
  }
  for(const t of f.tokens){
   const token='{'+t+'}'
   action(token,()=>input.setRangeText(token,input.selectionStart,input.selectionEnd,'end'))
  }
  action('Reset',()=>input.value=f.preset||'')
  if(f.withTitle)action('Include episode title',()=>input.value=f.withTitle)
 }
 const preview=document.createElement('div')
 preview.className='namePreview';preview.textContent='Example path'
 output.setAttribute('aria-live','polite');preview.append(output);body.append(preview)
 const note=document.createElement('small');note.textContent='Apply, then save changes in Media Management. Existing files keep their names.';body.append(note)
 body.oninput=update
 dialog.querySelector('footer button').onclick=()=>dialog.close()
 save.onclick=()=>{apply(values);dialog.close()}
 dialog.onclose=()=>{clearTimeout(timer);dialog.remove()}
 document.body.append(dialog);dialog.showModal();update()
}

function mediaPath(c){
 return [c.Base,c.Folder].filter(Boolean).join('/')
}
function importPanel(kind,path){
 const d=document.createElement('dialog')
 d.className='arrDrawer extraPanel importDrawer'
 d.innerHTML='<header><h2></h2><button type="button">Close</button></header><code></code><section><div id="imports" role="region">Scanning…</div></section>'
 d.querySelector('h2').textContent='Import · '+kind
 d.setAttribute('aria-label','Import '+kind)
 d.querySelector('code').textContent=path
 d.querySelector('button').onclick=()=>d.close()
 const host=d.querySelector('#imports')
 d.onclose=()=>{host.stopPreviews?.();d.remove()}
 document.body.append(d)
 d.showModal()
 return host
}

function isYouTubePlaylist(c){
 return c?.Source?.startsWith('https://www.youtube.com/playlist?list=')||false
}

// Only mount the next page when requested so offscreen previews stay idle.
arrUI.discoveryPage=(track,title,items,render,size=12,initial=size)=>{
 if(!items.length)return
 const heading=track.previousElementSibling
 const more=document.createElement('button')
 more.type='button';more.className='discoverMore';more.textContent='Discover more'
 more.setAttribute('aria-label','Discover more · '+title)
 heading.insertBefore(more,heading.querySelector('.arrSteps'))
 function appendPage(move){
  const before=track.childElementCount
  while(items.length&&track.childElementCount-before<(move?size:Math.max(initial,size)))render(items.shift())
  if(!items.length)more.remove()
  const first=track.children[before]
  if(move&&first){
   track.scrollBy({left:first.getBoundingClientRect().left-track.getBoundingClientRect().left,behavior:'instant'})
   first.focus({preventScroll:true})
  }
 }
 more.onclick=()=>appendPage(true)
 appendPage(false)
}

arrUI.interests=(host,app,options,refresh)=>{
 const key=app+'.interests.v1'
 let saved=[]
 try{saved=[...new Set(JSON.parse(localStorage.getItem(key)).filter(t=>options.includes(t)))].slice(0,4)}catch{}
 const bar=document.createElement('div')
 bar.className='interestBar'
 const launch=document.createElement('button')
 launch.type='button'
 launch.textContent=saved.length?'Edit interests':'Personalize Discover'
 const summary=document.createElement('small')
 summary.textContent=saved.join(' · ')||'Choose topics to see first'
 bar.append(launch,summary)
 host.prepend(bar)
 launch.onclick=()=>{
  const dialog=document.createElement('dialog')
  dialog.className='interestGuide'
  dialog.setAttribute('aria-label','Personalize Discover')
  document.body.append(dialog)
  dialog.onclose=()=>dialog.remove()
  const draft=[...saved]
  function step(review){
   dialog.innerHTML='<small></small><h2 tabindex="-1"></h2><p></p><div class="interestOptions"></div><p role="status"></p><footer><button>Cancel</button><button></button><button class="primary"></button></footer>'
   dialog.querySelector('small').textContent=review?'2 of 2':'1 of 2'
   const title=dialog.querySelector('h2')
   title.textContent=review?'What should come first?':'What interests you?'
   dialog.querySelector('p').textContent=review?'Pick your first topic. Your choices are saved in this browser.':'Choose up to four topics. You can change them anytime.'
   const [cancel,back,next]=dialog.querySelectorAll('footer button')
   const status=dialog.querySelector('[role=status]')
   cancel.onclick=()=>dialog.close()
   back.textContent=review?'Back':'Clear all'
   back.onclick=()=>{if(!review)draft.length=0;step(false)}
   next.textContent=review?'Update Discover':'Next'
   function update(){
    if(!review)next.textContent=draft.length?'Next':'Use defaults'
    status.textContent=review?'First on Discover · '+draft[0]:draft.length+' of 4 selected'
    for(const b of dialog.querySelectorAll('.interestOptions button')){
     const selected=review?draft[0]===b.textContent:draft.includes(b.textContent)
     b.setAttribute('aria-pressed',String(selected))
     b.disabled=!review&&!selected&&draft.length>=4
    }
   }
   for(const topic of review?[...draft]:options){
    const b=document.createElement('button')
    b.textContent=topic
    b.onclick=()=>{
     const i=draft.indexOf(topic)
     if(i>=0)draft.splice(i,1)
     if(review)draft.unshift(topic)
     else if(i<0)draft.push(topic)
     update()
    }
    dialog.querySelector('.interestOptions').append(b)
   }
   next.onclick=()=>{
    if(!review&&draft.length)return step(true)
    try{localStorage.setItem(key,JSON.stringify(draft))}catch{status.textContent='Allow browser storage to save your interests.';return}
    dialog.close();refresh()
   }
   update();title.focus()
  }
  step(false);dialog.showModal()
 }
 return saved
}

// BrokkrMedia keeps Encoding at 99% during its separate decode check.
function verificationPercent(j){
 if(j.State!=='Encoding')return null
 const m=/^Verifying video and audio · (\d{1,3})%$/.exec(j.Detail)
 return m?Math.min(100,Number(m[1])):null
}
// Follow a download by library identity until it hands off to a specific job.
arrUI.jobProgress=function(pod,channel,episode,initial){
 const d=document.createElement('dialog')
 d.className='arrTrace'
 d.setAttribute('aria-labelledby','arrTraceTitle')
 d.innerHTML='<header><h2 id="arrTraceTitle">Job progress</h2><button type="button" aria-label="Close">×</button></header><strong></strong><p role="status"></p><ol></ol><section></section>'
 const title=d.querySelector('strong'),status=d.querySelector('p'),list=d.querySelector('ol'),info=d.querySelector('section')
 let timer,id=initial?.ID,last='',notifications=''
 const request=q=>api('transcoder',pod?{Transcoder:q}:q)
 request({Op:'routePreview'}).then(x=>{notifications=(x.Import||[]).join(', ')}).catch(()=>{})
 const item=()=>{const c=(pod?library:channels).find(c=>c.ID===channel);return (pod?c?.Episodes:c?.Videos)?.find(v=>v.ID===episode)}
 title.textContent=initial?.Title||item()?.Title||'Download'
 const source=(pod?library:channels).find(c=>c.ID===channel),download=item()
 if(source&&download){
  const extra=document.createElement('div')
  extra.className='jobExtra'
  extra.innerHTML=desk.tech(download,source)
  if(pod&&download.Description)extra.insertAdjacentHTML('beforeend','<details><summary>Show notes</summary>'+desk.rich(download.Description)+'</details>')
  d.append(extra)
 }
 d.querySelector('button').onclick=()=>d.close()
 d.onclose=()=>{clearTimeout(timer);d.remove()}
 document.body.append(d)
 d.showModal()
 function paint(j,x,v){
  const duration=n=>Math.floor(n/60)+'m '+Math.floor(n%60)+'s'
  const elapsed=(start,end)=>start&&(end||!j.FinishedAt)&&(!done||end)?duration(Math.max(0,(end||Date.now()/1000)-start)):''
  const steps=[]
  function step(label,detail=''){steps.push([label,detail])}
  let index=0,done=false,problem=false,label='',worker='',percent
  if(!j){
   if(!v){status.textContent='This item is no longer in the queue.';return}
   done=v.Status==='Downloaded'
   problem=v.Status==='Failed'
   label=done?'Imported':v.Waiting||v.Stage||v.Status
   step('Download',done||v.Status==='Processing'?'':label)
   if(v.Status==='Downloading')percent=pod?(v.Size?Math.floor(100*v.Received/v.Size):undefined):v.Progress
   if(!done)step('Check file and apply matching rules','Video conversion depends on the source and settings')
   step('Import into library')
   if(v.Status==='Processing')index=1
  }else{
   const scan=j.Op==='scan'||j.Detail==='Imported original',s=j.State,verify=verificationPercent(j)
   worker=x.Servers?.find(a=>a.Address===j.Worker)?.Name||j.Worker||''
   const local=s==='Waiting'&&!worker
   problem=['Cancelled','Failed'].includes(s)
   done=['Complete','Skipped','Eligible'].includes(s)
   label=local?'Waiting for a worker':s==='Checking'&&!scan?'Submitting to worker':s==='Encoding'?'Transcoding':s
   if(verify!==null)label=['Verifying video and audio',j.VerifyStats?.Verifier].filter(Boolean).join(' · ')
   else if(s==='Encoding'&&j.Stats?.Encoder)label+=' · '+(/vaapi|nvenc|qsv/.test(j.Stats.Encoder)?'GPU':j.Stats.Encoder==='copy'?'Stream copy':'CPU')
   if(!done&&!problem&&x.Paused)label='Queue paused · '+label
   if(j.Position&&s==='Waiting')label+=' #'+j.Position
   if(j.Target){step('Download');step('Stage outside the library folder')}
   index=steps.length
   step('Analyze file and check rules',scan&&worker?'Remote inspection':'')
   if(!scan){
    index=steps.length
    step('Queue for conversion',worker||'Local queue')
    if(['Encoding','Receiving'].includes(s))percent=j.Percent
    if(s==='Encoding')index=steps.length
    step('Transcode',[j.Output?.Video?.Codec?.toUpperCase(),elapsed(j.EncodedAt,j.VerifyAt||j.ReceiveAt||j.FinishedAt)].filter(Boolean).join(' · '))
    if(verify!==null){index=steps.length;percent=verify}
    if(j.VerificationSeen||verify!==null)step('Verify video and audio',elapsed(j.VerifyAt,j.ReceiveAt||j.FinishedAt))
    if(s==='Receiving')index=steps.length
    step('Receive and check transfer',elapsed(j.ReceiveAt,j.FinishedAt))
   }
   if(s==='Importing')index=steps.length
   if(!scan||s==='Importing'||s==='Complete')step('Import and save library record')
   if(problem){steps.splice(index);step(scan?'Inspection':'Conversion',s)}
  }
  if(done)index=steps.length
  const summary=label+(Number.isFinite(percent)?' · '+percent+'%':'')
  const details=[['Status details',j?.Detail||(!j&&v?.Error)],['Worker',worker],['Destination',j?.Target&&(j.Op==='convert'&&j.Detail!=='Imported original'?j.Target.replace(/\.[^/.]+$/,'.mp4'):j.Target)],['Remote job',j?.JobID],['Refresh after import',notifications&&notifications+' · matching libraries only, delivery unconfirmed']]
  if(j){
   const stats=verificationPercent(j)!==null?j.VerifyStats:j.Stats
   const size=n=>(n/1048576).toFixed(1)+' MiB'
   const out=j.ResultSize||j.Stats?.Bytes
   if(j.Size&&out)details.push(['Source → output',size(j.Size)+' → '+size(out)])
   if(j.Stats?.Encoder)details.push([verificationPercent(j)!==null?'Previous encoder':'Encoder',j.Stats.Encoder+(j.Stats.Fallback?' · CPU fallback':/vaapi|nvenc|qsv/.test(j.Stats.Encoder)?' · GPU':j.Stats.Encoder==='copy'?'':' · CPU')])
   if(j.FallbackReason)details.push(['Retry',j.FallbackReason])
   if(j.State==='Encoding'&&stats?.Speed>0){
    const eta=(stats.Duration-stats.Position)/stats.Speed
    details.unshift(['Current speed',[stats.FPS>0&&stats.FPS.toFixed(1)+' fps',stats.Speed.toFixed(2)+'×',eta>0&&duration(eta)+' left'].filter(Boolean).join(' · ')])
   }
  }
  const key=JSON.stringify([steps,index,problem,summary,details])
  if(key===last)return
  last=key
  status.textContent=summary
  list.replaceChildren();info.replaceChildren()
  function add(parent,tag,text){const n=document.createElement(tag);n.textContent=text;parent.append(n);return n}
  steps.forEach(([name,detail],i)=>{
   const li=add(list,'li','')
   li.dataset.phase=i<index?'done':i>index?'next':problem?'error':'now'
   if(i===index)li.setAttribute('aria-current','step')
   add(li,'b',i<index?'✓':i===index&&problem?'!':String(i+1))
   const body=add(li,'div',name)
   if(detail)add(body,'small',detail)
   if(i===index&&Number.isFinite(percent)){
    const meter=add(body,'div','')
    meter.className='arrStepMeter'
    const bar=add(meter,'progress','')
    add(meter,'span',percent+'%').setAttribute('aria-hidden','true')
    bar.max=100;bar.value=percent;bar.setAttribute('aria-label',name)
   }
  })
  for(const [name,value] of details)if(value){add(info,'small',name);add(info,'div',value)}
 }
 async function refresh(){
  if(!d.open)return
  try{
   const q={Op:'activity',ID:id||''}
   const x=await request(q)
   if(!d.open)return
   const j=(x.Jobs||[]).find(j=>id?j.ID===id:j.Target&&j.Channel===channel&&j.Episode===episode)
   if(j){id=j.ID;paint(j,x);if(['Complete','Skipped','Eligible'].includes(j.State))return}
   else if(id){status.textContent='Job left the queue. Check History for the result.';return}
   else {const v=item();paint(null,x,v);if(!v||v.Status==='Downloaded')return}
  }catch{last='';status.textContent='Unable to refresh progress. Retrying…'}
  if(d.open)timer=setTimeout(refresh,2000)
 }
 paint(initial,{},initial?null:item())
 refresh()
}

// Keep conversion progress visible when the queue panel is closed.
arrUI.queueStatus=(()=>{
 let state={},started=false,revision=0
 function paint(){
  const menu=document.querySelector('nav [data-act="Queue"],nav [data-view="Queue"]')
  if(!menu)return
  const jobs=state.Jobs||[]
  const j=jobs.find(x=>['Encoding','Checking','Receiving','Importing'].includes(x.State))||
   jobs.find(x=>['Waiting','Queued'].includes(x.State))||jobs[0]
  let line=menu.querySelector('.conversionStatus')
  const base='Queue'+(menu.querySelector('b')?.textContent?' '+menu.querySelector('b').textContent:'')
  if(!j){
   if(line){line.remove();menu.title=base;menu.setAttribute('aria-label',base)}
   return
  }
  const verify=verificationPercent(j),encoder=j.Stats?.Encoder
  const device=!encoder?'':/vaapi|nvenc|qsv/i.test(encoder)?'GPU':encoder==='copy'?'Copy':'CPU'
  let stage=j.State
  if(verify!==null)stage='Verifying'
  else if(stage==='Encoding')stage=['Transcoding',device].filter(Boolean).join(' · ')
  else if(stage==='Checking'&&j.Op==='scan')stage='Analyzing'
  else if(state.Paused&&['Waiting','Queued'].includes(stage))stage='Paused'
  const pct=verify??(['Encoding','Receiving'].includes(j.State)?j.Percent:null)
  const label=stage+(Number.isFinite(pct)?' · '+Math.floor(pct)+'%':'')+(jobs.length>1?' +'+(jobs.length-1):'')
  if(!line){
   line=document.createElement('span')
   line.className='conversionStatus'
   menu.append(line)
  }
  const compact=label.replace('Transcoding · ','').replace(' · ',' ')
  if(line.textContent!==compact)line.textContent=compact
  menu.title=[base,j.Title,label].filter(Boolean).join(' · ')
  menu.setAttribute('aria-label',menu.title)
 }
 async function refresh(pod){
  const n=revision
  if(!document.hidden&&!document.querySelector('.arrActivity')){
   const q={Op:'activity'}
   try{
    const x=await api('transcoder',pod?{Transcoder:q}:q)
    if(n===revision){state=x;paint()}
   }catch{if(n===revision){state={};paint()}}
  }
  setTimeout(()=>refresh(pod),state.Jobs?.length?2500:10000)
 }
 return (pod,x)=>{
  if(x){revision++;state=x}
  paint()
  if(!started){started=true;refresh(pod)}
 }
})()

arrUI.conversions=async(host,pod,queue=false)=>{
 const labels={apple:'Apple ecosystem',universal:'Universal compatibility',compact:'Storage efficient',custom:'Custom'}
 if(!host||host.querySelector('[data-conversions]'))return
 const request=q=>api('transcoder',pod?{Transcoder:q}:q)
 const launch=document.createElement('button')
 launch.type='button';launch.dataset.conversions='';launch.textContent='Conversion queue'
 launch.onclick=openQueue
 if(queue){
  const body=host.closest('.body')||host
  body.classList.add('queueView')
  const tools=host.querySelector('.hubQueue')||host
  const empty=body.querySelector('.empty')
  const panel=document.createElement('section')
  panel.className='arrActivity'
  panel.setAttribute('aria-label','Remote activity')
  panel.hidden=true
  tools.after(panel)
  launch.textContent='Scan & manage videos'
  const note=document.createElement('small')
  note.setAttribute('role','status')
  const list=document.createElement('div')
  panel.append(note,list)
  let timer,seq=0,last=''
  function el(tag,text,parent){
   const node=document.createElement(tag)
   node.textContent=text
   parent.append(node)
   return node
  }
  async function poll(Op='activity',ID=''){
   clearTimeout(timer)
   const n=++seq
   try{
    const x=await request({Op,ID})
    if(!panel.isConnected||n!==seq)return
    arrUI.queueStatus(pod,x)
    if(x.Linked&&!launch.isConnected)tools.prepend(launch)
    if(!x.Linked)launch.remove()
    const stages={Checking:'Checking compatibility',Queued:'Queued',Waiting:'Waiting',Encoding:'Transcoding',Receiving:'Receiving',Importing:'Importing',Failed:'Failed',Cancelled:'Cancelled'}
    const jobs=(x.Jobs||[]).filter(j=>stages[j.State]&&(!['Failed','Cancelled'].includes(j.State)||j.Target))
    panel.hidden=!jobs.length
    if(empty)empty.hidden=!!jobs.length
    note.textContent=jobs.length?(x.Paused?'Conversions paused':'Video jobs')+' · '+jobs.length:''
    const names=new Map((x.Servers||[]).map(s=>[s.Address,s.Name]))
    const key=JSON.stringify([jobs,x.Paused,[...names]])
    if(last!==key){
     last=key
     const content=document.createDocumentFragment()
     for(const j of jobs){
      const row=el('div','',content),main=el('div','',row)
      const link=el('button',j.Title+'  ›',main)
      link.type='button';link.className='arrTraceLink'
      link.title='View job progress'
      link.onclick=()=>arrUI.jobProgress(pod,j.Channel,j.Episode,j)
      row.style.cursor='pointer'
      row.onclick=e=>{if(!e.target.closest('button,a,input,select')&&!window.getSelection()?.toString())link.click()}
      const phase=j.Op==='scan'?(j.Worker?'Remote scan':'Local scan'):'Transcode'
      const verify=verificationPercent(j)
      const state=verify!==null?'Verifying':j.State==='Waiting'&&!j.Worker?'Queued locally':j.State==='Checking'&&j.Op==='convert'?'Submitting':stages[j.State]
      const status=el('div',state+(j.State==='Waiting'&&j.Position?' #'+j.Position:''),row)
      const server=names.get(j.Worker)||j.Worker
      const info=verify!==null?['Video and audio',j.VerifyStats?.Verifier,server]:[phase,server,j.Detail]
      const stats=verify!==null?j.VerifyStats:j.Stats
      if(j.State==='Encoding'&&stats?.Speed>0){
       info.push(stats.Speed.toFixed(2)+'×')
       const left=Math.ceil((stats.Duration-stats.Position)/stats.Speed)
       if(left>0)info.push((left>=60?Math.ceil(left/60)+' min':left+' s')+' left')
      }
      el('small',info.filter(Boolean).join(' · '),main)
      if(['Encoding','Receiving'].includes(j.State)){
       status.append(' '+(verify??j.Percent)+'%')
       const bar=el('progress','',main)
       bar.max=100;bar.value=verify??j.Percent;bar.setAttribute('aria-label',state+' '+j.Title)
      }
      const controls=el('div','',row)
      function action(op,title){
       const b=el('button',title,controls)
       b.type='button'
       b.onclick=async()=>{
        if(op==='original'&&!await arrConfirm('Import original?','Keep the downloaded file without transcoding it.'))return
        b.disabled=true
        try{await poll(op,j.ID)}finally{b.disabled=false}
       }
      }
      if(['Failed','Cancelled'].includes(j.State)){
       action('retry','Retry')
       if(j.Target)action('original','Import original')
      }
      else if(j.State!=='Importing')action('cancel','Cancel')
     }
     list.replaceChildren(content)
    }
    if(!x.Linked&&!jobs.length)return
   }catch(e){
    if(n!==seq||!panel.isConnected)return
    arrUI.queueStatus(pod,{})
    panel.hidden=false;note.textContent='Remote queue · '+e.message
   }
   timer=setTimeout(()=>{if(panel.isConnected)poll()},2000)
  }
  await poll()
  return
 }
 host.innerHTML=`<h3>Connections</h3>
 <div class="arrServers" data-workers><button type="button" class="arrAdd"><strong>＋</strong>Add connection</button></div>
 <p role="status" hidden></p>
 <h3>Conversion profiles</h3>
 <div class="arrServers"><button type="button" data-profile><b></b><small></small></button></div>
 <p>Default for manual scans and rules without a profile override. Requires BrokkrMedia API v2.</p>
 <h3>Video conversion rules</h3>
 <p data-policy></p><div class="arrServers" data-cards></div>
  <section class="ruleMap" data-map hidden>
   <h3>Download dependency map</h3><div class="routeInputs">
 <label>Video<select data-codec><option value="av1">AV1</option><option value="vp9">VP9</option><option value="h264">H.264</option><option value="hevc">HEVC</option><option value="other">Other</option></select></label>
 <label>Height<select data-height><option>2160</option><option>1440</option><option>1080</option><option>720</option><option>480</option></select></label>
 <label>Worker pool<select data-network><option>Available</option><option value="offline">Offline</option></select></label>
   <label>Preview folder<select data-preview></select></label>
   <label>Example source<select data-sample><option value="mp4">MP4 · correct video tag · AAC stereo</option><option value="mkv">MKV · AAC stereo</option><option value="opus">WebM / MKV · Opus</option></select></label>
   </div><div data-tree class="routeTree" aria-live="polite"></div>
 <p>Follow the highlighted path. Folders filter the existing destination. The worker is selected at runtime. Refresh requests depend on enabled connections and matching libraries.</p>
 <strong data-warnings aria-live="polite"></strong>
 <details><summary>Codec and resolution overlaps · available worker</summary><div style="overflow:auto"><table data-matrix aria-label="Winning rule and action by codec and height"></table></div>
   <p>Each column starts a height range. # shows the winning rule. Amber cells have multiple matches. AAC means audio conversion with video copied.</p>
   </details>
   <p>Preview assumes standard 8-bit SDR video. File checks and size limits still apply.</p>
  </section>
 <p>${pod?'Video podcasts only. Audio podcasts keep their own settings.':'Applies to new video downloads.'} The app checks files locally with ffprobe before requesting conversion.</p>`
 const rows=host.querySelector('[data-workers]'),note=host.querySelector('[role=status]')
  const add=rows.querySelector('.arrAdd')
 const presets={}
 for(const [Preset,Video,Quality,Bitrate,AllowLarger] of [['apple','hevc',23,192,true],['universal','h264',20,192,true],['compact','hevc',28,128,false]])presets[Preset]={Preset,Video,Quality,Bitrate,AllowLarger,CopyCompatible:true}
 let profile=presets.apple
 const profileButton=host.querySelector('[data-profile]')
 profileButton.onclick=profileEditor
 let serverCount=0
 add.onclick=()=>editor({},serverCount)
 let rules={},automatic=false,linked=false

 const whenText={manual:'Manual only',queue:'Queue locally until a server responds'}
 const codecText={'':'All video codecs',modern:'AV1 or VP9',av1:'AV1',vp9:'VP9',h264:'H.264',hevc:'HEVC'}
 const mode=()=>!automatic?'manual':'queue'
 const field=k=>host.querySelector('[data-'+k+']')
 const list=field('cards'),preview=field('preview'),sample=field('sample')
 let entries=[],workers=[]
 let deps={}
 try{deps=await request({Op:'routePreview'})||{}}catch{deps.unavailable=true}
 const folders=deps.Folders||[]
 function showRules(servers){
  workers=servers.filter(c=>!c.Disabled).map(c=>c.Name||c.Address)
  entries=rules.Entries?.length?rules.Entries:automatic||rules.Source||rules.MinimumHeight||rules.VideoOnly?[rules]:[]
  list.replaceChildren()
  entries.forEach((r,i)=>{
   const card=document.createElement('button')
   card.type='button'
   card.innerHTML='<b></b><small></small><span></span><small></small>'
   card.children[0].textContent='#'+(i+1)+' · '+codecText[r.Source||'']
   card.children[1].textContent=(r.MinimumHeight?r.MinimumHeight+'p and above':'Any resolution')+(r.VideoOnly?' · Video only':'')
   card.children[2].textContent='→ '+labels[r.Preset||profile.Preset]
   card.children[3].textContent=r.Folder||'All folders'
   card.onclick=()=>editRule(i)
   list.append(card)
  })
  const plus=document.createElement('button')
  plus.type='button'
  plus.className='arrAdd'
  plus.innerHTML='<strong>＋</strong>Add rule'
  plus.disabled=entries.length>=32
  plus.onclick=()=>editRule(entries.length)
  list.append(plus)
  field('map').hidden=!entries.length
  field('policy').textContent=whenText[mode()]+' · First matching rule wins. Edit any rule to change the mode for all downloads.'
  if(entries.length)renderMap()
 }
 function drawRoute(matches,action){
  const tree=field('tree')
  tree.replaceChildren()
  const manual=!automatic,offline=field('network').value==='offline',disabled=!workers.length
  const i=matches[0],r=entries[i],p=r&&(presets[r.Preset]||profile)
  const target=preview.value==='/'?'Original library folder':preview.value
  const original=manual||disabled||i===undefined||action==='Keep'
  function node(parent,title,detail,active=true){
   const el=document.createElement('div')
   el.className='routeNode'+(active?' chosen':'')
   el.innerHTML='<b></b><small></small>'
   el.firstChild.textContent=title
   el.lastChild.textContent=detail
   parent.append(el)
  }
  function stage(){
   const row=document.createElement('div')
   row.className='dependencyStage'
   tree.append(row)
   return row
  }
  const input=stage()
  node(input,'Download',(codecText[field('codec').value]||'Other')+' · '+field('height').value+'p · '+sample.selectedOptions[0].text)
  node(input,manual||disabled?'Destination':'Stage download',manual||disabled?target:'Media root / .podarr-transcoding')
  if(deps.Download?.length)node(input,'Download event','Request refresh · '+deps.Download.join(' + '))
  if(!manual&&!disabled){
   const check=stage()
   node(check,'Analyze with ffprobe','Local scan · remote fallback')
   node(check,!r?'No matching rule':'Rule #'+(i+1),!r?'Keep original':labels[p.Preset]+(matches.length>1?' · Earlier rule wins':''))
  }
  const fork=document.createElement('div')
  fork.className='routeFork'
  tree.append(fork)
  function branch(active){
   const row=document.createElement('div')
   row.className='routeBranch'+(active?' active':'')
   fork.append(row)
   return (a,b)=>node(row,a,b,active)
  }
  if(original){
   const direct=branch(true)
   direct('Keep original',r&&!manual&&!disabled?'No conversion required':'Direct import')
  }else{
   const local=branch(offline)
   local('Local queue',offline?'Worker offline · retry every 12 seconds':'If no worker responds')
   local('Keep staged file','Wait before importing')
   const remote=branch(!offline)
   remote('Remote worker',workers.join(' / '))
   remote(action==='AAC'?'Convert audio':action==='Remux'?'Remux':'Encode video','MP4 · '+codecText[p.Video]+' · AAC')
   remote('Check result','File metadata and transfer integrity')
  }
  if(original||!offline){
   const finish=stage()
   if(!original)finish.classList.add('rightPath')
   node(finish,'Import file',target)
   node(finish,'Save library record',original?'Original file':'Converted MP4')
   if(deps.Import?.length)node(finish,'Request library refresh',deps.Import.join(' + '))
   else if(deps.unavailable)node(finish,'Refresh settings','Unavailable')
  }

 }
 function editRule(index){
  const fresh=index===entries.length
  const r=entries[index]||{Source:'modern',VideoOnly:true}
  const row=document.createElement('dialog')
  row.className='arrConversions arrProfile'
  row.innerHTML=`<h2>${fresh?'Add rule':'Edit rule #'+(index+1)}</h2>
   <label>When to convert (all rules)<select data-when></select></label>
   <p data-help></p>
   <label>Priority<select data-order></select></label>
   <label>Library folder (optional)<input data-folder list="ruleTargets" placeholder="All folders" type="text"></label>
   <datalist id="ruleTargets"></datalist><small>Enter an absolute path on this NAS. Subfolders are included.</small>
  <label>Source video codec<select data-source></select></label>
  <label>Minimum video height<select data-minimum><option value="0">Any resolution</option><option>720</option><option>1080</option><option>1440</option><option>2160</option></select></label>
  <label><input type="checkbox" data-encode> Only when the video needs re-encoding</label>
  <small>Leave unchecked to allow audio-only fixes and container changes.</small>
   <label>Output profile<select data-output></select></label>

   <p>Converted files replace the original. HDR and extra tracks are skipped.</p>
   <p role="status"></p><div class="actions"><button data-remove>Delete rule</button><button data-cancel>Cancel</button><button class="primary" data-save-rules>Save rule</button></div>`
   const get=k=>row.querySelector('[data-'+k+']')
   for(const [k,v] of Object.entries(codecText))get('source').add(new Option(v,k))
   get('output').add(new Option('Default · '+labels[profile.Preset],''))
   for(const [k,v] of Object.entries(presets))get('output').add(new Option(labels[k]+' · '+v.Video.toUpperCase()+' · AAC '+v.Bitrate,k))
   get('output').value=r.Preset||''
   for(const f of folders)row.querySelector('datalist').append(new Option(f,f))
   get('folder').value=r.Folder||''
   get('source').value=r.Source||''
   get('minimum').value=r.MinimumHeight||0
   get('encode').checked=!!r.VideoOnly

   const when=get('when'),order=get('order')
   for(const [k,v] of Object.entries(whenText))when.add(new Option(v,k))
   when.value=mode()
   when.onchange=()=>get('help').textContent=when.value==='manual'?'Rules are saved but inactive.':'Keep matching downloads in the local queue and retry automatically when workers are offline.'
   when.onchange()
   for(let n=0;n<entries.length+Number(fresh);n++)order.add(new Option('#'+(n+1)+(n?'':' · First'),n))
   order.value=index
   get('cancel').onclick=()=>row.close()
   row.onclose=()=>row.remove()
   get('remove').hidden=fresh
   get('remove').onclick=()=>commit(true)
   get('save-rules').onclick=()=>commit(false)
   async function commit(remove){
    const status=row.querySelector('[role=status]')
    const next=entries.slice()
    if(!fresh)next.splice(index,1)
    if(remove){
     if(!await arrConfirm('Delete rule?','Later rules may now match these files.'))return
    }else{
     const Folder=get('folder').value.trim()
     if(Folder&&!Folder.startsWith('/')){status.textContent='Folder paths must start with /.';return}
     next.splice(+order.value,0,{Folder,Preset:get('output').value,Source:get('source').value,MinimumHeight:+get('minimum').value,VideoOnly:get('encode').checked})
    }
    const policy=remove?mode():when.value
    const Auto=!!next.length&&policy!=='manual'
    if(Auto&&!linked){status.textContent='Connect a worker first.';return}
    if(Auto&&!automatic&&!await arrConfirm('Enable automatic conversion?','Converted MP4s replace the downloaded originals.'))return
    get('save-rules').disabled=get('remove').disabled=true
    if(await refresh({Op:'rules',Config:{Auto},Rules:{Entries:next}}))row.close()
    else{status.textContent=note.textContent;get('save-rules').disabled=get('remove').disabled=false}
   }
   document.body.append(row)
   row.showModal()
 }
  const cleanPath=(value="")=>{
   const parts=[]
   for(const part of value.split('/')){
    if(part==='..')parts.pop()
    else if(part&&part!=='.')parts.push(part)
   }
   return '/'+parts.join('/')
  }

  function renderMap(){

   const paths=[...new Set(['/',...entries.map(r=>cleanPath(r.Folder))])]
   const old=preview.value||folders.find(f=>entries[0].Folder&&f.startsWith(entries[0].Folder+'/'))||(!entries[0].Folder&&folders[0])
   const choices=[...new Set([...paths,...folders])]
   preview.replaceChildren(...choices.map(p=>new Option(p==='/'?'Outside specific folders':p,p)))
   preview.value=choices.includes(old)?old:cleanPath(entries[0].Folder||'')
   if(!paths.includes(preview.value))paths.push(preview.value)
   const table=field('matrix'),warnings=field('warnings')
   table.replaceChildren()
   warnings.replaceChildren()
   const headers=table.insertRow()
   const heights=[480,720,1080,1440,2160]
   for(const title of ['Codec','<720','720+','1080+','1440+','2160+']){
    const th=document.createElement('th')
    th.textContent=title
    headers.append(th)
   }
   const wins=new Set(),blocked=entries.map(()=>new Set())
   for(const codec of ['av1','vp9','h264','hevc','other']){
    const row=table.insertRow()
    row.insertCell().textContent=codecText[codec]||'Other'
    for(const height of heights){
     const cell=row.insertCell()
     for(const path of paths){
      const matches=[]
      entries.forEach((r,i)=>{
       const root=cleanPath(r.Folder)
       if(root!=='/'&&path!==root&&!path.startsWith(root+'/'))return
       if(height<r.MinimumHeight)return
       if(!r.Source||r.Source===codec||r.Source==='modern'&&['av1','vp9'].includes(codec))matches.push(i)
      })
      const [first,...rest]=matches
      if(first!==undefined)wins.add(first)
      for(const i of rest)blocked[i].add(first+1)
      if(path!==preview.value)continue
      cell.textContent='Keep'
      const selected=codec===field('codec').value&&height===+field('height').value
      if(first===undefined||!automatic||!workers.length){
       if(selected)drawRoute(matches,'Keep')
       continue
      }
      const rule=entries[first],p=presets[rule.Preset]||profile
      const copy=p.CopyCompatible&&codec===p.Video
      const action=!copy?codecText[p.Video]:rule.VideoOnly||sample.value==='mp4'?'Keep':sample.value==='mkv'?'Remux':'AAC'
      if(selected)drawRoute(matches,action)
      cell.textContent='#'+(first+1)+' '+action
      cell.className=rest.length?'overlap':'winner'
      cell.title=labels[p.Preset]+' · Matching rules '+matches.map(i=>i+1).join(', ')
     }
    }
   }
   blocked.forEach((earlier,i)=>{
    if(!earlier.size)return
    const line=document.createElement('div')
    line.textContent='Rule '+(i+1)+(wins.has(i)?' overlaps earlier rules':' never wins')+' · priority goes to '+[...earlier].map(n=>'#'+n).join(', ')
    warnings.append(line)
   })
   if(!warnings.children.length)warnings.textContent='No overlaps across folders.'
  }
  field('map').onchange=renderMap

 let version=0
 async function refresh(q={Op:'status'}){
  const n=++version
  note.hidden=true
  try{
   const x=await request(q)
   if(n!==version||!host.isConnected)return
   profile=x.Profile||presets.apple
   profileButton.querySelector('b').textContent=labels[profile.Preset]
   profileButton.querySelector('small').textContent='MP4 · '+(profile.Video==='hevc'?'HEVC':'H.264')+' · AAC '+profile.Bitrate+' kbps'
   const servers=x.Servers||[]
   serverCount=servers.length
   rows.replaceChildren(add)
   rules=x.Rules||{};automatic=!!x.Config.Auto;linked=x.Linked
   showRules(servers)
   for(const c of servers.sort((a,b)=>a.Priority-b.Priority)){
    const b=document.createElement('button')
    b.type='button'
    for(const text of [c.Name||c.Address,c.Name&&c.Address,(c.Disabled?'Disabled':'Enabled')+' · Priority '+c.Priority]){
     if(!text)continue
     const el=document.createElement(b.childElementCount?'small':'b')
     el.textContent=text;b.append(el)
    }
    b.onclick=()=>editor(c,servers.length)
    add.before(b)
   }
   return true
  }catch(e){note.hidden=false;note.textContent=e.message;return false}
 }
 await refresh()
 function profileEditor(){
  const d=document.createElement('dialog')
  d.className='arrConversions arrProfile'
  d.setAttribute('aria-label','Conversion profile')
  d.innerHTML=`<div class="spread"><h2>Conversion profile</h2><button aria-label="Close">×</button></div>
  <label>Preset<select data-preset><option value="apple">Apple ecosystem</option><option value="universal">Universal compatibility</option><option value="compact">Storage efficient</option><option value="custom">Custom</option></select></label>
  <p data-summary></p>
  <h3>MP4 output</h3>
  <label>Video codec<select data-video><option value="hevc">HEVC (hvc1)</option><option value="h264">H.264 (avc1)</option></select></label>
  <label>Video quality (16–32)<input data-quality type="number" min="16" max="32" required></label>
  <p>Lower values favor quality and usually create larger files. Software uses CRF and hardware uses QP.</p>
  <label>AAC-LC stereo bitrate (kbps)<input data-rate type="number" min="96" max="320" required></label>
  <label><input type="checkbox" data-copy> Copy compatible streams</label>
  <p>Keep matching video and AAC-LC mono or stereo audio. Quality and bitrate apply only when encoding.</p>
  <label><input type="checkbox" data-larger> Allow larger output files</label>
  <label data-growth-row>Maximum increase (% · 0 for unlimited)<input data-growth type="number" min="0" max="900" required></label>
  <h3>Source protection</h3>
  <p>Keep resolution and frame rate. Skip HDR, high bit depth, embedded subtitles and extra tracks. Multichannel audio is downmixed to stereo.</p>
  <p>Applies to new jobs on all connected servers. Scan the library again to refresh previous results.</p>
  <p role="status"></p><div class="actions"><button data-cancel>Cancel</button><button class="primary" data-apply>Save profile</button></div>`
  document.body.append(d)
  const field=k=>d.querySelector('[data-'+k+']')
  const preset=field('preset'),video=field('video'),quality=field('quality'),rate=field('rate'),copy=field('copy'),larger=field('larger')
  const growth=field('growth')
  larger.onchange=()=>{field('growth-row').hidden=growth.disabled=preset.value!=='custom'||!larger.checked}
  function display(p){
   preset.value=p.Preset
   video.value=p.Video;quality.value=p.Quality;rate.value=p.Bitrate
   copy.checked=p.CopyCompatible;larger.checked=p.AllowLarger;growth.value=p.MaxGrowth||0;larger.onchange()
   for(const input of [video,quality,rate,copy,larger])input.disabled=p.Preset!=='custom'
   field('summary').textContent={apple:'Target HEVC for recent iPhone, iPad and Apple TV devices.',universal:'Target H.264 for broader playback support.',compact:'Use stronger compression and keep the original if the output grows.',custom:'Choose the output for this library.'}[p.Preset]
  }
  display(profile)
  preset.onchange=()=>display(preset.value==='custom'?{...profile,Preset:'custom'}:presets[preset.value])
  d.querySelector('button').onclick=field('cancel').onclick=()=>d.close()
  d.onclose=()=>d.remove()
  field('apply').onclick=async()=>{
   if(!growth.reportValidity()||!quality.reportValidity()||!rate.reportValidity())return
   field('apply').disabled=true
   if(await refresh({Op:'profile',Profile:{Preset:preset.value,Video:video.value,Quality:+quality.value,Bitrate:+rate.value,CopyCompatible:copy.checked,MaxGrowth:growth.disabled?0:+growth.value,AllowLarger:larger.checked}}))d.close()
   else{d.querySelector('[role=status]').textContent=note.textContent;field('apply').disabled=false}
  }
  d.showModal()
 }
 function editor(c,count){
  const d=document.createElement('dialog')
  d.className='arrConversions'
  d.setAttribute('aria-label','Remote transcoder connection')
  d.innerHTML=`<div class="spread"><h2>${c.Address?'Edit':'Add'} remote transcoder connection</h2><button aria-label="Close">×</button></div>
  <h3>BrokkrMedia</h3>
  <label>HTTPS server<input type="url" placeholder="https://media-host:8790"></label>
  <label>Client API key<input type="password" autocomplete="new-password" placeholder="Paste the key from BrokkrMedia"></label>
  <p>In BrokkrMedia, open Clients and choose Add client. Copy the API key and save the client. Existing manual pairing codes also work.</p>
  <h3>Storage</h3>
  <div class="arrSharePath"><label for="arrShareRoot">Shared data directory on this device (optional)</label>
  <input id="arrShareRoot" type="text" placeholder="/volume1/media_brokkrmedia"><button type="button" data-share-browse>Browse</button></div>
  <p>Enter the local share root. Test and save finds the server name and worker UUID automatically. Leave blank for HTTPS delivery.</p>
  <p data-layout></p>
  <h3>Scheduling</h3>
  <label>Priority (1 runs first)<input type="number" min="1" max="100" required></label>
  <p>Priority applies when several servers are enabled. Set parallel jobs on the BrokkrMedia server.</p>
  <p role="status"></p>
  <div class="actions"><button data-test>Test connection</button><button class="primary" data-save>Test and save</button></div>
  ${c.Address?'<div class="actions"><button data-toggle>'+(c.Disabled?'Enable':'Disable')+' server</button><button class="danger" data-remove>Remove</button></div>':''}`
  document.body.append(d)
  const [addr,pair,finished,priority]=d.querySelectorAll('input')
  addr.value=c.Address||''
  priority.value=c.Priority||50
  if(c.Address)pair.placeholder='Paired · leave blank to keep'
  const note=d.querySelector('[role=status]')

  const suffix='/finished/'+(c.ClientID||'podarr')
  const previous=c.Finished||''
  const legacy=previous&&!previous.endsWith(suffix)
  finished.value=c.SharedRoot||(legacy?previous:previous.slice(0,-suffix.length).replace(/\/[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i,''))
  const detail=d.querySelector('[data-layout]')
  detail.textContent=legacy?'Existing custom output folder. Enter a share root to switch.':c.WorkerID?c.Name+' · '+c.WorkerID:''
  d.querySelector('[data-share-browse]').onclick=()=>browseFolders('Shared data','',finished)
  pair.oninput=addr.oninput=finished.oninput=()=>{detail.textContent=''}
  d.querySelector('button').onclick=()=>d.close()
  d.onclose=()=>{pair.value='';d.remove()}
  async function send(Op){
   if(d.dataset.busy||!priority.reportValidity())return
   if(!c.Address&&!pair.value.trim()){note.textContent='Enter the client API key from BrokkrMedia.';pair.focus();return}
   d.dataset.busy='1'
   note.textContent='Testing connection…'
   try{
    const Config={Address:addr.value,Pair:pair.value.trim(),Prefix:c.Prefix||'',SharedRoot:legacy&&finished.value.trim()===previous?'':finished.value.trim(),Finished:legacy&&finished.value.trim()===previous?previous:'', Priority:+priority.value,Disabled:!!c.Disabled}
    const result=await request({Op,ID:c.Address||'',Config})
    if(Op==='test'){note.textContent=result.Note||'Connection successful';return}
    d.close();await refresh()
   }catch(e){note.textContent=e.message}finally{delete d.dataset.busy}
  }
  d.querySelector('[data-test]').onclick=()=>send('test')
  d.querySelector('[data-save]').onclick=()=>send(c.Address?'save':count?'addWorker':'createWorker')
  if(c.Address){
   async function change(Op){
    try{await request({Op,ID:c.Address,Config:{Disabled:!c.Disabled}});d.close();await refresh()}
    catch(e){note.textContent=e.message}
   }
   d.querySelector('[data-toggle]').onclick=()=>change('toggleWorker')
   d.querySelector('[data-remove]').onclick=async()=>{if(await arrConfirm('Remove server?',count===1?'Removing the last server pauses the conversion queue.':'Remove this server and its pairing?'))change('removeWorker')}
  }
  d.showModal()
 }
 function openQueue(){
  const d=document.createElement('dialog')
  d.className='arrConversions'
  d.innerHTML=`<div class="spread"><h2>Conversion queue</h2><button aria-label="Close">×</button></div><p role="status"></p>
  <section hidden><div class="actions"><button data-op="scan">Scan library</button><button data-op="convert" data-id="all">Convert eligible</button><button data-op="pause">Pause queue</button></div>
  <p class="muted">Videos are checked locally with ffprobe. BrokkrMedia handles fallback scans if needed. Pausing stops the current job and restarts it from the beginning on resume.</p>
  <input type="search" placeholder="Filter by title or status" aria-label="Filter conversions"><div class="arrJobs"></div></section>`
  document.body.append(d)
  const filter=d.querySelector('input'),note=d.querySelector('[role=status]'),list=d.querySelector('.arrJobs')
  let timer,seq=0,jobs=[]
  d.querySelector('button').onclick=()=>d.close()
  d.onclose=()=>{clearTimeout(timer);d.remove();if(!queue)refresh()}
  function paint(){
   const visible=jobs.filter(j=>(j.Title+' '+j.State).toLowerCase().includes(filter.value.toLowerCase()))
   list.replaceChildren()
   const count=document.createElement('p');count.textContent=visible.length+' videos';list.append(count)
   for(const j of visible){
    const row=document.createElement('div'),label=document.createElement('button'),detail=document.createElement('small')
    label.type='button';label.className='arrTraceLink'
    label.onclick=()=>arrUI.jobProgress(pod,j.Channel,j.Episode,j)
    label.textContent=j.Title+' ›'
    const verify=verificationPercent(j)
    detail.textContent=[verify!==null?'Verifying':j.State,labels[j.Profile?.Preset],j.Worker,j.Position?'Queue #'+j.Position:'',['Encoding','Receiving'].includes(j.State)?(verify??j.Percent)+'%':'',verify===null?j.Detail:'',j.Expires&&j.Backup?'Backup until '+new Date(j.Expires*1000).toLocaleString():''].filter(Boolean).join(' · ')
    row.append(label,detail)
    if(['Encoding','Receiving'].includes(j.State)){
     const bar=document.createElement('progress')
     bar.max=100
     bar.value=verify??j.Percent
     bar.setAttribute('aria-label',j.State+' '+j.Title)
     bar.style.cssText='max-width:100%;accent-color:var(--accent)'
     row.append(bar)
    }
    function action(op,name){const b=document.createElement('button');b.textContent=name;b.dataset.op=op;b.dataset.id=j.ID;row.append(b)}
    if(j.State==='Eligible')action('convert','Convert')
    if(['Failed','Cancelled'].includes(j.State))action('retry','Retry')
    if(j.State==='Queued')action('first','Move first')
    if(['Queued','Waiting','Checking','Encoding','Receiving'].includes(j.State))action('cancel','Cancel')
    list.append(row)
   }
  }
  filter.oninput=paint
  async function send(Op,ID=''){
   const n=++seq;clearTimeout(timer)
   try{
    const x=await request({Op,ID})
    if(!d.open||n!==seq)return
    note.textContent=x.Paused?'Paused':''
    d.querySelector('section').hidden=!x.Linked
    const pause=d.querySelector('[data-op=pause],[data-op=resume]')
    pause.dataset.op=x.Paused?'resume':'pause';pause.textContent=x.Paused?'Resume queue':'Pause queue'
    jobs=x.Jobs||[];paint()
    if(x.Linked&&!x.Paused&&jobs.some(j=>['Queued','Waiting','Checking','Encoding','Receiving'].includes(j.State)))timer=setTimeout(()=>send('status'),1000)
   }catch(e){note.textContent=e.message}
  }
  d.onclick=async e=>{
   const b=e.target.closest('[data-op]');if(!b)return
   if(b.dataset.op==='convert'&&!await arrConfirm('Convert '+(b.dataset.id==='all'?'all eligible videos':'this video')+'?','The verified MP4 will replace the original. The original is removed after import.'))return
   b.disabled=true;await send(b.dataset.op,b.dataset.id);b.disabled=false
  }
  d.showModal();send('status')
 }
}

arrUI.plexLogin=(form,dialog,status,pod,previous,setSession)=>{
 const button=form.querySelector('[data-login]'),server=form.elements.Address
 const syncHost=form.querySelector('.connectionSync')
 const controls=['Section','Audio','Video'].map(k=>form.elements[k]).filter(Boolean)
 let listedAddress=previous
 const active=()=>form.isConnected&&dialog.open
 let session='',sequence=0
 const call=(Action,Address)=>pod?api(Action,{Server:{Session:session,Address}}):api('connect',{Action,Session:session,Plex:Address})
 async function libraries(){
  const n=++sequence,address=server.value
  const draft=!!session||address!==previous
  if(draft){
   form.pendingPlayback=null
   syncHost.replaceChildren('Loading playback sync options…')
  }
  if(!address){status.textContent='Sign in with Plex to select a server.';return}
  const current=controls.map(el=>el.value)
  controls.forEach(el=>{el.disabled=true})
  if(listedAddress!==address)controls.forEach(el=>el.options.length=1)
  status.textContent='Loading Plex libraries…'
  try{
   const list=await call('plexLibraries',address)
   if(!active()||sequence!==n)return
   controls.forEach((el,i)=>{
    el.options.length=1
    for(const item of list)el.add(new Option(item.Title+' · '+item.Type,item.Key))
    const wanted=listedAddress===address?current[i]:''
    if(wanted&&!list.some(item=>item.Key===wanted))el.add(new Option('Saved library '+wanted+' (unavailable)',wanted))
    el.value=wanted
   })
   if(draft)draftPlayback(form,syncHost,list,pod)
   else if(!syncHost.dataset.loaded){
    syncHost.dataset.loaded='1'
    syncHost.querySelector('[data-find]')?.click()
   }
   listedAddress=address
   status.textContent=list.length?'Signed in. Choose your libraries and save.':'No compatible libraries found.'
  }catch(e){if(n===sequence){status.textContent=e.message;if(draft)syncHost.textContent='Refresh libraries to configure playback sync.'}}
  finally{if(n===sequence)controls.forEach(el=>el.disabled=false)}
 }
 const refresh=document.createElement('button')
 refresh.type='button';refresh.textContent='Refresh libraries'
 refresh.onclick=libraries
 server.closest('label').after(refresh)
 server.onchange=libraries
 if(previous)queueMicrotask(libraries)
 button.onclick=async()=>{
  const win=window.open('about:blank','_blank')
  if(win)win.opener=null
  button.disabled=true
  status.textContent='Contacting Plex…'
  try{
   const start=await call('plexStart')
   if(!active()){win?.close();return}
   session=start.Session
   win?.location.replace(start.URL)
   const link=document.createElement('a')
   link.target='_blank';link.rel='noopener';link.href=start.URL;link.textContent='Open Plex sign-in ↗'
   status.replaceChildren('Approve '+(pod?'PodArr':'PlayArr')+' on Plex. ',link)
   while(active()){
    await new Promise(resolve=>setTimeout(resolve,2000))
    if(!active())return
    const reply=await call('plexPoll')
    if(!active())return
    if(reply.Pending)continue
    setSession(session)
    server.replaceChildren(...reply.Servers.map(s=>new Option(s.Name+' · '+new URL(s.URL).host,s.URL)))
    server.value=reply.Servers.find(s=>s.URL===previous)?.URL||reply.Servers.find(s=>s.Name.endsWith('Local'))?.URL||reply.Servers[0].URL
    await libraries()
    break
   }
  }catch(e){status.textContent=e.message;win?.close()}finally{button.disabled=false}
 }
}
// Treat a backdrop click like Escape, including any unsaved-edit or busy guards.
{
 let pressed
 function outside(e){
  const d=e.target
  if(!(d instanceof HTMLDialogElement)||!d.open)return
  const r=d.getBoundingClientRect()
  if(r.right>=document.documentElement.clientWidth-1 && r.left>0 &&
     (e.clientX<r.left||e.clientY<r.top||e.clientY>=r.bottom))return d
 }
 document.addEventListener('pointerdown',e=>{pressed=outside(e)},true)
 document.addEventListener('click',e=>{
  const d=pressed
  pressed=null
  if(!d||outside(e)!==d)return
  if(d.requestClose)d.requestClose()
  else if(d.dispatchEvent(new Event('cancel',{cancelable:true})))d.close()
 },true)
}

// Choices use the same drawer in both settings screens.
function settingsDrawer(title,body){
 const d=document.createElement('dialog')
 d.className='side settingsEditor'
 d.setAttribute('aria-label',title)
 d.innerHTML='<div class="spread"><h2>'+title+'</h2><button type="button" aria-label="Close">×</button></div>'+body
 d.querySelector('button').onclick=()=>d.close()
 d.onclose=()=>d.remove()
 document.body.append(d)
 d.showModal()
 return d
}
function settingsPicker(title,items){
 const d=settingsDrawer(title,'<div class="arrChoices"></div>')
 for(const [name,open,added] of items){
  if(added)continue
  const b=document.createElement('button')
  b.type='button'
  b.textContent=name
  b.onclick=()=>{d.close();open()}
  d.lastElementChild.append(b)
 }
 if(!d.lastElementChild.childElementCount)d.lastElementChild.textContent='All options have been added.'
}
function connectionPicker(host,items){
 host.querySelector('[data-add-link]').onclick=()=>settingsPicker('Add connection',items)
}

function playbackPanel(form,provider,saved){
 const host=document.createElement('div')
 host.dataset.provider=provider
 host.className='connectionSync'
 host.addEventListener('click',e=>{if(e.target.closest('button'))e.preventDefault()})
 const body=form.querySelector('.drawerBody')||form
 body.querySelector('[role=status]').before(host)
 if(saved)desk.mediaServers(host)
 else if(provider==='Plex')host.innerHTML='<h3>Playback sync</h3><p>Sign in to choose libraries for playback sync.</p>'
 else host.innerHTML='<h3>Playback sync</h3><p>Save the connection and reopen it to link libraries.</p>'
}

function draftPlayback(form,host,list,pod){
 host.innerHTML='<h3>Playback sync</h3><p>Optional two-way sync shares playback history with the connected Plex account. Choose a library for each folder or leave sync off. Changes apply when you save.</p>'
 const roots=pod?['Audio','Video'].map(kind=>[kind,prefs[kind]?.Root]):['TV Shows','Movies','Creators'].map(kind=>[kind,destination({Kind:kind})])
 const rows=[]
 for(const [kind,root] of roots){
  if(!root)continue
  const label=document.createElement('label'),select=document.createElement('select')
  label.textContent=kind+' · '+root
  select.add(new Option('Off',''))
  for(const item of list){
   if((item.Type==='artist')!==(kind==='Audio'))continue
   select.add(new Option(item.Title+' · '+item.Type,item.Key))
  }
  label.append(select)
  host.append(label)
  rows.push({root,select})
 }
 const interval=document.createElement('label'),minutes=document.createElement('select')
 interval.textContent='Check for changes'
 for(const n of [1,5,15,30,60])minutes.add(new Option('Every '+n+' min',n))
 minutes.value='15'
 interval.append(minutes)
 host.append(interval)
 form.pendingPlayback=()=>rows.flatMap(({root,select})=>{
  const item=list.find(x=>x.Key===select.value)
  return item?[{Op:'enable',Server:'Plex',Library:item.Key,Kind:item.Type,Local:root,Remote:root,Minutes:Number(minutes.value),Label:'Plex · '+item.Title+' · Connected account'}]:[]
 })
}
async function confirmPlayback(form){
 const pending=form.pendingPlayback?.()||[]
 const requests=pending.filter((q,i)=>pending.findIndex(other=>other.Local===q.Local&&other.Library===q.Library)===i)
 if(!requests.length)return []
 if(!await arrConfirm('Enable two-way playback sync','Share playback history with this Plex account for '+requests.map(x=>x.Label+' ('+x.Local+')').join(', ')+'? Progress can be copied in both directions.'))return null
 return requests
}
async function applyPlayback(requests,pod){
 const failed=[]
 for(const q of requests){
  try{await (pod?api('playbackSync',{Sync:q}):api('playback-sync',q))}
  catch(e){failed.push(q.Label+' · '+e.message)}
 }
 return failed.length?'Plex saved. Check playback sync for '+failed.join(', '):''
}

arrUI.youtubeAccess=function(host,pod){
 const panel=document.createElement('section')
 panel.className='youtubeAccess'
 panel.innerHTML='<div><strong>YouTube access</strong><div role="status">Checking…</div></div><input hidden type="file" accept=".txt,text/plain"><button type="button" disabled>Upload cookies</button>'
 host.querySelector(pod?'.spread':'h2').insertAdjacentElement('afterend',panel)
 const button=panel.querySelector('button'),status=panel.querySelector('[role=status]'),picker=panel.querySelector('input')
 let configured=false
 function show(saved,message){
  configured=saved
  button.textContent=saved?'Log out':'Upload cookies'
  status.textContent=message
 }
 button.onclick=()=>{
  if(!configured)return picker.click()
  if(window.confirm('Remove YouTube cookies from '+(pod?'PodArr':'PlayArr')+'?'))change(null)
 }
 picker.onchange=()=>{const file=picker.files[0];picker.value='';if(file)change(file)}
 async function change(file){
  if(!window.isSecureContext){status.textContent='Open this dashboard over HTTPS to manage sessions.';return}
  if(file && file.size>1048576){status.textContent='File exceeds 1 MiB.';return}
  button.disabled=true
  status.textContent=file?'Uploading…':'Logging out…'
  try{
   if(file){
    const rows=(await file.text()).split(/\r?\n/).filter(line=>line && (!line.startsWith('#') || line.startsWith('#HttpOnly_')))
    if(!rows.length || rows.some(line=>line.split('\t').length!==7 || !/^(?:#HttpOnly_)?\.?(?:[a-z0-9-]+\.)*youtube\.com\t/.test(line) || /[\0\r\uFFFD]/.test(line))){
     status.textContent='Nothing uploaded. Choose a YouTube-only Netscape text file.';return
    }
    file=new Blob([rows.join('\n')],{type:'text/plain'})
   }
   const res=await fetch('api/youtubeSession',{method:file?'POST':'DELETE',body:file,headers:{'X-Arr-Session':'1'},redirect:'error',mode:'same-origin'})
   if(res.status!==204){status.textContent=res.status===401?'Sign in again to continue.':res.status===403?'Request denied. Reload the dashboard and try again.':res.status===400?'Choose a valid, unexpired YouTube-only Netscape file.':'Session update failed.';return}
   if(!file){show(false,'Public access');return}
   show(true,'Checking access…')
   try{
    const x=await api('youtubeTest',{})
    show(x.Configured,x.Accessible&&x.ValidFile?'Video access confirmed':x.Message||'Check your cookie file.')
   }catch{status.textContent='Cookies saved. Access check failed.'}
  }catch{status.textContent='Update failed. Reopen YouTube settings.'}
  finally{button.disabled=false}
 }
 api('youtubeStatus',{}).then(x=>{
  show(x.Configured,!x.Configured?'Public access':!x.ValidFile?'Cookie file invalid or expired':x.Until?'Downloads paused':'Cookies saved')
  button.disabled=false
 }).catch(()=>{status.textContent='Could not load session.'})

}

// Offer a reload after an upgrade without discarding unfinished edits.
document.addEventListener('visibilitychange',async()=>{
 if(document.hidden||document.getElementById('arrReload'))return
 try{
  const response=await fetch(location.pathname,{method:'HEAD',cache:'no-store'})
  const version=response.headers.get('X-Arr-Build')
  if(!response.ok||!version||version===document.documentElement.dataset.arrBuild||document.getElementById('arrReload'))return
  const button=document.createElement('button')
  button.id='arrReload'
  button.textContent='Updated to '+version+' · Reload'
  button.onclick=()=>location.reload()
  document.body.append(button)
 }catch{}
})

// One timestamp per library item, grouped by local calendar day.
arrUI.insights=function(items,pod){
 const colors=['#46d4d7','#aa96ff','#ffbf70','#70a7fa','#ef829e','#90db99']
 const groups=new Map(),days=new Map(),top=new Map()
 const today=new Date()
 for(let n=13;n>=0;n--){
  const day=new Date(today.getFullYear(),today.getMonth(),today.getDate()-n)
  days.set(day.toDateString(),0)
 }
 for(const {c,v} of items){
  const key=pod?(v.Played?'Played':v.Position>0?'In progress':'Unplayed'):v.Status||'Unknown'
  groups.set(key,(groups.get(key)||0)+1)
  const stamp=pod?v.LastPlayed:v.Finished
  if(stamp>0){
   const day=new Date(stamp*1000).toDateString()
   if(days.has(day))days.set(day,days.get(day)+1)
  }
  top.set(c,(top.get(c)||0)+1)
 }
 const entries=[...groups].sort((a,b)=>b[1]-a[1])
 if(entries.length>6)entries.splice(5,Infinity,['Other',entries.slice(5).reduce((sum,x)=>sum+x[1],0)])
 let offset=0
 const arcs=entries.map(([,n],i)=>{
  const fraction=n/items.length
  const arc='<circle cx="60" cy="60" r="51" pathLength="1" stroke="'+colors[i]+'" stroke-dasharray="'+fraction+' 1" stroke-dashoffset="'+(-offset)+'"/>'
  offset+=fraction
  return arc
 }).join('')
 const legend=entries.map(([key,n],i)=>'<div><i style="background:'+colors[i]+'"></i>'+esc(key)+'<b>'+n.toLocaleString()+'</b></div>').join('')
 const peak=Math.max(1,...days.values())
 const bars=[...days].map(([day,n])=>'<div title="'+day+' · '+n+'" aria-label="'+day+' · '+n+'" role="img"><small>'+(n||'')+'</small><i style="height:'+Math.max(2,76*n/peak)+'px"></i></div>').join('')
 const leaders=[...top].sort((a,b)=>b[1]-a[1]).slice(0,5)
 const ranks=leaders.map(([c,n])=>'<div><span>'+esc(c.Title)+'</span><b>'+n.toLocaleString()+'</b><i style="width:'+100*n/leaders[0][1]+'%"></i></div>').join('')
 return '<div class="insights"><section><h3>'+(pod?'Episode playback':'Video status')+'</h3><div class="mix"><div><svg aria-hidden="true" viewBox="0 0 120 120"><circle cx="60" cy="60" r="51" stroke="#8495aa30"/>'+arcs+'</svg><strong>'+items.length.toLocaleString()+'</strong></div><div>'+legend+'</div></div></section>'+
 '<section><h3>'+(pod?'Episodes last played':'Downloads finished')+' · 14 days</h3><div class="dayBars">'+bars+'</div><div class="dayAxis"><small>'+new Date(days.keys().next().value).toLocaleDateString()+'</small><small>Today</small></div></section>'+
 '<section><h3>'+(pod?'Most episodes':'Most videos')+'</h3><div class="rankBars">'+(ranks||'No items yet')+'</div></section></div>'
}
