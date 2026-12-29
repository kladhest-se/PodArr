let prefs, draft, section='',dirty=false,previewTimer,previewID=0
const groupIcons={
 Application:'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
 'Media library':'M2 6h8l2 2h10v12H2z',
 'Quality & encoding':'M4 20v-6m0-4V4m8 16V9m0-4V4m8 16v-3m0-4V4M2 10h4v4H2zM10 5h4v4h-4zM18 13h4v4h-4z',
 Downloads:'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',
 Integrations:'M9 15l6-6M7 11l-2 2a4 4 0 0 0 6 6l2-2M11 7l2-2a4 4 0 0 1 6 6l-2 2',
 System:'M3 4h18v16H3zM3 10h18M6 7h1M7 15h3m4 0h3'
}
function sidebarIcon(path){
 return '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="'+path+'"/></svg>'
}
const podGroups=[
 ["Application",[["General", "Application preferences and maintenance", "M3 6h5m4 0h9M3 12h11m4 0h3M3 18h5m4 0h9M8 4h4v4H8zM14 10h4v4h-4zM8 16h4v4H8z"],
  ["Appearance", "Start page and display preferences", "M2 12Q12-4 22 12 12 28 2 12M15 12a3 3 0 1 0-6 0 3 3 0 1 0 6 0"],
  ["Security", "API keys and access controls", "M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3"]]],
 ["Media library",[["Media Management", "Root folders, imports and naming", "M3 13l3-9h12l3 9v7H3z M3 13h18M6 17h1m3 0h1"],
  ["Metadata", "Artwork and episode information", "M9 9h12v12H9zM6 15H3V3h12v3"]]],
 ["Downloads",[["Downloads", "Download limits and file handling", "M12 3v11m-5-5 5 5 5-5M3 16v5h18v-5"],
  ["Quality", "Audio format, bitrate and video resolution", "M3 5h18v14H3zM7 10v4m3-4v4m-3-2h3M14 10h1a2 2 0 0 1 0 4h-1z"],
  ["Automation", "Feed checks, cleanup and backups", "M21 12a9 9 0 1 1-9-9h6M15 1l3 2-3 3M12 8v5l3 2"]]],
 ["Integrations",[["Services", "Podcast directories and search services", "M4 4a16 16 0 0 1 16 16M4 10a10 10 0 0 1 10 10M5 18a1 1 0 1 0 0 2 1 1 0 1 0 0-2"],
  ["Connections", "Plex, Jellyfin and notifications", "M8 7q-5 5 0 10M16 7q5 5 0 10M5 4q-8 8 0 16M19 4q8 8 0 16M12 10a2 2 0 1 0 0 4 2 2 0 1 0 0-4"],
  ["Remote Transcoding", "Remote transcoder connections and priorities", "M3 4h18v6H3z M3 14h18v6H3z M6 7h3 M6 17h3"]]],
 ['System',[['Status','Health, maintenance and backups','M4 4h16v13H4zM2 20h20'],['Updates','Versions and release channels','M12 2v12m-5-5 5 5 5-5M3 15v5h18v-5']]]
]
const sections=podGroups.filter(([title])=>title!=='System').flatMap(g=>g[1].map(row=>row[0]))
function openPreference(name){
 if(name==='Status'||name==='Updates')return navigate(name==='Status'?'System':'Updates')
 section=name
 if(view!=='Settings')return navigate('Settings')
 settingsPage();$('main').scrollTop=0
}
function markPreference(name){
 for(const b of document.querySelectorAll('nav .settingsGroup button')){
  const active=b.dataset.section===name
  b.classList.toggle('active',active)
  if(active){b.setAttribute('aria-current','page');b.parentElement.open=true}
  else b.removeAttribute('aria-current')
 }
}
const kinds=['Audio','Video']
function applyPrefs(){
 $('instance').textContent=document.title=prefs.Name
 document.body.classList.toggle('compact',prefs.Compact)
}
async function navigate(next){
 if(view==='Settings'&&next!=='Settings'&&dirty&&!await sidePanel('Unsaved settings','Your changes have not been saved.',['Discard changes']))return
 if(next==='Settings'&&view!=='Settings'){
 if(!prefs)return notify('Settings unavailable. Reload the page.')
 draft=structuredClone(prefs);dirty=false
 }
 go(next)
 if(libraryViews.includes(next))await load()
}
function valueOfSetting(key){
 return key.split('.').reduce((obj,part)=>obj[part],draft)
}
function setValue(key,value){
 const parts=key.split('.'),field=parts.pop()
 const target=parts.length?draft[parts[0]]:draft
 target[field]=value
 dirty=JSON.stringify(draft)!==JSON.stringify(prefs)
 $('savePrefs').disabled=!dirty
 $('saveStatus').textContent=dirty?'Unsaved changes':''
 if(parts.length)queuePreview()
}
function field(key,title,help='',choices=null){
 const value=key==='YouTubeDelay'?(draft.YouTubeDelay??120):valueOfSetting(key)
 const id='pref-'+key
 let control
 if(choices){
 control='<select id="'+id+'" data-key="'+key+'">'+choices.map(([v,label])=>`<option value="${esc(v)}" ${value===v?'selected':''}>${esc(label)}</option>`).join('')+'</select>'
 }else if(typeof value==='boolean'){
 control=`<input id="${id}" type="checkbox" data-key="${key}" ${value?'checked':''}>`
 }else{
 control=`<input id="${id}" data-key="${key}" type="${typeof value==='number'?'number':'text'}" spellcheck="false" value="${esc(value)}">`
 }
 if(key.endsWith('.Root'))control+='<button data-browse="'+key+'">Browse…</button>'
 return `<div class="setting"><div><label for="${id}">${esc(title)}</label><small>${esc(help)}</small></div><div class="settingValue">${control}</div></div>`
}
function podcastNames(k){
 const lib=draft[k]
 const parts=[
  {key:'Folder',label:'Folder name',tokens:['show','kind','id'],preset:'{show} [{id}]',help:'Include {show} or {id}.'},
  {key:'Seasons',label:'Group by season'},
  {key:'Season',label:'Season folder',tokens:['show','season','kind'],preset:'Season {season}'},
  {key:'File',label:'Episode filename',tokens:['show','kind','id','title','date','season','episode','number','format'],preset:'{title} [{id}]',help:'Include {title}, {number} or {id}. PodArr adds the extension.'}
 ]
 editMediaNames(k+' Podcasts',parts.map(f=>({...f,value:f.key==="Season"?(lib.Season||f.preset):lib[f.key],limit:f.key==="Season"?128:200})),
  values=>api('naming',{Settings:{...draft,[k]:{...lib,...values}},Kind:k}),
  values=>{for(const [name,value] of Object.entries(values))setValue(k+'.'+name,value)})
}
async function podcastImport(b){
 if(dirty)return notify('Save or discard changes before importing.')
 const Kind=b.dataset.import,Directory=prefs[Kind].Root
 const host=importPanel(Kind+' podcasts',Directory)
 try{
  const {Files,Token,Skipped}=await api('reviewRoot',{Kind,Directory})
  if(!host.isConnected)return
  const skipped=Skipped?' '+Skipped+' podcasts could not be scanned.':''
  if(!Files?.length){host.textContent='No matching files. Add the podcast feed first and check episode filenames.'+skipped;return}
  host.innerHTML='<p>Match files to subscribed episodes. Files stay in place.'+esc(skipped)+'</p><button class="primary">Import '+Files.length+' files</button><ul>'+Files.map(f=>'<li>'+esc(f)+'</li>').join('')+'</ul>'
  const apply=host.querySelector('button')
  apply.onclick=async()=>{
   apply.disabled=true
   try{
    const count=await api('importRoot',{Kind,Directory,Query:Token})
    host.textContent=count+' files matched'
    await load()
   }catch(e){host.textContent=e.message}
  }
 }catch(e){host.textContent=e.message}
}
function queuePreview(){
 clearTimeout(previewTimer)
 const n=++previewID
 if(section!=='Media Management')return
 previewTimer=setTimeout(()=>kinds.forEach(async Kind=>{
 const target=$('sample'+Kind)
 if(!target)return
 try{
 const result=await api('naming',{Settings:draft,Kind})
 if(n===previewID){target.textContent=result;target.classList.remove('danger')}
 }catch(e){if(n===previewID){target.textContent=e.message;target.classList.add('danger')}}
 }),180)
}
function settingsContent(){
 const group=(title,body)=>'<section class="panel"><h2>'+esc(title)+'</h2>'+body+'</section>'
 const options=id=>Array.from($(id).options,o=>[o.value,o.textContent])
 const sample=k=>'<div class="sample"><small>Example path</small><code id="sample'+k+'"></code></div>'
 const both=fn=>kinds.map(k=>group(k+' Podcasts',fn(k))).join('')
 switch(section){
 case 'Media Management':return '<p>Choose one root per media type. Changing a root clears that library and its queue. Files stay in place. Add subscriptions again, then use Import to match files by filename.</p>'+both(k=>`<div class="mediaRoot"><label for="pref-${k}.Root">Root folder</label><div class="rootLine"><input id="pref-${k}.Root" data-key="${k}.Root" value="${esc(draft[k].Root)}" required pattern="/.*"><button data-browse="${k}.Root">Browse…</button><button data-import="${k}">Import</button></div><div class="spread"><b>File naming</b><button type="button" data-names="${k}">Edit naming</button></div>${sample(k)}</div>`)
 +group('Permissions','<div class="mediaAccess">'+field('SetPermissions','Set permissions')+field('FolderMode','Folder chmod')+field('FileMode','File chmod')+field('MediaUser','Owner (user or UID)')+field('MediaGroup','Group (name or GID)')+'<code id="modePreview"></code><p>Applies to new downloads and new media folders. Leave file mode blank to derive it from folders. Blank ownership fields keep existing values. DSM must allow the change.</p></div>')
 case 'Downloads':return group('Queue',field('Pause','Pause new downloads','Active transfers will finish.')+
 field('YouTubeDelay','Wait between YouTube videos (seconds)','0–3600 seconds. A delay runs one YouTube transfer at a time across audio and video. Set 0 to use normal transfer limits.')+
 field('Retries','Automatic retries','0–8 attempts, starting at 30 seconds with exponential backoff.')+
 '<details data-advanced><summary>Transfer limits and schedule</summary>'+field('PerHost','Transfers per provider or host','0 uses library limits only.')+
 field('LimitKB','KiB/s per transfer','0 for unlimited.')+
 field('PeakRate','Scheduled KiB/s per new transfer','0 disables. The lower limit wins.')+
 field('PeakStart','Start hour (0–23)','Server time.')+field('PeakEnd','End hour (0–23)','Exclusive. Equal hours disable the schedule.')+
 field('ReserveMB','Minimum free space in MiB','0 disables the reserve.')+
 field('StartHour','Start hour','Server time, 0–23. Matching hours allow downloads all day.')+
 field('EndHour','Stop starting downloads','Server time, 0–23.')+
 field('Staging','Separate temporary files','Use .podarr-staging on the destination share.')+'</details>'+
 field('Sidecars','Write JSON metadata','Save episode details and chapter or transcript links beside new files.'))+both(k=>field(k+'.Parallel','Parallel downloads','Maximum active transfers in this library.',[1,2,3,4,5,6].map(n=>[n,n]))+field(k+'.Monitor','Monitor by default','Select Future when adding a show. Turn off to default to manual downloads.')+field(k+'.Keep','Retention for new shows','Limited retention removes older managed downloads. Existing subscriptions keep their rules.',[0,5,10,25,50].map(n=>[n,n?'Keep latest '+n:'Keep all'])))
 case 'Quality':return group('New downloads',kinds.map(kind=>field(kind+'Profile','Default '+kind.toLowerCase()+' quality',kind==='Video'?'YouTube and Vimeo use the resolution limit. RSS feeds provide the original video.':'Original keeps the source audio. Choose a format to convert new downloads.',draft.Profiles.filter(p=>p.Kind===kind).map(p=>[p.Name,p.Name]))).join('')+'<button type="button" data-pref-page="Remote Transcoding">Video conversion rules</button>')+
 group('Profiles','<div class="arrServers" id="qualityCards"></div>')
 case 'Services':return '<div class="arrServers" id="sourceCards"><button type="button" class="arrAdd" id="addService"><strong>＋</strong>Add service</button></div><p>Enabled services participate in All directories searches. Direct searches and pasted links remain available.</p>'+group('Discovery defaults',field('Country','Apple Podcasts region','Used for searches and charts.',options('country'))+field('Language','Feed language','Prefer matching directory results and keep shows with unknown language.',options('language')))
 case 'Automation':return group('Database',field('DailyBackup','Daily backup','Save one database snapshot per day while running. ')+field('BackupKeep','Daily backups to keep','0 keeps all. Only scheduled snapshots are rotated.'))+group('Automatic cleanup', '<p>These settings delete managed downloads across both libraries. Zero disables a limit. The newest files take priority.</p>'+field('ExpireDays','Days since download','Remove downloads older than this many days.')+field('ShowLimitMB','MiB per podcast','Files larger than the limit can be removed immediately.')+field('RemovePlayed','Remove played episodes','Includes episodes marked played manually.')+field('PlayedDays','Days to keep after playback','Requires Remove played episodes. Zero allows immediate cleanup. Other limits still apply.'))+group('Connections','<p>Configure Plex, Jellyfin, Discord, Telegram, ntfy and webhooks in connect.json in the data folder. For Plex, set Plex to the server URL, PlexSection to the library number as a string and PlexToken to the server token. For separate libraries use PlexAudioSection and PlexVideoSection with the base URL. A full refresh URL targets one section. Credentials stay on the server. Check History for failures.</p>')
 case 'Metadata':return group('Library display',field('EmbedArt','Embed cover artwork','Add show artwork to MP3 and M4A episodes. PodArr writes text tags independently of this setting.')+field('HideArt','Hide cover artwork')+field('HideDuration','Hide episode duration'))+
 group('Audio metadata','<p>Repair artist, album artist, album and episode titles in managed MP3 and M4A downloads. PodArr uses the show name as artist and groups albums by year. The audio is copied without re-encoding.</p><button type="button" id="repairAudio">Repair audio tags</button><p role="status" id="tagReport"></p>')
 case 'General':return group('Server',field('Name','Instance name','Shown in the header and browser tab.')+field('Minutes','Refresh interval','Minutes between automatic feed checks, from 5 to 1440.'))
 case 'Remote Transcoding':return ''
 case 'Connections':return '<h3>Connections</h3><div class="arrServers"><button type="button" class="arrAdd" data-add-link><strong>＋</strong>Add connection</button></div><button data-tool="connections">Test saved connections</button>'+group('Notifications','<p>Configure Discord, Telegram, or ntfy in connect.json.</p>')
 case 'Security':return webAccessPanel(group)+group('Access & API','<div class="connectionState" id="linkState"></div>'+desk.apiCopy()+control('token','Create or replace API key')+control('disable','Revoke API key'))
 case 'Appearance':return group('This browser',desk.densityControl())+group('Interface',field('Home','Start page','', ['Home','Library','Audio','Video','Queue','Downloads','Wanted','Calendar','Listen'].map(x=>[x,kinds.includes(x)?x+' Podcasts':x]))+field('Compact','Compact episode rows'))
 }
}
function updateConnectionStatus(){
 const state=$('linkState')
 if(state)api('linkState').then(x=>{state.innerHTML=['Plex','Jellyfin','API'].map(k=>`<span data-ok="${x[k]}">● ${k} · ${x[k]?'Configured':'Not configured'}</span>`).join('')+['Plex','Plex audio','Plex video','Jellyfin','Discord','Webhook','ntfy','Telegram'].map(desk.stamp).join('')}).catch(()=>state.textContent='Connection status unavailable')
}
function settingsPage(){
 markPreference(section)
 const cards=()=>podGroups.map(([title,items])=>`<section class="settingCluster"><h3>${title}</h3>`+items.map(([name,desc,path])=>`<button data-pref-page="${name}"><b><svg aria-hidden="true" viewBox="0 0 24 24"><path d="${path}"/></svg>${name}</b><small>${desc}</small></button>`).join('')+'</section>').join('')
 $('main').innerHTML=`<div class="bar"><h2>Settings${section?' · '+section:''}</h2><input id="findSetting" type="search" aria-label="Search settings" placeholder="Search settings"><div class="actions">${section?'<button id="allPrefs">All settings</button>':''}<button type="button" data-guide>Setup guide</button><button type="button" id="toggleAdvanced">${pref('Advanced')==='yes'?'Hide':'Show'} advanced</button><small id="saveStatus"  role="status">${dirty?'Unsaved changes':''}</small><button id="discard" ${(section&&!['Connections','Remote Transcoding'].includes(section))||dirty?'':'hidden'}>Discard</button><button class="primary" id="savePrefs" ${dirty?'':'disabled'} ${(section&&!['Connections','Remote Transcoding'].includes(section))||dirty?'':'hidden'}>Save changes</button></div></div><div id="settingHits"></div><div id="controls" class="${section?'body workspace':'settingsList'}">${section?settingsContent():cards()}</div>`
 function openSection(name){section=name;settingsPage();$('main').scrollTop=0}
 if($('allPrefs'))$('allPrefs').onclick=()=>openSection('')
 $('controls').querySelectorAll('[data-pref-page]').forEach(b=>b.onclick=()=>openPreference(b.dataset.prefPage))
 updateConnectionStatus()
 if(section==='Remote Transcoding')arrUI.conversions($('controls'),true)
 if(section==='Connections')podConnections($('controls'))
 if(section==='Services')podServices()
 if(section==='Media Management'){
 const access=$('controls').querySelector('.mediaAccess')
 const preview=()=>{
 const [on,folder,file,user,group]=access.querySelectorAll('input')
 for(const field of [folder,file,user,group])field.disabled=!on.checked
 $('modePreview').textContent=/^7[0-7]{2}$/.test(folder.value)&&(!file.value||/^[67][0-7]{2}$/.test(file.value))?'Folder  '+folder.value+'    File  '+(file.value||(parseInt(folder.value,8)&0o666).toString(8)):'Use three octal digits starting with 7 for folders and 6 or 7 for files.'
 }
 access.addEventListener('input',preview);preview()
 }
 const settingsHost=$('controls')
 const repair=$('repairAudio'),report=$('tagReport')
 if(repair){
  async function tags(start=false){
   if(!repair.isConnected)return
   repair.disabled=true
   try{
    const x=await api(start?'repairAudioTags':'audioTags')
    report.textContent=x.Running||x.Total||start?
     [x.Running?'Checking files':'Finished',x.Checked+' / '+x.Total+' checked',x.Updated+' updated',x.Skipped+' already tagged',x.Failed+' failed',x.LastError,!x.Running&&x.Updated?'Scan your Plex audio library and refresh its metadata.':''].filter(Boolean).join(' · '):''
    if(x.Running)setTimeout(()=>tags(),2000)
    else repair.disabled=false
   }catch(e){repair.disabled=false;report.textContent=e.message}
  }
  repair.onclick=async()=>{
   if(await arrConfirm('Repair audio tags?','This rewrites tags on managed MP3 and M4A files across all podcasts, including custom tags that differ from PodArr. Back up your files first.'))tags(true)
  }
  tags()
 }
 const advanced=$('toggleAdvanced')
 function toggleAdvanced(on){
  advanced.textContent=(on?'Hide':'Show')+' advanced'
  settingsHost.querySelectorAll('details[data-advanced]').forEach(x=>x.open=on)
 }
 advanced.hidden=!!section&&!settingsHost.querySelector('[data-advanced]')
 advanced.onclick=()=>{const on=pref('Advanced')!=='yes';remember('Advanced',on?'yes':'no');toggleAdvanced(on)}
 toggleAdvanced(pref('Advanced')==='yes')
 if(section)api('defaults').then(d=>desk.defaultsFor(settingsHost,d)).catch(()=>{})
 $('findSetting').oninput=e=>{
 const query=e.target.value.toLowerCase().trim(),box=$('settingHits')
 box.replaceChildren();if(!section)$('controls').hidden=!!query
 if(!query)return
 for(const [title,items] of podGroups)for(const [name,desc] of items){
  if(!(title+' '+name+' '+desc).toLowerCase().includes(query))continue
  const btn=document.createElement('button')
  btn.textContent=title+' · '+name;btn.onclick=()=>openPreference(name);box.append(btn)
 }
 const prev=section
 for(const name of sections){
 section=name
 const tpl=document.createElement('template');tpl.innerHTML=settingsContent()
 for(const label of tpl.content.querySelectorAll('label[for]')){
 if(!(name+' '+label.parentElement.textContent).toLowerCase().includes(query))continue
 const btn=document.createElement('button');btn.textContent=name+' · '+label.textContent
 desk.highlight(btn,query)
 btn.onclick=()=>{section=name;settingsPage();const field=$(label.htmlFor);if(field?.closest('details'))field.closest('details').open=true;field?.focus()}
 box.append(btn)
 }
 }
 section=prev
 if(!box.children.length)box.textContent='No matching settings'
 }
 if(section==='Quality')qualityCards()
 $('controls').oninput=e=>{
 const b=e.target,key=b.dataset.key
 if(!key)return
 const old=valueOfSetting(key)
 setValue(key,typeof old==='boolean'?b.checked:b.type==='number'||typeof old==='number'?Number(b.value):b.value)
 if(section==='Quality')qualityCards()
 }

 for(const b of settingsHost.querySelectorAll('[data-names]'))b.onclick=()=>podcastNames(b.dataset.names)
 for(const b of settingsHost.querySelectorAll('[data-import]'))b.onclick=()=>podcastImport(b)
 $('main').querySelectorAll('[data-browse]').forEach(b=>b.onclick=()=>browseFolders(b.dataset.browse,''))
 $('discard').onclick=()=>{draft=structuredClone(prefs);dirty=false;settingsPage()}
 $('savePrefs').onclick=async()=>{
 const invalid=$('main').querySelector('[data-key]:invalid')
 if(invalid){toggleAdvanced(true);invalid.reportValidity();return}
 if(!dirty)return
 const affected=['Audio','Video'].filter(k=>draft[k].Root.trim().replace(/\/+$/,'')!==prefs[k].Root.trim().replace(/\/+$/,''))
 if(affected.length&&!window.confirm('Change root folders for '+affected.join(' and ')+' Podcasts? This removes all subscriptions and queued downloads for these types. Files stay in place. Add podcasts again and use Import to match existing files.'))return
 if((draft.RemovePlayed&&draft.PlayedDays<prefs.PlayedDays||['RemovePlayed','ShowLimitMB','ExpireDays','BackupKeep'].some(k=>draft[k]&&draft[k]!==prefs[k]))&&!await confirmCleanup('Review automatic cleanup','Enable cleanup',{Settings:draft,Customize:true},'Cleanup runs after downloads and during scheduled checks. Older scheduled backups beyond the backup limit will also be removed.'))return
 $('main').inert=true
 try{
 prefs=await api('saveSettings',{Settings:draft})
 if(affected.length){++seq;library=library.filter(c=>!affected.includes(c.Kind));selected=''}
 draft=structuredClone(prefs);dirty=false;applyPrefs()
 if(view==='Settings'){settingsPage();$('saveStatus').textContent='Saved'}
 }catch(e){notify(e.message)}
 finally{$('main').inert=false}
 }
 queuePreview()
}
async function browseFolders(key,path,field){
 const dialog=$('folders')
 try{
 const r=await fetch('/folders?path='+encodeURIComponent(path))
 if(!r.ok)throw Error(await r.text())
 const data=await r.json()
 dialog.innerHTML='<h2>Select '+key.split('.')[0].toLowerCase()+' folder</h2><p class="muted">'+esc(path||'Available media folders')+'</p><div id="folderList"></div><div class="actions"><button id="dismiss">Cancel</button><button id="use" class="primary" '+(path?'':'disabled')+'>Use this folder</button></div>'
 const add=(name,dir)=>{const b=document.createElement('button');b.textContent=name;b.onclick=()=>browseFolders(key,dir,field);$('folderList').append(b)}
 if(path)add('‹ Parent folder',data.Parent)
 for(const dir of data.Folders)add(path?'▸ '+dir.split('/').pop():dir,dir)
 $('dismiss').onclick=()=>dialog.close()
 if(!data.Folders.length)$('folderList').append(path?'No visible subfolders.':'No accessible locations. Check shared folder permissions.')
 $('use').onclick=()=>{
  if(field){
   field.value=path
   field.dispatchEvent(new Event('input',{bubbles:true}))
  }else{setValue(key,path);$('pref-'+key).value=path}
  dialog.close()
 }
 if(!dialog.open)dialog.showModal()
 }catch(e){notify(e.message);if(dialog.open)dialog.close()}
}
window.addEventListener('beforeunload',e=>{if(view==='Settings'&&dirty){e.preventDefault();e.returnValue=''}})

