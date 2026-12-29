function updatePanel(host,slug,version){
 const pod=slug==='podarr',call=(action,ID)=>pod?api(action,{ID}):sys(action,{ID})
 const repo='https://github.com/kladhest-se/'+slug
 host.innerHTML=`<section class="updateHub">
 <div class="buildSummary"><div class="buildBar"><div><small>Installed application</small><h3>${pod?'PodArr':'PlayArr'} <span data-build></span></h3><small data-platform></small></div>
 <label>Update channel<select id="channelPick" disabled><option value="stable">Stable</option><option value="branch:main">Development</option></select></label></div>
 <p data-hint></p><div class="buildActions"><button id="checkTools">Check for updates</button><button class="primary" data-apply hidden>Install update</button><button data-reset hidden>Restore bundled app</button><a target="_blank" rel="noopener">View on GitHub ↗</a></div>
 <p role="status" aria-live="polite"></p></div><div data-history></div></section>${pod?'<h3>Download tools</h3><p class="muted" data-managed></p><div id="podTools"></div><h3>Update history</h3><section class="panel" data-updates></section>':''}`
 const get=s=>host.querySelector(s),pick=get('select'),note=get('[role=status]'),check=get('#checkTools'),install=get('[data-apply]'),reset=get('[data-reset]'),history=get('[data-history]')
 const short=s=>/^[a-f0-9]{40}$/.test(s)?s.slice(0,10):s
 let state,ref
 function busy(b){
  if(b)check.dataset.checking='1';else delete check.dataset.checking
  check.disabled=b||!!check.dataset.busy
  install.disabled=reset.disabled=b
  pick.disabled=b||!!state?.DevelopmentOnly
 }
 function timeline(items){
  history.replaceChildren()
  for(const item of items||[]){
   const row=document.createElement('article'),title=document.createElement('h3'),date=document.createElement('time'),badge=document.createElement('span')
   title.textContent=short(item.Ref);date.textContent=item.Date?.slice(0,10)||''
   badge.textContent=item.Ref===state.Installed?'Installed':pick.selectedOptions[0].text
   if(item.Ref===state.Installed)badge.className="currentBuild"
   title.append(date,badge);row.append(title)
   for(let line of (item.Notes||'No release notes provided.').split(/\r?\n/)){
    line=line.trim().replace(/\*\*/g,'');if(!line)continue
    const heading=/^#+\s|^(new|bugs|fixed|features|enhancements)$/i.test(line)
    const el=document.createElement(heading?'h4':'div')
    el.textContent=line.replace(/^#+\s*/,'').replace(/^[-*]\s/,'• ')
    row.append(el)
   }
   history.append(row)
  }
 }
 function show(x,checked){
  state=x
  const dev=x.Target==='branch:main',legacy=!dev&&x.Target!=='stable'
  pick.value=legacy?'':x.Target
  get('[data-build]').textContent=short(x.Installed||version)
  get('[data-platform]').textContent=x.Platform+' · Bundle '+x.Bundle
  get('[data-hint]').textContent=legacy?'Choose a channel to replace your previous selection.':dev?'Latest main commit. Development builds may be unstable.':'Latest published release. Pre-releases are excluded.'
  get('a').href=repo+(dev?'/commits/main':'/releases')
  ref=x.Options?.[x.Target]
  install.hidden=legacy||!x.Ready||!ref
  reset.hidden=x.DevelopmentOnly||!x.Overlay||!x.CanInstall
  if(x.DevelopmentOnly)get('[data-hint]').textContent='Development updates only. This database may be incompatible with Stable.'
  const cache=slug+'.changes.'+x.Target
  let last
  try{
   if(checked&&x.History?.length) localStorage.setItem(cache,JSON.stringify({entries:x.History,at:Date.now()}))
   last=JSON.parse(localStorage.getItem(cache))
  }catch{}
  timeline(legacy?[]:x.History||last?.entries)
  note.textContent=legacy?'Previous selection · '+x.Target:!checked?'Check for updates to see the latest build.':!ref?(x.Errors?.length?x.Errors[0]:'No published builds for this channel yet.'):ref===x.Installed?'Up to date':short(ref)+' · '+(!x.CanInstall?'In-app installation requires a supported Synology or Docker build.':x.Ready?'Ready to install':x.Errors?.[0]||(dev?'Waiting for the Linux build of this commit. Check again after GitHub Actions finishes.':'No compatible build available yet.'))
  if(!legacy&&!x.History?.length&&last?.at)note.textContent+=' Showing changes from '+new Date(last.at).toLocaleString()+'.'
 }
 async function read(checked){
  busy(true);note.textContent=checked?'Checking GitHub…':'Loading…';install.hidden=true
  try{
   const [x,tools]=await Promise.all([call(checked?'checkUpdates':'updateSource'),pod?api('versions').catch(()=>null):null])
   show(x,checked)
   if(pod){
    const row=(name,value)=>`<div class="toolLine"><b>${esc(name)}</b><span>${esc(value)}</span></div>`
    const managed=x.Platform==='Synology'?'DSM Package Center':x.Platform==='Docker'?'the Docker image':'your system package manager'
    get('[data-managed]').textContent='Manage FFmpeg in '+managed+'.'
    get('#podTools').innerHTML=tools?Object.entries(tools).map(([k,v])=>{
     const title=({deno:'Deno',ffmpeg:'FFmpeg','yt-dlp':'yt-dlp'})[k]||k
     const value=v.replace(/^ffmpeg version (\S+).*/i,'$1').replace(/^deno (\S+).*/i,'$1')
     const latest=x.Tools?.[k]?.replace(/^Latest · /,'')||'Check for updates'
     return `<h3>${esc(title)}</h3><section class="panel">${row('Installed',value)}${k==='ffmpeg'?row('Managed by',managed):row('Latest release',latest)}</section>`
    }).join(''):'Unable to read installed versions.'
    get('[data-updates]').innerHTML=x.Updates?.map(([stamp,status])=>row(new Date(stamp.replace(' ','T')+'Z').toLocaleString(),status)).join('')||'No updates recorded'
   }
  }catch(e){note.textContent=e.message}finally{busy(false)}
 }
 pick.onchange=async()=>{
  if(pick.value==='branch:main'&&!await arrConfirm('Switch to Development','Development builds can be unstable and may change your SQLite database. Once a Development build runs, you cannot switch back to Stable or restore the bundled app here. Keep a separate backup before installing.',{drawer:true})){
   pick.value=state.Target
   return
  }
  busy(true)
  try{await call('saveSource',pick.value);await read(true)}catch(e){pick.value=state?.Target||'';note.textContent=e.message}finally{busy(false)}
 }
 async function apply(target){
  const restore=target==='@bundle'
  const warn=!restore&&state.Target==='branch:main'&&!state.DevelopmentOnly?' Development may change the database. You cannot switch back to Stable or the bundled app after installation.':''
  if(!await arrConfirm(restore?'Restore app':'Install update',(restore?'Restore the bundled app':'Install '+short(target))+' and restart? This saves a database backup and interrupts playback.'+warn,{drawer:true}))return
  const d=document.createElement('dialog')
  d.className='arrConversions updateLog'
  d.setAttribute('aria-label','Application update')
  d.innerHTML='<div class="spread"><h2>Application update</h2><button type="button" aria-label="Close">×</button></div><p></p><progress aria-label="Update in progress"></progress><ol role="log"></ol><p role="status"></p>'
  const log=d.querySelector('ol'),status=d.querySelector('[role=status]')
  d.querySelector('p').textContent=restore?'Restoring bundled app':'Installing '+short(target)
  d.querySelector('button').onclick=()=>d.close()
  d.onclose=()=>d.remove()
  document.body.append(d);d.showModal()
  let done=false,timer
  function append(lines){
   for(const line of (lines||[]).slice(log.children.length)){
    const row=document.createElement('li');row.textContent=line;log.append(row)
   }
  }
  function report(message){status.textContent=note.textContent=message}
  async function poll(){
   try{const x=await call('updateProgress');if(!done)append(x.Steps)}catch{}
   if(!done)timer=setTimeout(poll,500)
  }
  busy(true);report('Preparing update…')
  timer=setTimeout(poll,350)
  try{
   const result=await call('installBuild',target)
   append(result.Steps)
   report('Waiting for the application to restart…')
   for(let n=0;n<45;n++){
    await new Promise(resolve=>setTimeout(resolve,1500))
    let x
    try{x=await call('updateSource')}catch{continue}
    if(restore?!x.Overlay:x.Installed===target){
     report('Update complete. The application restarted successfully.')
     const close=d.querySelector('button')
     close.textContent='Reload';close.setAttribute('aria-label','Reload')
     d.onclose=()=>location.reload()
     if(!d.open)location.reload()
     return
    }
    if(log.lastChild?.textContent.includes('Restart failed'))break
   }
   report('Restart could not be confirmed. Check the service log and reload.')
  }catch(e){
   try{append((await call('updateProgress')).Steps)}catch{}
   report('Update failed. '+e.message)
  }finally{done=true;clearTimeout(timer);d.querySelector('progress').remove();busy(false)}
 }
 install.onclick=()=>apply(ref);reset.onclick=()=>apply('@bundle')
 check.addEventListener('click',()=>read(true));read(false)
}
const desk=(()=>{
 const key='podarr.display.'
 const read=(name,fallback)=>{try{return JSON.parse(localStorage.getItem(key+name))??fallback}catch{return fallback}}
 const write=(name,value)=>localStorage.setItem(key+name,JSON.stringify(value))
 const root=document.getElementById('main')
 const header=document.querySelector('header')
 const badge=document.createElement('button')
 badge.className='jobBadge';badge.title='Open download queue';badge.hidden=true
 header.insertBefore(badge,document.getElementById('search'))
 badge.onclick=()=>document.querySelector('nav [data-view="Queue"]')?.click()
 const fmt=n=>n>=1048576?(n/1048576).toFixed(1)+' MiB/s':Math.round(n/1024)+' KiB/s'
 let currentJobs=[],lastSpeed=0
 const pod=key.startsWith('podarr')
 const source=()=>pod?library:channels
 const tracks=c=>pod?c.Episodes:c.Videos
 const playable=v=>v.Status==='Downloaded'&&(pod||v.LocalPath&&v.LocalRevision)
 const position=(c,v)=>pod?(v.Played?0:v.Position):Number(localStorage.getItem(positionKey(c,v)))
 
 function drawer(title,html){
  const d=document.createElement('dialog')
  d.className='arrDrawer extraPanel'
  d.setAttribute('aria-label',title)
  d.innerHTML='<header><h2>'+esc(title)+'</h2><button aria-label="Close">✕</button></header><section>'+html+'</section>'
  d.querySelector('button').onclick=()=>d.close()
  d.onclose=()=>d.remove()
  document.body.append(d);d.showModal()
  return d
 }
 function rich(value){
  const decoder=document.createElement('textarea')
  decoder.innerHTML=String(value||'').replace(/</g,'&lt;')
  const text=decoder.value.replace(/<(?:br|\/p|\/li)\b[^>]*>/gi,'\n').replace(/<[^>]*>/g,' ').trim()
  return text.split(/(https?:\/\/[^\s<>"']+)/i).map((part,i)=>i%2?'<a target="_blank" rel="noopener noreferrer" href="'+esc(part)+'">'+esc(part)+'</a>':esc(part).replace(/\n{1,}/g,'<br>')).join('')
 }
 const finished=v=>pod?v.Managed/1e6:v.Finished*1000
 const played=(c,v)=>pod?v.Played:localStorage.getItem(positionKey(c,v))==='done'
 function collectionOf(c){
  if(tracks(c).some(v=>playable(v)&&position(c,v)>0))return 'In progress'
  if(tracks(c).some(v=>playable(v)&&!played(c,v)))return pod?'Unplayed':'Unwatched'
  return 'More titles'
 }
 function shelves(items,html){
  const groups=new Map()
  items.forEach((c,i)=>{
   const label=c.Added>0&&Date.now()-(c.Added>1e15?c.Added/1e6:c.Added>1e12?c.Added:c.Added*1000)<604800000?'Recently added':collectionOf(c)
   if(!groups.has(label))groups.set(label,[])
   groups.get(label).push(html[i])
  })
  return [...groups].map(([label,rows])=>'<section class="smartRail"><h3>'+label+' · '+rows.length+'</h3><div tabindex="0">'+rows.join('')+'</div></section>').join('')
 }
 function inGroup(c,label){
  if(label==='Recently added')return c.Added>0&&Date.now()-(c.Added>1e15?c.Added/1e6:c.Added>1e12?c.Added:c.Added*1000)<604800000
  return tracks(c).some(v=>playable(v)&&(label==='In progress'?position(c,v)>0:!played(c,v)))
 }
 function artwork(id){
  const url=read('cover.'+id,'')
  return typeof url==='string'&&url.startsWith('data:image/jpeg;base64,')?url:''
 }
 function chooseCover(c){
  const d=drawer('Library artwork','<p>Choose an image for '+esc(c.Title)+' in this browser.</p><input type="file" accept="image/jpeg,image/png,image/webp"><img class="preview" alt="Cover preview"><p role="status"></p><button class="primary" disabled>Use image</button> <button data-clear>Use original</button>')
  const img=d.querySelector('img'),save=d.querySelector('.primary'),msg=d.querySelector('[role=status]')
  const src=artwork(c.ID)||(pod?root.querySelector('.hero img')?.src:cover(c))
  if(src)img.src=src
  d.querySelector('input').onchange=async e=>{
   save.disabled=true
   const file=e.target.files[0];if(!file)return
   try{
    if(file.size>16000000||!/^image\/(jpeg|png|webp)$/.test(file.type))throw Error()
    const bitmap=await createImageBitmap(file)
    const canvas=document.createElement('canvas'),scale=Math.min(1,640/Math.max(bitmap.width,bitmap.height))
    canvas.width=bitmap.width*scale;canvas.height=bitmap.height*scale
    canvas.getContext('2d').drawImage(bitmap,0,0,canvas.width,canvas.height);bitmap.close()
    img.src=canvas.toDataURL('image/jpeg',.84);msg.textContent='';save.disabled=false
   }catch{msg.textContent='Choose a JPEG, PNG or WebP under 16 MB.'}
  }
  save.onclick=()=>{try{write('cover.'+c.ID,img.src)}catch{msg.textContent='Browser storage full.';return}d.close();render()}
  d.querySelector('[data-clear]').onclick=()=>{localStorage.removeItem(key+'cover.'+c.ID);d.close();render()}
 }
 function summary(){
  const data=source(),stored=new Map(),week=Array(7).fill(0)
  const days=week.map((_,i)=>{const d=new Date();d.setDate(d.getDate()-6+i);return d})
  const dates=days.map(x=>x.toDateString())
  let failed=0,activeCount=0,count=0,total=0
  for(const c of data)for(const v of tracks(c)){
   if(v.Status==='Failed')failed++
   if(v.Status==='Downloading')activeCount++
   if(v.Status!=='Downloaded')continue
   const label=c.Single?'Direct':c.Kind||'Creators',n=Number(v.Size||v.Bytes)||0
   stored.set(label,(stored.get(label)||0)+n);total+=n;count++
   const i=dates.indexOf(new Date(finished(v)).toDateString());if(i>=0)week[i]++
  }
  return {stored,week,days,failed,activeCount,count,total}
 }
 function insights(){
  const {stored,week,days,failed,total}=summary()
  const peak=Math.max(1,...week)
  return `<div class="insights"><div><h3>Last 7 days · ${week.reduce((a,b)=>a+b)} downloads</h3><div class="week">${week.map((n,i)=>'<div><b>'+n+'</b><i style="height:'+Math.max(1,60*n/peak)+'px"></i>'+days[i].toLocaleDateString(undefined,{weekday:'short'})+'</div>').join('')}</div></div><div><h3>Library storage</h3>${[...stored].map(([k,n])=>'<label>'+esc(k)+' · '+(pod?size(n)||'0 B':bytes(n))+'<progress max="'+(total||1)+'" value="'+n+'"></progress></label>').join('')||'No downloaded files yet.'}<button data-health class="${failed?'danger':'healthy'}">● ${failed?failed+' failed downloads':'No failed downloads'} · System health</button></div></div>`
 }
 function health(){
  const d=drawer('System health','<div role="status">Checking server…</div><pre></pre>'+copyButton('Copy diagnostic report'))
  const status=d.querySelector('[role=status]'),report=d.querySelector('pre')
  const download=document.createElement('button');download.textContent='Download report';download.disabled=true
  download.onclick=()=>{const a=document.createElement('a');a.download=(pod?'podarr':'playarr')+'-health.txt';a.href=URL.createObjectURL(new Blob([report.textContent],{type:'text/plain'}));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)}
  report.parentNode.append(download)
  const refresh=async()=>{
   if(!d.open)return
   const start=performance.now()
   let issues=0,ok=false
   try{
    const x=pod?await api('health'):await sys('status')
    issues=pod?Object.values(x).filter(t=>/failed|error|missing|unavailable/i.test(String(t))).length:x.Issues?.length||0
    ok=true
   }catch{}
   if(!d.open)return
   const {failed,activeCount,count,total}=summary()
   status.className=ok&&!issues?'healthy':'danger'
   status.textContent=(ok?'● Connected · '+Math.round(performance.now()-start)+' ms':'● Server unreachable')+' · '+new Date().toLocaleTimeString()
   report.textContent=[pod?'PodArr':'PlayArr',new Date().toISOString(),ok?'Server issues: '+issues:'Offline','Downloaded: '+count,'Bytes: '+total,'Active: '+activeCount,'Failed: '+failed].join('\n')
   download.disabled=false;setTimeout(refresh,10000)
  }
  refresh()
 }
 const queueKey=pod?'podarr.queries':'playarr.queries'
 function palette(){
  if(document.querySelector('dialog[open]'))return
  const d=drawer('Commands','<input type="search" aria-label="Find command" placeholder="Find a page, title or action"><div class="cmds"></div>')
  const input=d.querySelector('input'),list=d.querySelector('.cmds')
  function refresh(){
   const nav=[...document.querySelectorAll('nav button[data-view],nav button[data-act]')].map(b=>[b.title||b.textContent,()=>b.click()])
   if(pod)for(const name of libraryViews.slice(1))nav.push(['Library · '+name,()=>navigate(name)])
   const actions=[...nav,['Search this page',()=>(document.getElementById('findSetting')||document.getElementById('search')).focus()],['System health',health],['Keyboard shortcuts',()=>document.getElementById('arrHelp').showModal()]]
   const allowed='Notification' in window&&window.isSecureContext
   const enabled=read('notify',false)
   actions.push([(enabled?'Disable':'Enable')+' download notifications',async()=>{
    if(!enabled&&(!allowed||await Notification.requestPermission()!=='granted'))return drawer('Notifications','Allow browser notifications on HTTPS or localhost.')
    write('notify',!enabled)
   }])
   if(!document.querySelector('#savePrefs:not(:disabled),#tools small:not(:empty)')){
    for(const c of source())actions.push([c.Title,()=>{if(pod)go(c.Kind,c.ID);else{channel=c.ID;view='Library';category=c.Kind||'Creators';render();root.scrollTop=0}}])
   }
   list.replaceChildren()
   const matches=actions.filter(([t])=>t.toLowerCase().includes(input.value.toLowerCase()))
   for(const [text,fn] of matches.slice(0,40)){
    const b=document.createElement('button');b.textContent=text;b.onclick=()=>{d.close();fn()};list.append(b)
   }
   if(!matches.length)list.textContent='No matching commands'
   const queries=JSON.parse(localStorage.getItem(queueKey)||'[]')
   if(!input.value&&queries.length){
    const heading=document.createElement('h3');heading.textContent='Recent searches';list.append(heading)
    for(const q of queries){
     const b=document.createElement('button');b.textContent='Remove · '+q
     b.onclick=()=>{localStorage.setItem(queueKey,JSON.stringify(queries.filter(x=>x!==q)));document.getElementById('recentQueries')?.replaceChildren(...queries.filter(x=>x!==q).map(x=>new Option(x,x)));refresh()};list.append(b)
    }
   }
  }
  input.oninput=refresh
  d.onkeydown=e=>{
   if(e.key==='Enter'&&e.target===input){e.preventDefault();list.querySelector('button')?.click()}
   if(e.key==='ArrowDown'||e.key==='ArrowUp'){
    e.preventDefault();const els=[input,...list.querySelectorAll('button')]
    els[Math.max(0,Math.min(els.length-1,els.indexOf(e.target)+(e.key==='ArrowDown'?1:-1)))].focus()
   }
  }
  refresh();input.focus()
 }
 const cmd=document.createElement('button')
 cmd.textContent=/Mac|iPhone|iPad/.test(navigator.platform)?'⌘ K':'Ctrl K';cmd.className='cmdKey';cmd.title='Commands (Ctrl or Cmd + K)';cmd.setAttribute('aria-label',cmd.title)
 cmd.onclick=palette;header.insertBefore(cmd,badge)
 document.addEventListener('keydown',e=>{if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k'){e.preventDefault();palette()}})
 let previousJobs=new Set()
 function notifications(){
  const next=new Set()
  for(const c of source())for(const v of tracks(c)){
   const id=c.ID+'/'+v.ID
   if(['Downloading','Queued'].includes(v.Status))next.add(id)
   else if(v.Status==='Downloaded'&&previousJobs.has(id)&&read('notify',false)&&window.Notification?.permission==='granted'){
    try{new Notification('Download complete',{body:c.Title+' · '+v.Title,tag:id})}catch{}
   }
  }
  previousJobs=next
 }

 function playback(c,v,p){
  const host=p.closest('#player,#videoDock')
  host.classList.remove('soundOnly')
  const launch=(show,item)=>pod?playEpisode(show,item):watchLocal(show,item)
  const button=document.createElement('button')
  button.textContent='•••';button.title='Playback options';button.setAttribute('aria-label',button.title)

  if(pod)host.querySelector('.transport').append(button)
  else host.querySelector('[data-pip]').before(button)
  const session=[c.ID,v.ID]
  p.addEventListener('playing',()=>write('resume',session))
  host.querySelector('#stopPlayer,[data-close]').addEventListener('click',()=>write('resume',null))
  p.addEventListener('ended',()=>write('resume',null))
  rememberTracks(p,read)
  let chapters=[]
  const parse=()=>{
   for(const t of p.textTracks)if(t.kind==='chapters'){
    t.mode='hidden'
    if(t.cues?.length)chapters=Array.from(t.cues,x=>({startTime:x.startTime,title:x.text}))
   }
  }
  p.addEventListener('loadedmetadata',parse)
  button.onclick=async()=>{
   parse()
   const videos=tracks(c).filter(playable),i=videos.findIndex(x=>x.ID===v.ID)
   const d=drawer('Playback options','<p>'+esc(v.Title)+'</p><div class="neighbors"></div><div class="captionTools"></div><div class="chapters"></div>')
   playerMarks(d,p,c,v,read,write)
   playbackChoices(d,p,read,write)
   for(const step of [-1,1]){
    const target=videos[i+step],b=document.createElement('button')
    b.textContent=step<0?'Previous':'Next';b.disabled=!target;b.title=target?.Title||'No downloaded episode'
    b.onclick=()=>{d.close();launch(c,target)}
    d.querySelector('.neighbors').append(b)
   }
   if(p.tagName==='VIDEO'){
    const controls=d.querySelector('.captionTools')
    controls.innerHTML='<button data-sound>'+(host.classList.contains('soundOnly')?'Show video':'Audio only')+'</button><label>Subtitles<select></select></label><label>Load subtitles (.vtt or .srt)<input type="file" accept=".vtt,.srt"></label><p role="status"></p>'
    controls.querySelector('button').onclick=()=>{host.classList.toggle('soundOnly');d.close()}
    const select=controls.querySelector('select')
    const titles=()=>Array.from(p.textTracks).filter(x=>['captions','subtitles'].includes(x.kind))
    const update=()=>select.replaceChildren(new Option('Off',''),...titles().map((x,i)=>new Option(x.label||x.language||'Track '+(i+1),String(i),false,x.mode==='showing')))
    select.onchange=()=>{
     const t=titles()[Number(select.value)]
     write('captionTrack',select.value===''?'off':t.language||t.label)
     titles().forEach((x,i)=>x.mode=String(i)===select.value?'showing':'disabled')
    }
    update()
    controls.querySelector('input').onchange=async e=>{
     const file=e.target.files[0];if(!file)return
     const msg=controls.querySelector('p')
     if(file.size>5000000){msg.textContent='Choose a file under 5 MB.';return}
     const text=(await file.text()).replace(/^\uFEFF/,'').replace(/\r/g,'')
     const data=/^WEBVTT/.test(text)?text:'WEBVTT\n\n'+text.replace(/(\d\d:\d\d:\d\d),(\d{3})/g,'$1.$2')
     const t=document.createElement('track')
     t.kind='subtitles';t.label=file.name
     t.src=URL.createObjectURL(new Blob([data],{type:'text/vtt'}))
     t.onload=()=>{URL.revokeObjectURL(t.src);update();msg.textContent='Subtitles loaded'}
     t.onerror=()=>{URL.revokeObjectURL(t.src);t.remove();msg.textContent='Unable to load subtitles.';update()}
     p.append(t);update();select.value=String(titles().length-1);select.onchange()
    }
   }
   const area=d.querySelector('.chapters')
   const time=document.createElement('small')
   time.textContent='Use the timeline to seek. Chapters appear when available.'
   area.before(time)
   area.textContent='Loading timeline…'
   if(pod&&v.Chapters&&!chapters.length)try{
    const doc=JSON.parse(await api('material',{ID:c.ID,Episode:v.ID,Kind:'Chapters'}))
    chapters=doc.chapters.filter(x=>Number.isFinite(x.startTime)&&x.startTime>=0)
   }catch{}
   if(!d.open)return
   const duration=Number.isFinite(p.duration)?p.duration:0
   area.innerHTML='<input aria-label="Playback timeline" type="range" min="0" max="'+duration+'" value="'+p.currentTime+'" list="ticks"><datalist id="ticks"></datalist>'
   area.firstChild.oninput=e=>p.currentTime=+e.target.value
   const strip=document.createElement('div')
   strip.className='chapterStrip'
   if(duration&&chapters.length)area.append(strip)
   for(const x of chapters){
    if(duration&&x.startTime<=duration){
     const marker=document.createElement('button')
     marker.title=x.title||'Chapter at '+Math.floor(x.startTime)+' seconds'
     marker.setAttribute('aria-label',marker.title)
     marker.style.left=(100*x.startTime/duration)+'%'
     marker.onclick=()=>{p.currentTime=x.startTime;d.close()}
     strip.append(marker)
    }
    area.children[1].append(new Option(x.title,String(x.startTime)))
    const b=document.createElement('button')
    b.textContent=Math.floor(x.startTime/60)+':'+String(Math.floor(x.startTime%60)).padStart(2,'0')+' · '+(x.title||'Chapter')
    b.onclick=()=>{p.currentTime=x.startTime;d.close()};area.append(b)
   }
  }
 }
 function resumePrompt(){
  const last=read('resume',null)
  if(!last||document.querySelector('#player audio,#player video,#videoDock'))return ''
  const c=source().find(x=>x.ID===last[0]),v=c&&tracks(c).find(x=>x.ID===last[1]&&playable(x))
  if(!v||!(position(c,v)>0))return ''
  return `<div class="resumePrompt"><button class="primary" data-direct="${esc(c.ID)}" data-track="${esc(v.ID)}">Resume · ${esc(v.Title)}</button><button data-dismiss-resume>Dismiss</button></div>`
 }
 function rowArt(c,v,html){
  if(!playable(v))return html
  const length=pod?v.PlayLength:readLength(c,v)||v.Duration
  const pos=position(c,v)
  return `<button type="button" class="thumbStart" ${(pod?v.Played:localStorage.getItem(positionKey(c,v))==='done')?'data-finished':''} data-direct="${esc(c.ID)}" data-track="${esc(v.ID)}" aria-label="Play ${esc(v.Title)}">${html}<span>▶</span>${length&&pos>0?'<progress max="'+length+'" value="'+pos+'"></progress>':''}</button>`
 }
 function readLength(c,v){return Number(localStorage.getItem(positionKey(c,v)+'.length'))||v.Duration}
 function stats(v){
  const n=pod?v.Size:v.Bytes
  if(!n)return ''
  const format=pod?size:bytes
  const s=v.DownloadSeconds
  return format(n)+(s?' · '+Math.floor(s/60)+':'+String(s%60).padStart(2,'0')+' · '+format(Math.round(n/s))+'/s':'')
 }
 function defaultsFor(host,defaults){
  if(!host?.isConnected||!defaults)return
  const fields=[]
  for(const el of host.querySelectorAll(pod?'[data-key]':'input[name],select[name]')){
   const name=pod?el.dataset.key:el.name
   const value=name.split('.').reduce((x,k)=>x?.[k],defaults)
   if(!['number','string','boolean'].includes(typeof value)||el.type==='password'||(el.disabled&&!el.closest('.mediaAccess'))||el.readOnly||el.type==='hidden')continue
   if(el.tagName==='SELECT'&&![...el.options].some(o=>o.value===String(value)))continue
   const val=()=>el.type==='checkbox'?el.checked:el.value
   const label=el.closest('label,.setting')||el
   const reset=document.createElement('button')
   reset.type='button';reset.className='resetOne';reset.textContent='↶ Reset';reset.title='Reset '+name
   if(label.closest('.mediaAccess')){
    const row=document.createElement('div')
    row.className='modeRow'
    label.before(row)
    row.append(label,reset)
   }else label.after(reset)
   const mark=()=>{reset.hidden=String(val())===String(value);label.classList.toggle('nonDefault',!reset.hidden)}
   mark();el.addEventListener('input',mark)
   fields.push(()=>{if(el.type==='checkbox')el.checked=value;else el.value=value;el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}))})
   reset.onclick=fields.at(-1);el.addEventListener('change',mark)
  }
  if(!fields.length)return
  host.classList.add('settingsGrid')
  const line=document.createElement('div')
  line.className='defaultsLine'
  line.innerHTML='<button type="button">Restore section defaults</button> <small>Blue marks a custom value. Review changes before saving.</small>'
  line.firstChild.onclick=()=>fields.forEach(fn=>fn())
  host.prepend(line)
 }
 let anchor=''
 const selectedTitles=new Set()
 document.addEventListener('click',e=>{
  if(e.target.closest('[data-health]')){e.stopPropagation();health();return}
  if(e.target.closest('[data-dismiss-resume]')){e.stopPropagation();write('resume',null);e.target.closest('.resumePrompt').remove();return}
  const cover=e.target.closest('[data-cover-id]')
  if(cover){e.stopPropagation();chooseCover(source().find(c=>c.ID===cover.dataset.coverId));return}
  const b=e.target.closest('.libopen,.podOpen')
  if(!b||!(e.metaKey||e.ctrlKey||e.shiftKey))return
  e.preventDefault();e.stopPropagation()
  const cards=[...root.querySelectorAll('.libopen,.podOpen')]
  const id=x=>pod?x.closest('.pod').dataset.id:x.dataset.c
  const set=pod?marked:selectedTitles
  const i=cards.findIndex(x=>id(x)===anchor),j=cards.indexOf(b)
  if(e.shiftKey&&i>=0)cards.slice(Math.min(i,j),Math.max(i,j)+1).forEach(x=>set.add(id(x)))
  else if(set.has(id(b)))set.delete(id(b));else set.add(id(b))
  anchor=id(b)
  if(pod){bulkMode=true;render()}
  else showSelection()
 },true)
 function showSelection(){
  if(pod)return
  const cards=[...root.querySelectorAll('.libopen')]
  const visible=new Set(cards.map(x=>x.dataset.c))
  for(const id of selectedTitles)if(!visible.has(id))selectedTitles.delete(id)
  cards.forEach(b=>b.closest('article,tr')?.classList.toggle('picked',selectedTitles.has(b.dataset.c)))
  const edit=root.querySelector('[data-act=batch]')
  if(edit)edit.textContent=selectedTitles.size?'Bulk edit · '+selectedTitles.size:'Bulk edit'
 }
 function undo(text,fn){
  document.querySelector('.undoStrip')?.remove()
  const bar=document.createElement('aside');bar.className='undoStrip'
  bar.textContent=text
  const b=document.createElement('button');b.textContent='Undo';bar.append(b)
  b.onclick=async()=>{b.disabled=true;try{await fn();bar.remove()}catch{bar.textContent='Could not undo the change.'}}
  document.body.append(bar);setTimeout(()=>bar.remove(),8000)
 }

 root.addEventListener('scroll',()=>{
  const hero=root.querySelector(':scope > .hero')
  root.classList.toggle('pastCover',!!hero&&root.scrollTop>hero.offsetHeight)
 },{passive:true})
 let lastPage=''
 function neighbors(c,v,host,open){
  const list=tracks(c),i=list.findIndex(x=>x.ID===v.ID)
  if(i<0||list.length<2)return
  const bar=document.createElement('div')
  bar.className='actions'
  for(const step of [-1,1]){
   const item=list[i+step],b=document.createElement('button')
   b.type='button';b.textContent=step<0?'‹ Previous episode':'Next episode ›'
   b.disabled=!item;b.title=item?.Title||''
   b.onclick=()=>open(item);bar.append(b)
  }
  host.prepend(bar)
 }
 const updateDock=libraryDock({pod,read})
 const hub=libraryHub({pod,root,drawer,source,tracks,read,write})
 function transition(){
  hub.schedule()
  updateDock(view)
  if(view!=='Home')shelfObserver?.disconnect()
  const page=view+(pod?selected:channel)
  if(page!==lastPage){
   root.classList.remove('enterView','pastCover')
   requestAnimationFrame(()=>root.classList.add('enterView'))
   lastPage=page
  }
 }
 function playLink(c,hero=false){
  const files=tracks(c).filter(playable)
  if(!files.length)return ''
  const done=x=>pod?x.Played:localStorage.getItem(positionKey(c,x))==='done'
  const completed=files.filter(done).length
  const ordered=!pod&&c.Kind==='TV Shows'?[...files].sort((a,b)=>a.Season-b.Season||a.Episode-b.Episode):files
  const v=files.filter(x=>position(c,x)>0).sort((a,b)=>pod?b.LastPlayed-a.LastPlayed:Number(localStorage.getItem(positionKey(c,b)+'.last'))-Number(localStorage.getItem(positionKey(c,a)+'.last')))[0]||ordered.find(x=>!done(x))||ordered[0]
  const pos=position(c,v)||0
  const length=pod?v.PlayLength:Number(localStorage.getItem(positionKey(c,v)+'.length'))||v.Duration
  const label=pos?'Continue '+(pod&&c.Kind==='Audio'?'listening':'watching'):'Play'
  const text=esc(label+' · '+(v.Title||c.Title))
  const hint=hero?'<span class="hubNext">'+(files.length>1&&!done(v)?(pos?'Resume · ':'Up next · ')+esc(v.Title||c.Title):'')+(v.Height?' <small>'+Number(v.Height)+'p</small>':'')+'</span><span class="hubLinks" data-server-title="'+esc(c.ID)+'" data-next="'+esc(v.ID)+'" hidden></span>':completed?'<span class="hubPlayed" title="'+completed+' of '+files.length+' downloads '+(pod&&c.Kind==='Audio'?'listened to':'watched')+'">'+(completed===files.length?'✓':completed+' / '+files.length)+'</span>':''
  return `<button type="button" class="${hero?'primary startHere':'artPlay'}" data-direct="${esc(c.ID)}" data-track="${esc(v.ID)}" title="${text}" aria-label="${text}"><svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M6 3L21 12L6 21Z"/></svg>${hero?label:''}</button>${!hero&&pos&&length?'<span class="artLine" style="--played:'+Math.min(100,100*pos/length)+'%"></span>':''}${hint}${hero?'':'<span class="serverMark" data-linked-poster="'+esc(c.ID)+'" hidden></span>'}`
 }
 function playing(c,v,p){
  playback(c,v,p)
  document.querySelectorAll('.onAir').forEach(el=>el.classList.remove('onAir'))
  const mark=()=>{
   for(const el of root.querySelectorAll('.row[data-episode],.row[data-v],tr[data-v]')){
    el.classList.toggle('onAir',p.isConnected&&!p.ended&&(el.dataset.c||el.dataset.id)===c.ID&&(el.dataset.v||el.dataset.episode)===v.ID)
   }
  }
  mark()
  const observer=new MutationObserver(records=>{
   if(!p.isConnected){
    observer.disconnect()
    if(!document.querySelector('#player audio,#player video,#videoDock video'))mark()
    return
   }
   if(records.some(r=>Array.from(r.addedNodes).some(n=>n.nodeType===1&&(n.matches('.row,tr')||n.querySelector('.row,tr')))))mark()
  })
  observer.observe(document.body,{subtree:true,childList:true})
  p.addEventListener('ended',mark)
  p.addEventListener('play',mark)
 }
 function countdown(p,title,start){
  const host=p.closest('#player,#videoDock')
  if(!host||!p.ended)return
  host.querySelector('.nextUp button:last-child')?.click()
  const box=document.createElement('div')
  box.className='nextUp'
  box.innerHTML='<span role="status"></span><button>Play now</button><button>Cancel</button>'
  host.append(box)
  let seconds=Number(read('nextDelay',8))||8
  box.querySelectorAll('button').forEach(b=>b.type='button')
  const paint=()=>box.firstChild.textContent='Up next in '+seconds+'s · '+title
  paint()
  function stop(){clearInterval(timer);box.remove();p.removeEventListener('play',stop)}
  function run(){stop();if(p.isConnected&&p.ended)start()}
  const timer=setInterval(()=>{if(!p.isConnected||!box.isConnected||!p.ended)return stop();if(--seconds===0)run();else paint()},1000)
  p.addEventListener('play',stop)
  box.children[1].onclick=run;box.lastChild.onclick=stop
 }
 const samples=[]
 let sampleAt=0
 function spark(){
  if(samples.length<2||pod&&view==='Queue')return ''
  const peak=Math.max(1,...samples)
  return `<div class="spark"><small>Download speed · peak ${fmt(peak)}</small><svg role="img" aria-label="Recent combined download speed" viewBox="0 0 300 36" preserveAspectRatio="none"><polyline fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" points="${samples.map((n,i)=>[300*i/(samples.length-1),34-32*n/peak].join(',')).join(' ')}"/></svg></div>`
 }
 const openTech=new Set()
 root.addEventListener('toggle',e=>{
  const id=e.target.dataset.tech
  if(id&&e.target.isConnected)e.target.open?openTech.add(id):openTech.delete(id)
 },true)
 function tech(v,c){
  const id=JSON.stringify([c.ID,v.ID])
  const lines=[v.Title,v.Hold?'Paused':v.Status,v.Stage,v.Type||v.Ext,v.Technical,v.Height?v.Height+'p':'',v.File||v.LocalPath,v.Error].filter(Boolean).join('\n')
  return '<details class="tech" data-tech="'+esc(id)+'" '+(openTech.has(id)?'open':'')+'><summary>Details</summary><pre>'+esc(lines)+'</pre>'+copyButton('Copy details')+'</details>'
 }
 function copyButton(label){
  return '<button type="button" class="copyData" data-copy-text>'+label+'</button>'
 }
 function apiCopy(){return '<p><code>'+esc(location.origin+'/api/v1/system/status')+'</code> '+copyButton('Copy API URL')+'</p>'}
 function checked(name,ok){
  const last=read('success.'+name,0)
  write('success.'+name,ok?Date.now():last)
  write('test.'+name,ok?'Passed':'Failed')
 }
 function stamp(name){
  const t=read('success.'+name,0),status=read('test.'+name,'')
  return status?'<small class="testStamp">'+esc(name)+' · '+status+(t?' · Last success '+new Date(t).toLocaleString():'')+'</small>':''
 }
 document.addEventListener('click',async e=>{
  const b=e.target.closest('button[data-direct],button[data-copy-text]')
  if(!b)return
  e.stopPropagation()
  if(b.hasAttribute('data-direct')){
   const c=source().find(x=>x.ID===b.dataset.direct)
   const v=c&&tracks(c).find(x=>x.ID===b.dataset.track&&playable(x))
   if(v)pod?playEpisode(c,v):watchLocal(c,v)
   return
  }
  const value=b.previousElementSibling.textContent
  const original=b.dataset.original||b.textContent;b.dataset.original=original
  try{
   if(navigator.clipboard)await navigator.clipboard.writeText(value)
   else{
    const area=document.createElement('textarea');area.value=value;b.parentNode.append(area);area.select()
    try{if(!document.execCommand('copy'))throw Error()}finally{area.remove();b.focus()}
   }
   b.textContent='Copied'
  }catch{b.textContent='Copy unavailable'}
  setTimeout(()=>b.textContent=original,1800)
 },true)
 function jobs(items){
  notifications()
  currentJobs=items
  requestAnimationFrame(()=>{
   const menu=document.querySelector(pod?'nav [data-view="Queue"]':'nav [data-act="Queue"]')
   if(!menu)return
   const known=items.length&&items.every(x=>x.size>0)
   const pct=known?Math.min(100,items.reduce((s,x)=>s+x.done,0)*100/items.reduce((s,x)=>s+x.size,0)):0
   menu.classList.toggle('hubProgress',!!known);menu.style.setProperty('--hub-pct',pct+'%')
   if(known)menu.title='Queue · '+Math.floor(pct)+'%';else if(menu.title.startsWith('Queue ·'))menu.title='Queue'
   arrUI.queueStatus(pod)
  })
  const speed=items.reduce((s,j)=>s+j.speed,0)
  if(!items.length)samples.length=0
  else if(!samples.length||Date.now()-sampleAt>=900){
   sampleAt=Date.now();samples.push(speed)
   if(samples.length>60)samples.shift()
  }
  badge.hidden=!items.length
  badge.innerHTML=svg('down')+' '+items.length+'<span> · '+fmt(speed)+'</span>'
  if(speed!==lastSpeed&&!matchMedia('(prefers-reduced-motion: reduce)').matches)badge.animate([{opacity:.65},{opacity:1}],{duration:280})
  lastSpeed=speed
  for(const el of root.querySelectorAll('[data-total-rate]'))el.innerHTML=total()
 }
 function total(){
  const all=currentJobs
  if(!all.length)return '<p class="muted">No active downloads</p>'
  const bytes=all.reduce((a,j)=>a+j.done,0),max=all.reduce((a,j)=>a+j.size,0)
  const known=max>0&&all.every(j=>j.size>0)
  if(view==='Queue'&&!known)return ''
  const pct=known?Math.min(100,100*bytes/max):0
  return `<div class="totalLine"><b>${all.length} in queue</b><progress aria-label="Combined progress" max="100" ${known?'value="'+pct+'"':''}></progress><span>${known?pct.toFixed(1)+'%':'Size pending'} · ${fmt(lastSpeed)}</span></div>${spark()}`
 }
 function svg(k){
  const paths={down:'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',filter:'M3 5h18M6 12h12M9 19h6',up:'M5 15l7-7 7 7',next:'M5 9l7 7 7-7',edit:'M4 20l5-1L21 7l-4-4L5 15zM14 6l4 4',refresh:'M18 7a8 8 0 1 0 2 9M18 2v5h-5'}
  return `<svg width="17" height="17" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[k]}"/></svg>`
 }
 function filters(values,html){
  const n=values.filter(x=>x&&x!=='All').length
  return `<details class="filterMenu"><summary>${svg('filter')} Filters${n?' · '+n:''}</summary><div>${html}<button type="button" data-reset-filters>Reset filters</button></div></details>`
 }
 function letter(title){
  const first=title.trim().normalize('NFC')[0]?.toUpperCase()||''
  const x='ÅÄÖ'.includes(first)?first:first.normalize('NFD')[0]
  return /^[A-ZÅÄÖ]$/.test(x)?x:'#'
 }
 function alphabet(items,choice){
  const used=new Set(items.map(c=>letter(c.Title)))
  return '<div class="letters" aria-label="Filter by first letter">'+['All',...'ABCDEFGHIJKLMNOPQRSTUVWXYZÅÄÖ','#'].map(l=>`<button data-letter="${l}" aria-pressed="${(choice||'All')===l}" ${l!=='All'&&!used.has(l)?'disabled':''}>${l}</button>`).join('')+'</div>'
 }
 let names=[]
 let shelfObserver
 function wireShelves(){
  const layout=document.querySelector('.homeLayout')
  if(!layout||layout.dataset.wired)return
  layout.dataset.wired='true'
  shelfObserver?.disconnect()
  const bar=document.querySelector('#main>.bar')
  const tools=layout.querySelector('.homeTools')
  if(bar&&tools)bar.append(tools)
  const refresh=new Map()
  shelfObserver=new ResizeObserver(entries=>entries.forEach(({target})=>refresh.get(target)?.()))
  for(const rail of layout.querySelectorAll('.homePiece>.rail')){
   const heading=rail.previousElementSibling
   if(!heading||heading.querySelector('.railSteps'))continue
   const title=heading.textContent
   const controls=document.createElement('span')
   controls.className='railSteps'
   const buttons=[-1,1].map(direction=>{
    const button=document.createElement('button')
    button.type='button';button.textContent=direction<0?'‹':'›'
    button.setAttribute('aria-label',(direction<0?'Previous':'Next')+' · '+title)
    button.onclick=()=>rail.scrollBy({left:direction*rail.clientWidth*.9,behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'})
    controls.append(button);return button
   })
   heading.append(controls)
   const update=()=>{
    const max=rail.scrollWidth-rail.clientWidth
    controls.hidden=max<2
    buttons[0].disabled=rail.scrollLeft<2
    buttons[1].disabled=rail.scrollLeft>=max-2
   }
   refresh.set(rail,update);shelfObserver.observe(rail)
   rail.addEventListener('scroll',update,{passive:true});update()
  }
 }
 function remaining(pos,total){
  if(!(total>pos&&pos>0))return ''
  const mins=Math.ceil((total-pos)/60)
  return `<small class="remaining">${mins>=60?Math.floor(mins/60)+' h ':''}${mins%60} min left</small><progress max="${Number(total)}" value="${Number(pos)}" aria-label="Playback"></progress>`
 }
 function home(parts,welcome=""){
  requestAnimationFrame(wireShelves)

  const missing=source().flatMap(c=>tracks(c).filter(v=>pod?v.Status==='Missing':v.Missing).map(v=>({c,v})))
  parts['Missing files']=missing.length?'<h3>Missing files · '+missing.length+'</h3>'+missing.slice(0,5).map(({c,v})=>'<p>'+esc(c.Title)+' · '+esc(v.Title)+'</p>').join(''):''
  parts['Library health']='<div data-library-health></div>'
  parts['Weekly activity']=insights()
  if(parts['Upcoming releases'])parts['Upcoming releases']='<div class="releaseTimeline">'+parts['Upcoming releases']+'</div>'
  names=Object.keys(parts)
  const order=[...new Set([...read('order',[]),...names])].filter(x=>names.includes(x))
  const hidden=read('hidden',[])
  return welcome+resumePrompt()+'<div class="homeLayout"><div class="homeTools"><button data-arrange>Customize dashboard</button></div>'+(order.filter(x=>parts[x]&&!hidden.includes(x)).map(x=>'<section class="homePiece">'+parts[x]+'</section>').join('')||'<p>No activity in the selected sections. Customize the dashboard to show more.</p>')+'</div>'
 }
 function arrange(){
  const dlg=document.createElement('dialog')
  dlg.className='arrDrawer';dlg.setAttribute('aria-label','Customize dashboard')
  const order=[...new Set([...read('order',[]),...names])].filter(x=>names.includes(x))
  const hide=new Set(read('hidden',[]))
  dlg.innerHTML='<h2>Customize dashboard</h2><section></section><footer><button>Cancel</button><button class="primary">Save layout</button></footer>'
  const host=dlg.querySelector('section')
  function paint(){
   host.innerHTML=order.map((x,i)=>`<div><label><input type="checkbox" ${hide.has(x)?'':'checked'}> ${esc(x)}</label><button aria-label="Move ${esc(x)} up" ${i?'':'disabled'}>${svg('up')}</button><button aria-label="Move ${esc(x)} down" ${i===order.length-1?'disabled':''}>${svg('next')}</button></div>`).join('')
   ;[...host.children].forEach((el,i)=>{
    const x=order[i]
    el.querySelector('input').onchange=e=>e.target.checked?hide.delete(x):hide.add(x)
    el.querySelectorAll('button').forEach((b,j)=>b.onclick=()=>{order.splice(i,1);order.splice(i+(j?1:-1),0,x);paint()})
   })
  }
  paint();dlg.querySelector('footer button').onclick=()=>dlg.close()
  dlg.querySelector('.primary').onclick=()=>{write('order',order);write('hidden',[...hide]);dlg.close();render()}
  document.body.append(dlg);dlg.onclose=()=>dlg.remove();dlg.showModal()
 }
 const density=()=>read('density','Standard')
 document.body.dataset.density=density()
 function hideDone(c){
  if(!read('hideDone',false))return false
  const files=tracks(c).filter(v=>v.Status==='Downloaded')
  return files.length>0&&files.every(v=>played(c,v))
 }
 function groupCards(rows,cards,title){
  if(!title||!read('letters',false))return cards.join('')
  return cards.map((card,i)=>{const key=letter(rows[i].Title);return (i&&letter(rows[i-1].Title)===key?'':'<h3 class="letterBreak">'+esc(key)+'</h3>')+card}).join('')
 }
 function posterControl(){
  const size=read('poster',0)
  const sizes=[[0,'Default'],[120,'Compact'],[170,'Comfortable'],[230,'Large']]
  if(size&&!sizes.some(x=>x[0]===size))sizes.push([size,'Custom'])
  return [['hideDone','Hide completed downloads'],['letters','Group by letter when sorted by title']].map(([key,text])=>'<label><input type="checkbox" data-display="'+key+'" '+(read(key,false)?'checked':'')+'>'+text+'</label>').join('')+'<label>Poster size<select data-poster-size>'+sizes.map(([n,s])=>'<option value="'+n+'" '+(n===size?'selected':'')+'>'+s+'</option>').join('')+'</select></label>'
 }
 root.addEventListener('change',e=>{
  if(e.target.dataset.display){write(e.target.dataset.display,e.target.checked);render();return}
  if(!e.target.matches('[data-poster-size]'))return
  const n=Number(e.target.value)
  write('poster',n);document.body.classList.toggle('sized',!!n)
  document.body.style.setProperty('--review-size',n+'px')
 })
 function densityControl(){return '<label>Interface density<select data-density-choice>'+['Compact','Standard','Comfortable'].map(d=>'<option '+(density()===d?'selected':'')+'>'+d+'</option>').join('')+'</select></label>'}
 root.addEventListener('change',e=>{if(e.target.matches('[data-density-choice]')){write('density',e.target.value);document.body.dataset.density=e.target.value}})
 const tabs=new Map(read('itemTabs',[])),sorts=new Map(read('itemSorts',[]))
 function details(id,items,kind,content){
  const files=tabs.get(id)==='files'
  const [sort,dir]=sorts.get(id)||['',1]
  const table=`<div class="fileScroll"><table><thead><tr>${['File','Size','Quality'].map(x=>'<th><button data-sort="'+x+'">'+x+(sort===x?(dir===1?' ↑':' ↓'):'')+'</button></th>').join('')}</tr></thead><tbody>${items.filter(x=>x.Status==='Downloaded'&&(x.LocalPath||x.File)).map(x=>'<tr><td><span>'+esc(x.LocalPath||x.File)+'</span>'+copyButton('Copy path')+(x.Managed&&x.File?'<button class="danger" data-id="'+esc(id)+'" data-episode="'+esc(x.ID)+'" data-tool="deleteDownload">Delete download…</button>':'')+'</td><td>'+esc(size(x.Bytes||x.Size||0)||'—')+'</td><td>'+esc([x.Height?x.Height+'p':'',x.Technical||x.Type||x.Ext].filter(Boolean).join(' · ')||'—')+'</td></tr>').join('')||'<tr><td colspan="3">No downloaded files yet.</td></tr>'}</tbody></table></div>`
  return `<section data-item-view="${esc(id)}"><div class="itemTabs"><button data-tab="episodes" aria-pressed="${!files}">${kind}</button><button data-tab="files" aria-pressed="${files}">Files</button></div>${files?table:'<div class="sortLine" role="group" aria-label="Sort episodes"><span>Sort by</span>'+['Title','Date','Size','Status'].map(x=>'<button data-sort="'+x+'" aria-pressed="'+(sort===x)+'">'+x+(sort===x?(dir===1?' ↑':' ↓'):'')+'</button>').join('')+'</div>'+content()}</section>`
 }
 function sorted(id,items){
  const [k,d]=sorts.get(id)||[]
  if(!k)return items
  const value=x=>({Title:x.Title,Date:x.Date||x.AirDate||x.AirStamp,Size:x.Bytes||x.Size||0,File:x.LocalPath||x.File,Quality:x.Height||x.Type||x.Ext,Status:x.Status})[k]
  return items.slice().sort((x,y)=>d*String(value(x.v||x)??'').localeCompare(String(value(y.v||y)??''),'sv',{numeric:true}))
 }
 function tags(values){return values.filter(Boolean).map(x=>'<span class="mediaTag">'+esc(String(x))+'</span>').join(' ')}
 function highlight(el,query){
  if(!el)return
  const text=el.textContent,i=text.toLowerCase().indexOf(query.toLowerCase())
  if(i<0||!query)return
  const mark=document.createElement('mark');mark.textContent=text.slice(i,i+query.length)
  el.replaceChildren(text.slice(0,i),mark,text.slice(i+query.length))
 }
 root.addEventListener('click',e=>{
  if(e.target.closest('[data-arrange]'))arrange()
  const b=e.target.closest('[data-item-view] [data-sort],[data-item-view] [data-tab]')
  if(b){
   const id=b.closest('[data-item-view]').dataset.itemView,k=b.dataset.sort
   if(k){const old=sorts.get(id);sorts.set(id,[k,old?.[0]===k?-old[1]:1])}
   else{tabs.set(id,b.dataset.tab);sorts.delete(id)}
   write('itemTabs',[...tabs].slice(-150));write('itemSorts',[...sorts].slice(-150))
   const scroll=root.scrollTop;render();root.scrollTop=scroll
  }
 })
 document.addEventListener('click',e=>document.querySelectorAll('.filterMenu[open],.moreActions[open]').forEach(x=>{if(!x.contains(e.target)||e.target.closest('button'))x.open=false}))
 document.addEventListener('keydown',e=>{if(e.key==='Escape')document.querySelectorAll('.filterMenu[open],.moreActions[open]').forEach(x=>x.open=false)})
 const observer=new ResizeObserver(([entry])=>{if(entry.target.isConnected)root.style.setProperty('--toolbar',entry.target.offsetHeight+'px')})
 new MutationObserver(()=>{observer.disconnect();const bar=root.querySelector(':scope>.bar');if(bar)observer.observe(bar)}).observe(root,{childList:true})
 return {hub,askResume:()=>read('askResume',false),hideDone,groupCards,posterControl,skip:hub.skip,mediaServers:page=>libraryReview({pod,source,tracks,drawer,read,write,played,position,artwork},page),remaining,neighbors,transition,stats,undo,defaultsFor,selectedTitles,showSelection,inGroup,shelves,rich,artwork,rowArt,playing,playLink,countdown,tech,copyButton,apiCopy,stamp,checked,home,filters,letter,alphabet,jobs,densityControl,details,sorted,tags,highlight,svg,sorting:id=>sorts.has(id),total}
})()

// Common player and navigation behavior for the two standalone web clients.
function dockVideo(box,video,handle,storeKey){
 const get=k=>localStorage.getItem(storeKey+k)
 const set=(k,v)=>localStorage.setItem(storeKey+k,v)
 box.classList.add('arrDock')
 box.dataset.corner=get('corner')||'br'
 box.style.setProperty('--dockWidth',(Number(get('width'))||470)+'px')
 handle.classList.add('moveDock')
 handle.title='Drag to a corner'
 const tools=document.createElement('div')
 tools.className='dockTools'
 tools.innerHTML='<button type="button" aria-label="Toggle theater mode" aria-pressed="false">Theater</button><button type="button" aria-label="Fullscreen">⛶</button><button type="button" aria-label="Resize player" title="Drag to resize or use arrow keys">⤡</button>'
 box.append(tools)
 const [theater,full,resize]=tools.children
 box.classList.toggle('cinema',get('theater')==='yes')
 theater.setAttribute('aria-pressed',String(box.classList.contains('cinema')))
 theater.onclick=()=>{const on=box.classList.toggle('cinema');set('theater',on?'yes':'no');theater.setAttribute('aria-pressed',String(on))}
 function fullscreen(){
  if(document.fullscreenElement)document.exitFullscreen()
  else if(video.requestFullscreen)video.requestFullscreen().catch(()=>video.webkitEnterFullscreen?.())
  else video.webkitEnterFullscreen?.()
 }
 full.onclick=fullscreen
 video.ondblclick=e=>{e.preventDefault();fullscreen()}
 const width=w=>{
  w=Math.max(300,Math.min(w,innerWidth-28,1100))
  box.style.setProperty('--dockWidth',w+'px');set('width',w)
 }
 resize.onkeydown=e=>{
  if(['ArrowRight','ArrowLeft'].includes(e.key)){e.preventDefault();width(box.offsetWidth+(e.key==='ArrowRight'?30:-30))}
 }
 function grab(el,sizing){
  el.onpointerdown=e=>{
   if(e.button!==0||box.matches('.expanded,.wide,.cinema'))return
   const rect=box.getBoundingClientRect(),start=e.clientX
   el.setPointerCapture(e.pointerId)
   el.onpointermove=m=>{
    if(sizing){width(rect.width+(m.clientX-start)*(box.dataset.corner.endsWith('r')?-1:1));return}
    const dx=Math.max(-rect.left,Math.min(innerWidth-rect.right,m.clientX-start))
    const dy=Math.max(-rect.top,Math.min(innerHeight-rect.bottom,m.clientY-e.clientY))
    box.style.transform=`translate(${dx}px,${dy}px)`
   }
   el.onlostpointercapture=()=>{
    if(!sizing&&box.style.transform){
     const r=box.getBoundingClientRect()
     box.dataset.corner=(r.top+r.height/2<innerHeight/2?'t':'b')+(r.left+r.width/2<innerWidth/2?'l':'r')
     set('corner',box.dataset.corner);box.style.transform=''
    }
    el.onpointermove=null
   }
  }
 }
 grab(handle,false);grab(resize,true)
 let timer
 function reveal(){
  clearTimeout(timer);box.classList.remove('quiet')
  if(!video.paused)timer=setTimeout(()=>{if(!video.paused)box.classList.add('quiet')},2800)
 }
 box.onpointermove=box.onpointerdown=box.onfocusin=reveal
 video.addEventListener('play',reveal);video.addEventListener('pause',reveal)
}
;(()=>{
 const search=document.getElementById('search'),notice=document.getElementById('notice')
 const historyKey=document.getElementById('player')?'podarr.queries':'playarr.queries'
 const recent=()=>JSON.parse(localStorage.getItem(historyKey)||'[]')
 const list=document.createElement('datalist')
 list.id='recentQueries';document.body.append(list)
 function fill(){list.replaceChildren(...recent().map(q=>new Option(q,q)))}
 fill()
 search.setAttribute('aria-label','Search library')
 search.setAttribute('aria-keyshortcuts','/')
 search.setAttribute('list',list.id)
 search.setAttribute('autocomplete','off')
 search.addEventListener('input',()=>search.setAttribute('list',search.value?'':list.id))
 search.addEventListener('change',()=>{
  const text=search.value.trim()
  if(text&&!text.includes('://')){
   localStorage.setItem(historyKey,JSON.stringify([text,...recent().filter(q=>q!==text)].slice(0,6)));fill()
  }
 })
 const help=document.createElement('dialog')
 help.id='arrHelp'
 help.innerHTML='<button type="button" aria-label="Close shortcuts">✕</button><h2>Keyboard shortcuts</h2><p>Ctrl / ⌘ K · Commands</p><p>Ctrl / ⌘ click · Select titles<br>Shift click · Select range</p><p><kbd>/</kbd> Search</p><p><kbd>← ↑ ↓ →</kbd> Move between library cards</p><p><kbd>Enter</kbd> Open selected item</p><p><kbd>Esc</kbd> Close a dialog or leave theater mode</p><p><kbd>?</kbd> Show shortcuts</p><button type="button">Clear recent library searches</button>'
 document.body.append(help)
 help.firstChild.onclick=()=>help.close()
 help.lastChild.onclick=()=>{localStorage.removeItem(historyKey);fill();help.close()}
 document.addEventListener('keydown',e=>{
  if(e.ctrlKey||e.altKey||e.metaKey||e.isComposing||document.querySelector('dialog[open],#addPanel')||e.target.closest('input,textarea,select,video,[contenteditable]'))return
  if(e.key==='?'){e.preventDefault();help.showModal();return}
  if(e.key==='Escape'){document.querySelector('.cinema .dockTools button')?.click();return}
  const current=e.target.closest('.libopen,.podOpen')
  if(!current||!e.key.startsWith('Arrow'))return
  e.preventDefault()
  const cards=[...document.querySelectorAll('main .libopen,main .podOpen')].filter(x=>x.offsetWidth)
  const columns=cards.filter(x=>Math.abs(x.getBoundingClientRect().top-cards[0].getBoundingClientRect().top)<3).length
  cards[cards.indexOf(current)+({ArrowLeft:-1,ArrowRight:1,ArrowUp:-columns,ArrowDown:columns}[e.key])]?.focus()
 })
 notice.tabIndex=0;notice.title='Dismiss notification'
 notice.onclick=()=>notice.textContent=''
 notice.onkeydown=e=>{if(['Enter',' ','Escape'].includes(e.key))notice.click()}
 new MutationObserver(()=>{
  if(!notice.textContent)return
  notice.getAnimations().forEach(a=>a.cancel())
  const ms=historyKey.startsWith('podarr')?6000:notice.dataset.kind==='success'?3500:7000
  notice.animate([{backgroundSize:'100% 3px'},{backgroundSize:'0% 3px'}],{duration:ms,fill:'forwards'})
 }).observe(notice,{childList:true})
})()
