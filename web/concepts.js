// Screen stories use fictional data. The recorder can only see this canvas.
(()=>{
 "use strict";
 const name={napkin:"Napkin sketch",chat:"Conversation",alert:"Notifications",calendar:"Calendar",checkout:"Checkout",meme:"Captioned meme",gif:"GIPHY reaction",film:"Live action",text:"Text only",still:"Still image"};
 const local=c=>["chat","alert","checkout","calendar","still"].includes(c?.Kind);
 const script=c=>[c.Setup,c.Turn,c.Payoff].filter(Boolean).join(" ");
 const clamp=t=>Math.max(0,Math.min(1,t));
 const ease=t=>1-(1-clamp(t))**3;
 const cash=n=>"$"+(n/100).toFixed(2);
 const ink="#192231",grey="#616a7a",blue="#2367d8",leaf="#146746";
 const font=(x,n,w=500)=>x.font=w+" "+n+"px -apple-system, BlinkMacSystemFont, 'Helvetica Neue', Arial, sans-serif";
 function label(x,v,h,y,n,color=ink,w=500,align="left",max=900){
  font(x,n,w);x.fillStyle=color;x.textAlign=align;x.textBaseline="middle";x.fillText(v,h,y,max);
 }
 function box(x,h,y,width,height,r,color){
  x.beginPath();x.roundRect(h,y,width,height,r);x.fillStyle=color;x.fill();
 }
 function dot(x,h,y,r,color){x.beginPath();x.arc(h,y,r,0,Math.PI*2);x.fillStyle=color;x.fill()}
 function lines(x,v,h,y,width,height,n,color=ink,w=500,align="left"){
  const words=v.trim().split(/\s+/);let rows,step;
  do{
   font(x,n,w);rows=[""];step=n*1.22;
   for(const word of words){
    const t=rows.at(-1),s=t?t+" "+word:word;
    if(t&&x.measureText(s).width>width)rows.push(word);else rows[rows.length-1]=s;
   }
   if(rows.length*step<=height||n<=20)break;
   n-=2;
  }while(n>0);
  rows.forEach((s,i)=>label(x,s,h,y+(i-(rows.length-1)/2)*step,n,color,w,align,width));
 }
 function appear(x,t,fn,dist=38){
  if(t<0)return;
  x.save();let p=ease(t/.32);x.globalAlpha=p;x.translate(0,(1-p)*dist);fn();x.restore();
 }
 function card(x,h,y,width,height,r,color){
  x.save();x.shadowColor="rgba(14,32,55,.12)";x.shadowBlur=28;x.shadowOffsetY=9;box(x,h,y,width,height,r,color);x.restore();
 }
 function icon(x,type,h,y,scale,color){
  const paths={back:"M16 4L8 12L16 20",send:"M5 11L12 4L19 11M12 4V20",clock:"M12 7V12L16 14 M12 2 A10 10 0 1 1 11.99 2",plus:"M12 4V20M4 12H20",repeat:"M17 2L21 6L17 10 M21 6H8Q3 6 3 11 M7 22L3 18L7 14 M3 18H16Q21 18 21 13",check:"M4 12L10 18L21 6",bag:"M4 8H20L21 21H3ZM8 9V7A4 4 0 0 1 16 7V9",calendar:"M3 5H21V21H3ZM3 10H21M8 3V7M16 3V7",bell:"M3 17H21Q18 14 18 11V9A6 6 0 0 0 6 9V11Q6 14 3 17 M10 20Q12 23 14 20"};
  x.save();x.translate(h,y);x.scale(scale,scale);x.translate(-12,-12);x.lineWidth=2;x.strokeStyle=color;x.lineJoin="round";x.lineCap="round";x.stroke(new Path2D(paths[type]));x.restore();
 }
 function dots(x,y,t){
  for(let i=0;i<3;i++)dot(x,111+i*27,y-5*Math.sin(t*9-i),8,"#919dae");
 }
 function chat(x,c,t){
  // Keep the same thread visually consistent across preview and export.
  const dark=c.Title.charCodeAt(0)%2===0,fg=dark?"#f6f7f9":ink,sub=dark?"#acbbcc":grey,accent=dark?"#14716b":blue;
  box(x,0,0,1024,1024,0,dark?"#0e141d":"#fcfcfe");
  box(x,0,0,1024,148,0,dark?"#182331":"#f1f3f7");
  icon(x,"back",54,74,2.4,blue);
  dot(x,148,74,44,dark?"#317565":"#34496a");label(x,c.Title[0].toUpperCase(),148,76,39,"white",700,"center");
  label(x,c.Title,222,72,42,fg,650,"left",698);
  for(let i=0;i<3;i++)dot(x,927+i*16,74,4,blue);
  label(x,"Today   9:41 AM",512,198,26,sub,500,"center");
  const starts=[-.4,2.12,4.35];
  [c.Setup,c.Turn,c.Payoff].forEach((v,i)=>{
   let right=i===1,y=249+i*209,dt=t-starts[i];
   if(dt<0&&dt>-.65&&!right){box(x,62,y,150,90,44,dark?"#273345":"#e8ebf0");dots(x,y+46,t)}
   appear(x,dt,()=>{
    font(x,45,450);const bw=Math.min(798,Math.max(175,x.measureText(v).width+86)),bh=x.measureText(v).width>710?178:112;
    const h=right?964-bw:60;
    box(x,h,y,bw,bh,right?[46,46,9,46]:[46,46,46,9],right?accent:dark?"#273345":"#e6eaf1");
    lines(x,v,h+36,y+bh/2,bw-72,bh-26,45,right?"#fff":fg,450);
    if(right)label(x,t<3.4?"Delivered":"Read   9:42 AM",960,y+bh+23,22,sub,550,"right");
   });
  });
  box(x,56,908,912,82,41,dark?"#202b39":"#e9edf3");icon(x,"plus",108,949,1.6,sub);label(x,"Message",164,949,33,"#848fa0");dot(x,925,949,29,dark?"#537075":"#c0c8d4");icon(x,"send",925,949,1.35,"white");
 }
 function alerts(x,c,t){
  const bg=x.createLinearGradient(0,0,1024,1024);
  bg.addColorStop(0,"#13283a");bg.addColorStop(.63,"#284e67");bg.addColorStop(1,"#593f60");box(x,0,0,1024,1024,0,bg);
  label(x,"Monday, 9:41 AM",64,97,32,"#b5cad8",500);label(x,"Notifications",63,173,68,"#fff",650);
  [c.Setup,c.Turn,c.Payoff].forEach((v,i)=>{
   const start=[-.5,2.1,4.35][i];
   appear(x,t-start,()=>{
    const shift=[2.1,4.35].slice(i).reduce((a,b)=>a+ease((t-b)/.32),0);
    const y=254+shift*232;
    card(x,52,y,920,212,45,"rgba(249,251,255,.96)");
    box(x,88,y+38,74,74,22,"#325fb5");icon(x,"bell",125,y+75,1.8,"white");
    label(x,c.Title,195,y+50,30,ink,680,"left",590);label(x,shift>.5?"earlier":"now",924,y+50,25,grey,450,"right");
    lines(x,v,195,y+128,730,126,40,ink,480);
   },-48);
  });
 }
 function calendar(x,c,t){
  box(x,0,0,1024,1024,0,"#f7f8fb");label(x,"Calendar",59,80,54,ink,700);
  icon(x,"calendar",928,80,2.1,blue);
  const day=["monday","tuesday","wednesday","thursday","friday","saturday","sunday"].findIndex(d=>script(c).toLowerCase().includes(d));
  const active=day<0?2:day,offset=active>4?2:0;
  ["M","T","W","T","F","S","S"].slice(offset,offset+5).forEach((v,i)=>{
   let h=142+i*185;label(x,v,h,170,25,grey,620,"center");
   if(i+offset===active)dot(x,h,235,42,blue);label(x,String(12+i+offset),h,235,40,i+offset===active?"white":ink,600,"center");
  });
  for(let i=0;i<4;i++){let y=338+i*152;label(x,["9 AM","10 AM","11 AM","Noon"][i],152,y,27,grey,500,"right");box(x,184,y,786,2,1,"#dbe1ec")}
  box(x,194,350,766,262,24,"#dbefe7");box(x,194,350,10,262,5,leaf);
  lines(x,c.Setup,236,420,682,123,42,leaf,610);
  appear(x,t-2.04,()=>{
    card(x,68,489,888,433,38,"white");
    icon(x,"calendar",134,536,1.65,blue);label(x,"New invitation",182,539,32,blue,630);
    lines(x,c.Turn,116,635,794,121,49,ink,650);
    box(x,117,709,789,2,1,"#ecedf2");
    appear(x,t-4.25,()=>{
     box(x,106,741,810,126,28,"#f1edfc");
     icon(x,"repeat",162,805,1.83,"#6445ad");
     lines(x,c.Payoff,218,804,667,110,40,"#563999",640);
    });
  },135);
 }
 function checkout(x,c,t){
  const [base,fee,threshold,extra]=c.Prices;
  const added=t>3.32,done=t>4.44;
  box(x,0,0,1024,1024,0,"#f4f3ef");
  label(x,"Your cart",64,92,60,ink,700);icon(x,"bag",925,87,2.2,ink);
  dot(x,960,56,24,leaf);label(x,added?"2":"1",960,56,25,"white",680,"center");
  const progress=base/threshold;
  box(x,65,161,891,14,7,"#dce2db");box(x,65,161,Math.max(14,891*(progress+(1-progress)*ease((t-3.32)/.44))),14,7,leaf);
  label(x,added?"You unlocked free delivery":cash(threshold-base)+" away from free delivery",65,222,36,leaf,600,"left",890);
  card(x,48,287,928,522,38,"white");
  const entry=(title,amt,y,color=ink,bold=false)=>{
   lines(x,title,92,y,595,102,bold?44:38,color,bold?710:500);
   label(x,amt,925,y,bold?48:40,color,bold?710:550,"right",230);
  };
  entry(c.Setup,cash(base),374);
  box(x,91,439,841,2,1,"#ebece9");
  if(added)appear(x,t-3.32,()=>entry(c.Turn,cash(extra),503));
  else if(t>1.50)appear(x,t-1.5,()=>{
   lines(x,c.Turn,92,505,427,106,34);
   label(x,cash(extra),706,505,31,grey,530,"right",168);
   box(x,742,464,187,78,39,t>3.13?ink:"#edf1ec");
   label(x,"+ Add",835,504,33,t>3.13?"white":leaf,600,"center");
  });
  entry("Delivery",added?"FREE":cash(fee),618,added?leaf:grey);
  box(x,91,682,841,2,1,"#e2e5e5");entry("Total",cash(base+(added?extra:fee)),745,ink,true);
  box(x,55,854,914,122,34,done?leaf:ink);
  if(done){icon(x,"check",119,915,1.8,"white");lines(x,c.Payoff,554,914,741,102,39,"white",620,"center")}
  else label(x,"Checkout",512,916,42,"white",610,"center");
 }
 function still(x,c){
  box(x,0,0,1024,1024,0,"#142e33");
  label(x,c.Title,72,116,42,"#94dfc2",640,"left",880);
  [c.Setup,c.Turn,c.Payoff].forEach((v,i)=>{
   box(x,73,203+258*i,878,2,1,"#406060");
   lines(x,v,72,327+i*258,875,204,53,"#fcf9eb",530);
  });
 }
 function meme(x,c,t,video){
  if(!video?.videoWidth)throw Error("Choose a playable GIPHY reaction first.");
  box(x,0,0,1024,1024,0,"#141519");
  const s=Math.min(1024/video.videoWidth,660/video.videoHeight),w=video.videoWidth*s,h=video.videoHeight*s;
  x.drawImage(video,(1024-w)/2,(1024-h)/2,w,h);
  lines(x,c.Setup,512,90,940,140,47,"white",650,"center");
  if(t>=3)lines(x,c.Payoff,512,932,940,140,47,"white",650,"center");
 }
 window.conceptTimeline=(c,video)=>{
  const render={chat,calendar,alert:alerts,checkout,still,meme}[c.Kind];
  if(!render)throw Error("This idea uses a different medium.");
  const duration=c.Kind==="still"?5:Math.min(11,Math.max(7,Math.ceil(script(c).split(/\s+/).length/3.3)));
  return {duration,draw:(x,t)=>render(x,c,t*7/duration,video)};
 };
 const add=(p,tag,txt="",cls="")=>{const el=document.createElement(tag);el.className=cls;el.textContent=txt;p.append(el);return el};
 const note=(p,t)=>add(p,"p",t,"fm-note");
 function button(p,title,fn,primary=false){
  const b=add(p,"button",title,primary?"btn primary":"btn");b.type="button";
  b.onclick=async()=>{if(b.disabled)return;b.disabled=true;
   try{await fn(b)}catch(e){window.toast(e.message||"Try this action again.")}finally{b.disabled=false}
  };return b;
 }
 function preview(p,c,options){
  const el=add(p,"div","","cc-media"),canvas=add(el,"canvas");
  const x=canvas.getContext("2d",{alpha:false});canvas.width=canvas.height=1024;
  const plan=window.conceptTimeline(c),isStill=c.Kind==="still";
  canvas.setAttribute("aria-label",script(c));
  const controls=add(el,"div","","fm-row");
  plan.draw(x,0);
  let frame=0;
  if(!isStill)button(controls,"Play preview",b=>{
   cancelAnimationFrame(frame);
   const start=performance.now();b.textContent="Replay";
   function show(now){
    if(!canvas.isConnected)return;
    const t=Math.min((now-start)/1000,plan.duration);
    plan.draw(x,t);
    if(t<plan.duration)frame=requestAnimationFrame(show);
   }
   frame=requestAnimationFrame(show);
  });
  const status=note(el,isStill?"Static illustration":"Illustrative screen · "+plan.duration+" seconds · Silent");
  let saved=null;
  const encode=async()=>{
   if(saved)return saved;
   try{
    saved=await window.recordConcept(c,(t,d)=>status.textContent="Rendering "+Math.round(t/d*100)+"%");
    return saved;
   }finally{status.textContent=saved?"Rendered on this Mac · No creator credits":"Keep the window visible while rendering."}
  };
  if(isStill)button(controls,"Save PNG",()=>circle.saveMedia("circle-still.png",canvas.toDataURL("image/png").split(",")[1]));
  else button(controls,"Save video",async()=>{const v=await encode();await circle.saveMedia("circle-"+c.Kind+"."+v.extension,v.bytes)});
  if(options.attach)button(controls,"Prepare for review",async()=>{
    const v=await encode();
    if(v.extension!=="mp4")throw Error("This Mac must support MP4 for post attachments.");
    options.attach(v.bytes,script(c));
  },true);
 }
 function copy(p,text){
  const t=add(p,"textarea","","cc-copy");t.value=text;t.readOnly=true;t.rows=4;
  button(p,"Copy text",async()=>{t.select();if(!document.execCommand("copy"))await navigator.clipboard.writeText(text);window.toast("Copied for manual use.")});
 }
 function rating(p,r,i,s,asset){
  const old=s.Formats.Taste?.find(v=>v.ID===r.ID&&v.Index===i+1);
  const el=add(p,"div","","cc-vote"),buttons=add(el,"div","","fm-row");
  const why=add(el,"input");
  why.maxLength=160;why.placeholder="What worked or felt off? (optional)";why.value=old?.Note||"";
  why.setAttribute("aria-label","Preference for idea "+(i+1));
  const send=async(allow,clear=false)=>{
   const v={Live:true,ID:r.ID,Posts:i+1,Allow:allow,Clear:clear,Note:why.value.trim(),Data:asset?.()||old?.Asset||""};
   await circle.call("formatTaste",v);
   await window.refresh(true);window.toast(clear?"Preference removed.":"Saved for future concepts. Nothing was approved for publication.");
  };
  for(const [text,like] of [["More like this",true],["Too forced",false]]){
   const b=button(buttons,text,()=>send(like));
   b.setAttribute("aria-pressed",String(old?.Like===like));b.disabled=s.Paused;
  }
  if(old)button(buttons,"Forget",()=>send(false,true));
 }
 const winner=r=>r?.Pick>0&&r.Reviews?.[r.Pick-1]?.Decision==="keep"?r.Ideas[r.Pick-1]:null;
 window.conceptWinner=winner;
 window.renderConcepts=(root,r,s,options={})=>{
  if(s.GiphyOnly&&!r.Ideas?.every(c=>c.Kind==="gif"))return;
  const c=winner(r),panel=add(root,"section","","cc-panel");
  add(panel,"strong",c?"Critic’s pick · "+name[c.Kind]:"The critic passed on all five","cc-title");
  const hero=add(panel,"div","",local(c)?"cc-hero":"");
  if(local(c))preview(hero,c,options);
  const info=add(hero,"div");
  if(c){
   if(c.Kind==="napkin")window.napkinOffer(info,r,c,s);
   else if(c.Kind==="text")copy(info,script(c));
   else if(!local(c)){
    add(info,"p",script(c),"fm-copy");
    if(c.Query)note(info,"GIPHY search · "+c.Query);
    if(options.route)button(info,c.Kind==="film"?"Open in Muse Video 2":"Find this reaction",()=>options.route(c),true);
   }
   note(info,r.Reviews[r.Pick-1].Reason);
   rating(info,r,r.Pick-1,s,options.asset);
  }else{
   note(info,s.GiphyOnly?"The critic passed on these searches. Circle will try another reaction automatically.":"Skip media this time. The review below explains each decision.");
   if(options.body)copy(info,options.body);
  }
  const all=add(panel,"details","","cc-reviews");
  add(all,"summary","Review all five ideas");
  note(all,r.Tension);
  r.Ideas.forEach((v,i)=>{
   const j=r.Reviews[i],item=add(all,"section","","cc-idea");
   add(item,"strong",(i+1)+" · "+name[v.Kind]+" · "+v.Title);
   add(item,"p",script(v),"fm-copy");
   note(item,(r.Pick===i+1?"Selected":j.Decision==="keep"?"Shortlisted":j.Decision.replace("_"," "))+" · "+j.Reason);
   if(r.Pick!==i+1)rating(item,r,i,s);
  });
  note(panel,"Ratings guide future ideas. They never approve posts or start a paid render.");
 };
 window.creativeHistory=(page,s,u)=>{
  const data=s.Formats;
  if(!s.Live||!data.Critic)return;
  const section=add(page,"section","","fm-card cc-history");
  const summary=add(section,"div","","fm-line");
  add(summary,"strong","Creative reviews");
  const rounds=(data.Rounds||[]).filter(r=>!s.GiphyOnly||r.Ideas?.every(c=>c.Kind==="gif"));
  if(rounds.length){
   const select=add(summary,"select");
   select.setAttribute("aria-label","Saved creative reviews");
   const body=add(section,"div");
   for(const r of rounds){const o=add(select,"option",r.Topic+" · "+(name[winner(r)?.Kind]||"Pass"));o.value=r.ID}
   select.value=rounds.some(r=>r.ID===u.history)?u.history:rounds[0].ID;
   const refresh=()=>{
    u.history=select.value;body.replaceChildren();
    const r=rounds.find(r=>r.ID===u.history);
    if(r)window.renderConcepts(body,r,s);
   };
   select.onchange=refresh;refresh();
  }else note(section,"Compare five ideas to start a private collection.");
  const list=add(section,"details","","cc-reviews");
  add(list,"summary","Your reference library · "+(data.Taste||[]).length);
  note(list,"Save ideas you like and ones to avoid. Your 16 most recent ratings and notes guide the writer and critic. Keep notes free of private information.");
  for(const entry of data.Taste||[]){
   const el=add(list,"section","","cc-idea");
   add(el,"strong",(entry.Like?"More like this":"Avoid")+" · "+entry.Topic);
   note(el,script(entry.Idea));if(entry.Note)note(el,entry.Note);
   if(entry.Asset)button(el,"Open saved GIF",()=>circle.openExternal("https://giphy.com/gifs/"+entry.Asset));
   button(el,"Forget",async()=>{await circle.call("formatTaste",{Live:true,ID:entry.ID,Posts:entry.Index,Clear:true});await window.refresh(true)});
  }
 };
})();