async function editServer(name){
 const state=await api('linkState')
 if(section!=='Connections'||view!=='Settings')return
 const plex=name==='Plex',address=state[name+'URL']||'',saved=state[name]||address
 const dialog=document.createElement('dialog')
 dialog.className='side'
 dialog.setAttribute('aria-label',name)
 dialog.innerHTML=`<form class="arrServerForm">
 <div class="spread"><h2>${name}</h2><button type="button" aria-label="Close">×</button></div>
 <div class="drawerBody">
 ${plex?`<button type="button" class="primary" data-login>${saved?'Reconnect':'Sign in'} with Plex</button>
 <label>Server<select required name="Address"><option value="${esc(address)}">${esc(address||'Sign in to discover servers')}</option></select></label>
 <p>Automatic matches audio and video separately by folder, then by a unique Audio Podcasts or Video Podcasts title. Choose a library below to override either match.</p>
 ${['Section','Audio','Video'].map((key,i)=>`<label>${['Default','Audio','Video'][i]} library<select name="${key}"><option value="">${i?'Use default':'Automatic · Match podcast folders'}</option>${state[key]?`<option selected value="${esc(state[key])}">Saved library ${esc(state[key])}</option>`:''}</select></label>`).join('')}`:
 `<label>Server URL<input type="url" required name="Address" value="${esc(address)}" placeholder="http://server:8096"></label>
 <label>API key<input type="password" name="Token" autocomplete="off" ${state[name]?'placeholder="Saved · leave blank to keep"':'required'}></label>`}
 <p>Test checks access without triggering a scan. Saving enables automatic refresh after downloads.</p>
 <p role="status" aria-live="polite"></p></div>
 <div class="spread">${saved?'<button type="button" class="danger" data-remove>Disconnect</button>':''}<button type="button" data-test>Test</button><button class="primary">Save</button></div></form>`
 document.body.append(dialog)
 const form=dialog.querySelector('form'),result=form.querySelector('[role=status]')
 dialog.onclose=()=>dialog.remove()
 form.querySelector('[aria-label=Close]').onclick=()=>dialog.close()
 let session=''
 playbackPanel(form,name,saved)
 if(plex)arrUI.plexLogin(form,dialog,result,true,address,id=>session=id)
 async function submit(Operation){
  if(Operation==='remove'){
   if(!await sidePanel('Disconnect '+name+'?','Remove the saved credentials and stop automatic library refreshes. Your files will stay in place.',['Disconnect']))return
  }else if(!form.reportValidity())return
  if(form.querySelector('select[name]:disabled'))return
  const requests=Operation==="save"&&plex?await confirmPlayback(form):[]
  if(!requests)return
  const Server={Name:name,Operation,Session:session,...(Operation==='remove'?{}:Object.fromEntries(new FormData(form)))}
  const actions=form.querySelectorAll('button:not([aria-label])')
  actions.forEach(b=>b.disabled=true)
  result.textContent=Operation==='test'?'Testing connection…':'Saving…'
  try{
   const response=await api('mediaServer',{Server})
   if(Operation==='test'){
    result.textContent=Object.entries(response).map(([k,v])=>k+' · '+v).join(' / ')
    return
   }
   const warning=await applyPlayback(requests,true)
   dialog.close()
   settingsPage()
   if(warning){notify(warning,'error');return}
   notify(name+(Operation==='remove'?' disconnected':' saved'))
  }catch(err){result.textContent=err.message}
  finally{actions.forEach(b=>b.disabled=false)}
 }
 form.onsubmit=e=>{e.preventDefault();submit('save')}
 form.querySelector('[data-test]').onclick=()=>submit('test')
 const remove=form.querySelector('[data-remove]')
 if(remove)remove.onclick=()=>submit('remove')
 dialog.showModal()
}

