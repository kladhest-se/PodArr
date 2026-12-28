<?php
declare(strict_types=1);
$pod = true;
$name = $pod ? 'PodArr' : 'PlayArr';
$other = $pod ? 'PlayArr' : 'PodArr';
$slug = strtolower($name);
$repo = "https://github.com/kladhest-se/$slug";
$host = "https://$slug.kladhest.se";
$port = $pod ? 8787 : 8786;
$uid = $pod ? 1000 : 10001;
$folder = $pod ? 'data' : 'config';
$desc = $pod ? 'Save audio and video podcasts to your own local library. Listen in PodArr or let Plex and Jellyfin find new episodes after each download.' : 'Build a local library of TV shows, movies and creator videos on your server. PlayArr can refresh Plex and Jellyfin as new files arrive.';
$features = $pod ? [
 ['Find a show','Search podcast directories, paste an RSS link or bring your subscriptions over with OPML.'],
 ['Choose what to keep','Save future episodes, select seasons or keep just the latest few. Set a download schedule that fits your day.'],
 ['Pick up where you left off','Resume in your browser, adjust playback speed and set a sleep timer. Your episodes stay in the folders you choose.']
] : [
 ['Find a title','Browse daily picks, search across services or paste a link to a programme, movie or creator.'],
 ['Follow new releases','Start with future episodes or choose a season to download. Set a resolution limit for smaller files.'],
 ['Organize your library','Use season folders, episode numbers and series IDs. Preview filename changes before applying them.']
];
$sources = $pod ? [
 'RSS'=>'Subscribe with a direct audio or video feed URL.',
 'Apple Podcasts'=>'Search shows and browse charts by country and category.',
 'Sveriges Radio'=>'Find shows in the Swedish radio catalogue.',
 'gPodder'=>'Search the public podcast directory.',
 'Podcast Index'=>'Search with your own API credentials.',
 'YouTube'=>'Find playlists or paste a video link.',
 'Vimeo'=>'Add a supported video by link.',
 'Featured feeds'=>'Explore selected podcasts from TWiT, Yle and NASA JPL.'
] : [
 'YouTube'=>'Search for channels and videos, including Shorts and past streams.',
 'SVT Play'=>'Find TV shows and movies by title or programme link.',
 'TV4 Play'=>'Search shows and movies or paste an episode link. Some programmes require an account.',
 'NRK TV'=>'Search Norwegian titles or paste a series, season or programme link. Some episodes are streaming only.',
 'DRTV'=>'Paste a series, season or episode link.',
 'Yle Areena'=>'Paste an individual video link.',
 'Twitch'=>'Add channels, past broadcasts, clips and collections by link.',
 'Vimeo'=>'Experimental support for public videos, profiles and channels.'
];
header('Content-Type: text/html; charset=UTF-8');
?>
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title><?= $name ?> · Self-hosted <?= $pod?'audio and video podcasts':'TV, movies and creators' ?></title>
<meta name="description" content="<?= $desc ?>">
<link rel="canonical" href="<?= $host ?>/">
<meta property="og:title" content="<?= $name ?>">
<meta property="og:description" content="<?= $desc ?>">
<meta property="og:image" content="<?= $host ?>/discover.png">
<link rel="icon" href="icon.svg" type="image/svg+xml">
<link rel="stylesheet" href="site.css">
</head>
<body class="<?= $slug ?>">
<a class="skip" href="#main">Skip to content</a>
<header><nav class="wrap" aria-label="Main"><a class="brand" href="./"><img src="icon.svg" width="38" height="38" alt=""><?= $name ?></a>
<a class="tourLink" href="#tour">Tour</a><a href="#library">Library</a><a href="#sources">Sources</a><a href="#setup">Install</a>
<a class="git" href="<?= $repo ?>">GitHub ↗</a></nav></header>
<main id="main">
<section class="hero"><div class="wrap">
<p class="eyebrow"><?= $pod?'Audio &amp; video podcasts':'TV, movies &amp; creators' ?></p>
<h1><?= $pod?'Your podcasts.<br><em>Your library.</em>':'Your shows.<br><em>Your library.</em>' ?></h1>
<p class="intro"><?= $desc ?></p>
<div class="links"><a class="btn" href="#setup">Get <?= $name ?> <span>↓</span></a><a href="#library">Plex &amp; Jellyfin →</a></div>
</div></section>
<div class="wrap steps"><?php foreach($features as $i=>[$title,$text]): ?>
<article><span>0<?= $i+1 ?></span><h2><?= $title ?></h2><p><?= $text ?></p></article>
<?php endforeach ?></div>
<section id="library" class="wrap library">
<div class="libraryIntro"><div><p class="eyebrow">Your local library</p><h2>Files on your server.<br>Playback on your terms.</h2></div>
<p>Choose where <?= $name ?> saves <?= $pod?'each podcast':'your shows and movies' ?> in <strong>Settings → Root Folders</strong>. Play directly in <?= $name ?>, or give Plex or Jellyfin read access to those same folders. A refresh asks the server to scan the files in place. No second copy is needed.</p></div>
<div class="servers">
<article><h3><span class="plex" aria-hidden="true">❯</span>Plex</h3>
<p><?= $pod?'Refresh a single library or route audio and video podcasts to separate Plex sections.':'Refresh the affected Plex folder after a download, upgrade or rename. Choose which events trigger a scan.' ?></p>
<details><summary>Connect Plex</summary><ol>
<li>In <?= $name ?>, open <strong>Settings → Connect → Plex<?= $pod?'':' Media Server' ?></strong>.</li>
<li><?= $pod?'Enter the server URL and Plex token. Set a default library section ID or provide separate audio and video section IDs.':'Sign in with Plex and select your server. Leave the section ID blank to match folders automatically, or enter a specific library section ID.' ?></li>
<li><?= $pod?'':'Choose the scan triggers. ' ?>Select Test to check access, then Save.</li></ol></details></article>
<article><h3><span class="jelly" aria-hidden="true">△</span>Jellyfin</h3>
<p>Ask Jellyfin to scan its libraries after a successful download. <?= $pod?'Find new episodes alongside your other local media.':'Watch from the Jellyfin client you already use.' ?></p>
<details><summary>Connect Jellyfin</summary><ol>
<li>Create an API key in the Jellyfin dashboard.</li>
<li>In <?= $name ?>, open <strong>Settings → Connect → Jellyfin</strong>. Enter your server URL and the API key in separate fields.</li>
<li><?= $pod?'':'Enable the download completed trigger. ' ?>Select Test, then Save.</li></ol></details></article>
</div>
<p class="muted">Using Docker? Mount the same media storage in both containers. Enter a server address reachable from <?= $name ?>. Keep tokens and API keys private.</p>
</section>
<section id="tour"  class="wrap split">
<div><p class="eyebrow">Inside <?= $name ?></p><h2>Take a look.</h2>
<p><?= $pod?'Browse podcast charts, then choose the original audio or convert it for your player.':'Browse across services, then choose the best available stream or set a resolution limit.' ?></p>
<p class="muted">Preview with sample titles. Select an image for a closer look.</p></div>
<div class="shots">
<input checked type="radio" id="browse" name="screen"><label for="browse">Discover</label>
<input type="radio" id="quality" name="screen"><label for="quality">Quality</label>
<input type="radio" id="connect" name="screen"><label for="connect">Connect</label>
<?php foreach(['discover','quality','connect'] as $screen): ?>
<a class="<?= $screen ?>" href="<?= $screen ?>.png"><img loading="lazy" src="<?= $screen ?>.png" width="900" height="605" alt="View <?= $name ?> <?= $screen ?> screen full size"></a>
<?php endforeach ?>
</div></section>
<section id="sources" class="wrap split">
<div><p class="eyebrow">Supported sources</p><h2><?= $pod?'Find your next listen.':'What can I add?' ?></h2><p>Choose a source to see how to add content. Availability depends on your region and account.</p></div>
<div><?php foreach($sources as $source=>$detail): ?>
<details><summary><?= $source ?></summary><p><?= $detail ?></p></details>
<?php endforeach ?></div>
</section>
<section class="wrap split extras" id="sample">
<div><p class="eyebrow">Interactive demo</p><h2>Try a sample library.</h2><p>Filter a few fictional titles and mark one as finished. This example resets when you reload.</p></div>
<div>
<label>Show <select id="demoFilter"><option>All titles</option><option>In progress</option><option>Finished</option></select></label>
<div id="demoList" aria-live="polite"></div></div>
</section>
<section id="setup" class="wrap split">
<div><p class="eyebrow">Get started</p><h2>Run <?= $name ?>.</h2><p>Keep the app on a trusted network. Only download content you have permission to save.</p><a class="accent" href="<?= $repo ?>#readme">Read the setup guide ↗</a><p><a href="#help" class="accent">Search guides and create .env ↓</a></p></div>
<div>
<details open><summary>Docker Compose</summary>
<ol><li>Get the <a href="<?= $repo ?>">project source</a>. In the repository root, create writable <code><?= $folder ?></code> and <code>media</code> folders.</li>
<li>Create a private <code>.env</code> file beside <code>compose.yaml</code>. Replace the example password and use the IDs of a user with write access.
<pre><?= strtoupper($slug) ?>_PASSWORD=replace-with-a-unique-password
<?= strtoupper($slug) ?>_UID=<?= $uid ?>

