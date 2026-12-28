api('settings').then(s=>{prefs=s;applyPrefs();view=prefs.Home;load().then(async()=>{
 if($('finder').hidden)restorePage()
 if(!await api('firstVisit')||view!==prefs.Home)return
 desk.hub.guide()
 }).catch(e=>notify(e.message,'error'))}).catch(e=>notify(e.message,'error'))
setInterval(()=>{if(!document.hidden&&!dragging&&library.some(c=>c.InitialScan&&c.InitialScan!=='failed'))load(true);else if(!document.hidden&&!dragging&&library.some(c=>c.Episodes.some(active)))load('transfer')},2000)
document.addEventListener('visibilitychange',()=>{if(!document.hidden)load()})
setInterval(()=>{if(!document.hidden&&!dragging&&!$('add').open)load(true)},60000)