function webAccessPanel(group){
 const mode=document.documentElement.dataset.accessMode
 return group('Web interface',mode==='disabled'?'<p>Sign-in is disabled. Configure credentials in the package or container to enable it.</p>':'<label><input id="requireLogin" type="checkbox" '+(mode==='protected'?'checked':'')+'> Require sign-in</label><p>When off, anyone who can reach PodArr has full administrator access, including settings and the API key. Use only on a trusted network.</p><button type="button" class="primary" id="saveAccess">Save access</button>')
}
document.addEventListener('click',async e=>{
 if(e.target.id!=='saveAccess')return
 const Open=!$('requireLogin').checked
 if(Open&&!await arrConfirm('Disable sign-in','Allow everyone who can reach PodArr to manage files, settings and API keys?'))return
 try{
 const r=await fetch('/web-access',{method:'POST',headers:{'X-PodArr':'1','Content-Type':'application/json'},body:JSON.stringify({Open})})
 if(!r.ok)throw Error(await r.text())
 location.reload()
 }catch(err){notify(err.message,'error')}
})

async function podConnections(host){
 const names=['Plex','Jellyfin']
 const edit=k=>editServer(k).catch(err=>notify(err.message,'error'))
 try{
 const state=await api('linkState')
 if(!host.isConnected)return
 for(const name of names.filter(k=>state[k])){
 const b=document.createElement('button')
 b.type='button'
 b.dataset.server=name
 b.innerHTML='<b>'+name+'</b><span>● Configured</span>'
 b.onclick=()=>edit(name)
 host.querySelector('[data-add-link]').before(b)
 }
 function webhook(id=''){
  const d=settingsDrawer(id?'Edit custom webhook':'Add custom webhook',`<form class="arrServerForm">
   <label>Webhook URL<input type="password" autocomplete="new-password" required placeholder="https://example.com/hook"></label>
   <p>Downloads and failures are sent as JSON. Enter a new URL to replace a saved destination.</p>
   <p role="status"></p><div class="actions">${id?'<button type="button" data-delete>Remove</button>':''}<button class="primary">Save</button></div></form>`)
  async function submit(Operation){
   const form=d.querySelector('form')
   if(form.dataset.busy)return
   form.dataset.busy='1'
   try{
    await api('mediaServer',{Server:{Name:'Webhook',Operation,HookID:id,Address:form.querySelector('input').value}})
    d.close()
    host.querySelectorAll('[data-server]').forEach(b=>b.remove())
    await podConnections(host)
   }catch(e){form.querySelector('p[role]').textContent=e.message;delete form.dataset.busy}
  }
  d.querySelector('form').onsubmit=e=>{e.preventDefault();submit('save')}
  if(id)d.querySelector('[data-delete]').onclick=async()=>{if(await arrConfirm('Remove webhook','Remove this notification destination?'))submit('remove')}
 }
 for(const [id,label] of Object.entries(state.Webhooks||{})){
  const b=document.createElement('button')
  b.type='button'
  b.dataset.server=id
  b.textContent='Custom webhook · '+label
  b.onclick=()=>webhook(id)
  host.querySelector('[data-add-link]').before(b)
 }
 connectionPicker(host,[...names.filter(k=>!state[k]).map(k=>[k,()=>edit(k)]),['Custom webhook',()=>webhook()]])
 }catch(err){notify(err.message,'error');connectionPicker(host,[])}
}
function podServices(){
 const choices=[]
 for(const [key,name] of [['NoApple','Apple Podcasts'],['NoSR','Sveriges Radio'],['NoGPodder','gPodder'],['NoIndex','Podcast Index'],['NoYouTube','YouTube']]){
 const added=draft.AddedServices?.[key]??!draft[key]
 function edit(){
 const provider=key==='NoApple'?'Apple':key==='NoYouTube'?'YouTube':''
 const timing=(suffix,label,initial,max)=>{const field=provider+suffix;return '<label>'+label+'<input type="number" required min="0" max="'+max+'" step="1" data-timing="'+field+'" value="'+(draft[field]??initial)+'"></label>'}
 const d=settingsDrawer((added?'Edit':'Add')+' service · '+name,
 '<label>Include in All directories<input type="checkbox" '+(!added||!draft[key]?'checked':'')+'></label>'+
 (provider?timing('Cache',provider==='Apple'?'Search, charts and show cache (minutes)':'Search cache (minutes)',provider==='Apple'?30:15,1440)+timing('LookupGap','Minimum time between lookups (seconds)',provider==='Apple'?3:2,10)+'<small>Cache for 0–1440 minutes and wait 0–10 seconds. Set either to 0 to turn it off. Cached results appear immediately.</small>':'')+
 (key==='NoIndex'?'<p>Podcast Index needs API credentials on the server.</p>':'')+
 '<div class="actions">'+(added?'<button data-remove>Remove service</button>':'')+'<button class="primary" data-apply>Apply</button></div><p>Save changes in Settings to keep these edits.</p>')
 if(provider==='YouTube')arrUI.youtubeAccess(d,true)
 function apply(include){
 if(include){
 const inputs=[...d.querySelectorAll('[data-timing]')]
 if(inputs.some(input=>!input.reportValidity()))return
 for(const input of inputs)setValue(input.dataset.timing,input.valueAsNumber)
 }
 setValue('AddedServices',{...draft.AddedServices,[key]:include})
 setValue(key,!include||!d.querySelector('input[type="checkbox"]').checked)
 d.close();settingsPage()
 }
 d.querySelector('[data-apply]').onclick=()=>apply(true)
 if(added)d.querySelector('[data-remove]').onclick=()=>apply(false)
 }
 if(!added)choices.push([name,edit])
 if(!added)continue
 const b=document.createElement('button')
 b.type='button'
 b.innerHTML='<b>'+name+'</b><span>'+(draft[key]?'○ Disabled':'● Enabled')+'</span>'
 b.onclick=edit
 $('addService').before(b)
 }
 $('addService').hidden=!choices.length
 $('addService').onclick=()=>settingsPicker('Add service',choices)
}

