/* The example on the download page: made-up data for the real phone screen, web/display.html. demo_test.go puts the two
together in demo.html. Nothing leaves the page: this takes the place of the connection to the computer.
?show=claude, git or hardware limits it to those metrics. The story takes a minute and then starts again. */
(function(){
var ROUND=60,began=Date.now(),hidden={},round=0;
var show=(/[?&]show=(\w+)/.exec(location.search)||[])[1];
var lang=(navigator.languages||[navigator.language||'']).map(function(l){return l.slice(0,2).toLowerCase().replace(/^n[on]$/,'nb')})
 .filter(function(l){return l==='en'||TEXTS[l]})[0]||'en';
function tr(e){return TEXTS[lang]&&TEXTS[lang][e]||e}
function dec(s){return lang==='en'?s:s.replace('.',',')}
function tokens(n){return n>=999500?dec((n/1e6).toFixed(1))+tr('M'):Math.round(n/1e3)+'k'}
function wave(s,period,size){return size*Math.sin(2*Math.PI*s/period)}
function two(n){return (n<10?'0':'')+n}
function join(a,b){return a+' \u00b7 '+b}
function list(id,label,text,rows){return {id:id,label:label,kind:'list',text:text,rows:rows}}

/* Claude Code. Line k can be hidden; a line with a session in it can be opened. */
function session(k,name,project,act,n,st,app){return {k:k,n:name,s:join(project,act),v:tokens(n),st:st,id:k,a:app}}
function agent(k,parent,name,task,act,n,st){return {k:k,n:name,s:join(task,act),v:tokens(n),st:st,c:true,id:parent,a:'vscode'}}
function step(s,all){return all[Math.floor(s/5)%all.length]}
function sessions(s,now){
 var asks=s>=8&&s<26,tested=s>=38,rows=[],out=[],gone=0,off=false,i,
  shop=[
   session('shop','Add search to the web shop','web-shop',step(s,[tr('Editing')+' search.ts',tr('Thinking'),tr('Reading')+' routes.ts']),184e3+s*900,'work','vscode'),
   agent('review','shop','reviewer','Review search API',step(s,[tr('Reading')+' routes.ts',tr('Searching the code')]),46e3+s*300,'work'),
   agent('tests','shop','test-writer','Write search tests',tested?tr('Done'):tr('Running a command'),31e3+Math.min(s,38)*250,tested?'done':'work')],
  docs=session('docs','Update the user guide','docs-site',asks?tr('Has a question for you'):s<44?tr('Writing a reply'):tr('Waiting for you'),58e3+s*120,asks?'ask':s<44?'work':'wait','claude'),
  bill=session('bill','Fix slow invoice export','billing-api',step(s,[tr('Running a command'),tr('Editing')+' export.go']),97e3+s*600,'work','vscode');
 if(asks)docs.t=now-s*1000;
 rows=asks?[docs].concat(shop,bill):shop.concat(bill,docs);
 for(i=0;i<rows.length;i++){ /* a session takes its subagents along */
  if(!rows[i].c)off=hidden[rows[i].k];
  if(off||hidden[rows[i].k]){if(!off||!rows[i].c)gone++;continue}
  out.push(rows[i]);
 }
 var t=list('sessions',tr('Who is working on what'),(5-(asks||s>=44?1:0)-(tested?1:0))+tr(' working'),out);
 t.hidden=gone;return t;
}
function bars(all){return all.map(function(r){return {n:r[0],s:r[1],v:r[2],p:r[3]}})}
function claude(s,now){
 return [
  sessions(s,now),
  list('limits',tr('Limits'),'',bars([[tr('5-hour limit'),tr('resets ')+'16:00',Math.round(42+s/20)+'%',.42+s/2000],[tr('Weekly limit'),tr('resets ')+tr('Mon')+' 09:00','27%',.27]])),
  list('agents',tr('Tokens by agent'),tr('today'),bars([[tr('Main session'),'Opus 5.6',tokens(12e5),1],['reviewer','Sonnet 5.6 \u00b7 6\u00d7',tokens(42e4),.35],['test-writer','Sonnet 5.6 \u00b7 4\u00d7',tokens(265e3),.22],['Explore','Haiku 5.5 \u00b7 9\u00d7',tokens(118e3),.1]])),
  list('skills',tr('Skills'),tr('today'),bars([['code-review','212k tokens','7\u00d7',1],['run','96k tokens','5\u00d7',.71],['simplify','64k tokens','3\u00d7',.43]]))];
}

/* Pull requests. A job is [name, second it starts, second it is done, how long it took, what it waits for]. */
var ORDER={fail:0,work:1,idle:2,ok:3,done:4};
function checks(s,app,pr,jobs){
 var done=0,rows=jobs.map(function(j){
  var st=s>=j[2]?'ok':s>=j[1]?'work':'idle',r={n:j[0],st:st,c:true,id:pr.id,a:app};
  if(st==='ok'){done++;r.v=j[3]}else if(st==='work'){r.s=tr('Running');r.v=Math.floor((s-j[1])/12)+' min'}else r.s=j[4];
  return r;
 });
 rows.sort(function(a,b){return ORDER[a.st]-ORDER[b.st]});
 var busy=done<jobs.length;
 pr.st=busy?'work':'ok';pr.s=join(pr.s,busy?tr('Running'):tr('Passed'));
 if(busy){pr.v=done+'/'+jobs.length;pr.p=done/jobs.length}else if(s>=48)pr.g=tr('Approved');
 return [pr].concat(rows);
}
function pull(app,id,title,ref,st,status,good){var r={n:title,s:status?join(ref,status):ref,st:st,id:id,a:app};if(good)r.g=tr('Approved');return r}
function git(s){
 var wait=tr('Waiting for a machine'),early=tr('Waiting for earlier jobs'),open=tr('{n} open').replace('{n}',3),
  gh=checks(s,'github',pull('github','pr1','Add search to the web shop','web-shop#128'),[['lint',0,4,'0:21',wait],['build',0,10,'0:48',wait],['unit tests',2,22,'1:34',wait],['browser tests',12,40,'3:07',wait]]),
  gl=checks(s,'gitlab',pull('gitlab','mr1','Resize photos on upload','photo-album!84'),[['build',0,6,'0:39',early],['test',6,26,'2:12',early],['deploy preview',26,42,'0:55',early]]);
 return [
  list('prs',tr('Pull requests'),open,[pull('github','pr2','Fix slow invoice export','billing-api#57','fail',tr('Failed')+': unit tests'),gh[0],pull('github','pr3','Update the user guide','docs-site#31','ok',tr('Passed'),true)]),
  list('checks',tr('Checks of a pull request'),'',gh),
  list('mrs',tr('Merge requests'),open,[gl[0],pull('gitlab','mr2','Speed up the nightly import','data-import!19','ok',tr('Passed'),true),pull('gitlab','mr3','Move settings to one file','data-import!21','ok',tr('Passed'))]),
  list('pipeline',tr('Pipeline of a merge request'),'',gl)];
}

function temp(x){return 63+wave(x,1500,5)+wave(x,190,1.5)}
function cpu(x){return 38+wave(x,1300,14)+wave(x,230,8)+wave(x,31,4)}
/* The chart of the last hour, with a point for every half minute. */
function hour(f,x){
 var p=[],i;for(i=119;i>=0;i--)p.push(f(x-i*30));
 return {p:p,lo:Math.min.apply(null,p),hi:Math.max.apply(null,p),m:60};
}
function hardware(x){
 function tile(id,label,unit,value,max,big){return {id:id,label:label,unit:unit,value:value,max:max,big:big}}
 var d=new Date(),gpu=tile('temp',tr('%s temperature').replace('%s','GPU'),'\u00b0C',temp(x),100,true),load=tile('cpu',tr('CPU load'),'%',cpu(x),100,true);
 gpu.warn=80;gpu.hot=88;gpu.g=hour(temp,x);load.g=hour(cpu,x);
 return [gpu,load,
  tile('load',tr('%s load').replace('%s','GPU'),'%',72+wave(x,23,14),100),
  tile('ram','RAM','GB',19+wave(x,90,1.5),32),
  tile('power',tr('%s power').replace('%s','GPU'),'W',214+wave(x,23,30),320),
  tile('down','Download','MB/s',6+wave(x,13,5)),
  {id:'clock',label:tr('Clock'),unit:'',text:two(d.getHours())+':'+two(d.getMinutes())}];
}

function stats(){
 var now=Date.now(),x=(now-began)/1000,s=x%ROUND,n=Math.floor(x/ROUND),t=[];
 if(n!==round){round=n;hidden={}}
 if(!show||show==='hardware')t=t.concat(hardware(x));
 if(!show||show==='claude')t=t.concat(claude(s,now));
 if(!show||show==='git')t=t.concat(git(s));
 return JSON.stringify({tiles:t,rotate:10,lang:lang});
}
/* What the screen asks the computer: the data, and to open or hide a line. */
window.XMLHttpRequest=function(){
 var x=this,url='';
 x.open=function(m,u){url=u};
 x.setRequestHeader=function(){};
 x.send=function(){
  setTimeout(function(){
   var hide=/^\/hide\/(\w+)/.exec(url);
   if(hide)hidden[hide[1]]=1;
   if(url==='/show')hidden={};
   x.status=204;
   if(url.indexOf('/stats/')===0){x.status=200;x.responseText=stats()}
   if(x.onload)x.onload();
   if(x.onloadend)x.onloadend();
  },0);
 };
};
})();