<?= strtoupper($slug) ?>_GID=<?= $uid ?></pre></li>
<li>Run the command from the repository root.<pre>docker compose up -d --build</pre></li>
<li>Open <code>http://127.0.0.1:<?= $port ?></code> on the host. Sign in as <code>admin</code> with your password.</li></ol></details>
<details><summary>Synology DSM</summary><p>Target model DS3622xs+ (broadwellnk), DSM 7.4.1 build 90080 or later. This is an experimental package.</p><button id="release">Check GitHub for a Synology package</button>
<ol><li>Install SynoCommunity FFmpeg 8.</li><li>Get the matching <code>.spk</code> from <a href="<?= $repo ?>/releases">GitHub Releases</a> when available. Choose Package Center → Manual Install and select the package.</li>
<li>Launch <?= $name ?> from DSM. The default HTTPS port is <?= $pod?'18474':'18473' ?>. <?= $pod?'The first start needs internet access to download and verify yt-dlp and Deno.':'' ?></li></ol></details>
<details><summary>First <?= $pod?'podcast':'show' ?></summary><p>Open Discover and <?= $pod?'search for a podcast or paste a feed URL':'search for a show or paste its link' ?>. Select a result, check the destination folder and choose Add to library. Future monitoring leaves the back catalogue available for manual downloads.</p></details>
</div></section>
</main>
<footer><div class="wrap"><a class="brand" href="./"><img src="icon.svg" width="30" height="30" alt=""><?= $name ?></a><a href="<?= $repo ?>/blob/main/CHANGELOG.md">Changelog</a><a href="<?= $repo ?>">GitHub</a><a href="<?= $repo ?>/issues">Report an issue</a><a class="accent" href="https://<?= strtolower($other) ?>.kladhest.se/">Explore <?= $other ?> ↗</a></div></footer>
<section class="wrap split extras" id="help">
<div><p class="eyebrow">Help</p><h2>Library guide.</h2><label>Search guides <input type="search" id="guide" placeholder="Try Plex or Synology"></label><p role="status" id="result"></p></div>
<div id="articles">
<details><summary>My server cannot find a file</summary><p>Open Library → Review. Choose Plex or Jellyfin and find your libraries. Map the local root to the same folder as your media server sees it. For example, your NAS may call it <code>/volume1/media</code> and Docker may call it <code>/media</code>. Compare after your server finishes scanning.</p></details>
<details><summary>Import playback progress</summary><p>Check the library and user before importing. Completed items stay completed. <?= $pod?'PodArr stores playback in its database. Check your cleanup rules before importing played episodes.':'PlayArr stores progress in this browser.' ?> Imports never write playback history to the server.</p></details>
<details><summary>Synology downloads are failing</summary><p>Check free space, write access to the destination and the FFmpeg 8 dependency in Package Center. Review the error in History before retrying.</p></details>
<details><summary>Save a Docker environment file</summary><p>Set the numeric owner and group of your writable folders. Each download creates a fresh admin password in your browser. Store it privately and save the file as <code>.env</code> next to <code>compose.yaml</code>.</p>
<form id="env"><label>User ID <input type="number" name="uid" required value="<?= $uid ?>" min="1" max="2147483647"></label><label>Group ID <input type="number" name="gid" required value="<?= $uid ?>" min="1" max="2147483647"></label><button>Create .env</button></form></details>
<details><summary>Changelog · 0.1</summary><p>Local libraries, future monitoring, <?= $pod?'podcast playlists and playback bookmarks':'episode matching and expiry alerts' ?>, Plex and Jellyfin library checks.</p><a class="accent" href="<?= $repo ?>/releases">Release history ↗</a></details>
<details><summary>Roadmap</summary><p>Under consideration for future releases are scheduled library comparisons and <?= $pod?'shared playlists across devices':'more subtitle language controls' ?>.</p></details>
</div></section>
<script>
const app=<?= json_encode($slug) ?>,titles=app==='podarr'?['Studio Notes','The Sound Archive','Morning Brief']:['Northbound','Coastal Routes','The Workshop']
const progress=[42,100,0],filter=document.querySelector('#demoFilter'),list=document.querySelector('#demoList')
function demo(){
 list.replaceChildren()
 titles.forEach((name,i)=>{
  const n=progress[i]
  if(filter.selectedIndex===1&&(!n||n===100)||filter.selectedIndex===2&&n!==100)return
  const row=document.createElement('div'),b=document.createElement('button'),meter=document.createElement('progress')
  meter.max=100;meter.value=n;meter.setAttribute('aria-label',name+' progress')
  b.textContent=n===100?'Reset':'Finish'
  b.onclick=()=>{progress[i]=n===100?0:100;demo()}
  row.append(name+' · '+n+'%',meter,b);list.append(row)
 })
 if(!list.children.length)list.textContent='No matching titles.'
}
filter.onchange=demo;demo()
document.querySelector('#guide').oninput=e=>{
 const q=e.target.value.trim().toLowerCase()
 let count=0
 for(const el of document.querySelectorAll('#articles details')){
  el.hidden=!el.textContent.toLowerCase().includes(q)
  if(!el.hidden)count++
 }
 document.querySelector('#result').textContent=count?count+' guides':'No matching guides.'
}
document.querySelector('#env').onsubmit=e=>{
 e.preventDefault()
 const form=new FormData(e.target),prefix=app.toUpperCase()
 const password=Array.from(crypto.getRandomValues(new Uint8Array(24)),n=>n.toString(16).padStart(2,'0')).join('')
 const file=new Blob([prefix+'_UID='+form.get('uid')+'\n'+prefix+'_GID='+form.get('gid')+'\n'+prefix+'_PASSWORD='+password+'\n'],{type:'text/plain'})
 const link=document.createElement('a');link.href=URL.createObjectURL(file);link.download='.env';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),3000)
}
document.querySelector('#release').onclick=async e=>{
 const b=e.currentTarget,repo='kladhest-se/'+app
 b.disabled=true;b.textContent='Checking GitHub…'
 try{
  const res=await fetch('https://api.github.com/repos/'+repo+'/releases/latest',{signal:AbortSignal.timeout(8000)})
  if(!res.ok)throw Error()
  const data=await res.json(),asset=data.assets.find(a=>a.name.endsWith('broadwellnk.spk')&&a.browser_download_url.startsWith('https://github.com/'+repo+'/releases/download/'))
  if(!asset)throw Error()
  const link=document.createElement('a');link.className='accent';link.href=asset.browser_download_url;link.textContent='Download '+asset.name;b.replaceWith(link)
 }catch{b.textContent='No package found. Retry';b.disabled=false}
}
</script>
</body></html>