function qualityCards(){
 const grid=$('qualityCards')
 grid.replaceChildren()
 const card=(index,heading,detail)=>{
  const button=document.createElement('button')
  button.type='button'
  button.onclick=()=>editPodcastProfile(index)
  const title=document.createElement('b')
  title.textContent=heading
  button.append(title)
  if(detail){
   const small=document.createElement('small')
   small.textContent=detail
   button.append(small)
   const profile=draft.Profiles[index]
   if(profile.Name===draft[profile.Kind+'Profile']){
    const tag=document.createElement('span')
    tag.textContent='Default'
    button.append(tag)
   }
  }else button.className='arrAdd'
  grid.append(button)
 }
 draft.Profiles.forEach((p,i)=>card(i,p.Name,p.Kind==='Audio'?
  (p.Convert?'Audio · '+p.Convert.toUpperCase()+' · '+(p.Bitrate||160)+' kbps':'Audio · Original'):
  'Video · '+(p.Height?'Up to '+p.Height+'p':'Best available')))
 card(draft.Profiles.length,'＋ Add profile')
}

function editPodcastProfile(index){
 const current=draft.Profiles[index]
 const d=document.createElement('dialog')
 d.className='arrDrawer podcastProfile'
 d.setAttribute('aria-label','Quality profile')
 d.innerHTML=`<div class="profileHeading"><h2>Quality profile</h2><button type="button" aria-label="Close">×</button></div>
 <form><section>
 <label>Name<input name="Name" maxlength="80" required></label>
 <label>Output<select name="Kind"><option value="Video">Video podcast</option><option value="Audio">Audio podcast</option></select></label>
 <label data-video>Maximum resolution<select name="Height"></select></label>
 <label data-audio>Audio format<select name="Convert"><option value="">Original</option><option value="mp3">MP3</option><option value="m4a">M4A</option><option value="aac">AAC</option></select></label>
 <label data-rate>Bitrate<select name="Bitrate"></select></label>
 <p role="alert"></p></section>
 <footer><button type="button">Cancel</button><button type="submit" class="primary">Apply</button></footer></form>`
 const form=d.querySelector('form'),f=form.elements
 for(const [height,label] of arrUI.resolutions())f.Height.add(new Option(label,height))
 for(const rate of [0,64,96,128,160,192,256,320])f.Bitrate.add(new Option(rate?rate+' kbps':'Default (160 kbps)',rate))
 if(current)for(const key of ['Name','Kind','Height','Convert','Bitrate'])f[key].value=current[key]??(key==='Convert'?'':0)
 // A default must keep its media type until another profile takes its place.
 if(current&&draft[current.Kind+'Profile']===current.Name)f.Kind.disabled=true
 function update(){
  const audio=f.Kind.value==='Audio'
  d.querySelector('[data-video]').hidden=audio
  d.querySelector('[data-audio]').hidden=!audio
  d.querySelector('[data-rate]').hidden=!audio||!f.Convert.value
 }
 form.onchange=update
 update()
 form.onsubmit=e=>{
  e.preventDefault()
  const Name=f.Name.value.trim(),Kind=f.Kind.value
  if(!Name||draft.Profiles.some((p,i)=>i!==index&&p.Name.toLowerCase()===Name.toLowerCase())){
   form.querySelector('[role=alert]').textContent='Enter a unique profile name.'
   f.Name.focus()
   return
  }
  const audio=Kind==='Audio'
  const next={ID:current?.ID||'',Name,Kind,Convert:audio?f.Convert.value:'',Bitrate:audio?Number(f.Bitrate.value):0,Height:audio?0:Number(f.Height.value)}
  if(current&&draft[current.Kind+'Profile']===current.Name)draft[current.Kind+'Profile']=Name
  draft.Profiles[index]=next
  setValue('Profiles',draft.Profiles)
  d.close()
  settingsPage()
 }
 for(const button of d.querySelectorAll('button[type=button]'))button.onclick=()=>d.close()
 d.onclose=()=>d.remove()
 document.body.append(d)
 d.showModal()
 f.Name.focus()
}
