// One renderer at a time. A completed attachment belongs to one reviewed
// revision, even when the user leaves Formats while a video is recording.
(()=>{
 "use strict";
 const pending=new Map(),failures=new Map();
 let active=false,scope="";
 const titleOf=k=>({document:"PDF carousel",gallery:"Image gallery",video:"MP4 video",poll:"1-day poll"})[k]||"Image";
 window.publicationName=titleOf;
 const token=c=>c.ID+"."+c.Rev;
 const item=(state,c)=>state.Formats?.Items?.find(it=>it.CardID===c.ID&&it.ID===c.FormatID);
 function report(k,status){
  pending.set(k,status);
  for(const el of document.querySelectorAll(".pubState"))if(el.dataset.token===k)el.textContent=status;
 }
 function line(v,n){return Array.from(String(v||"").replace(/\s+/g," ").trim()).slice(0,n).join("").trim()}
 async function prepare(c,it,Live,k){
  report(k,it.Format==="video"?"Rendering video…":"Preparing for Chrome…");
  const file=it.Format==="poll"?{Kind:"poll",Title:"",Assets:[]}:
   await window.mediaForChrome(window.formatMedia(it),it.Network,(t,total)=>report(k,"Rendering video · "+Math.min(100,Math.floor(100*t/total))+"%"));
  const spec={Kind:file.Kind,Title:line(file.Title,140),FormatRev:it.Rev,Assets:[]};
  const params={ID:c.ID,Rev:c.Rev,Live};
  report(k,"Checking the package…");
  params.OtherID=await circle.call("mediaStart",params);
  try{
   let at=0;
   for(const {Name,Alt,Base64} of file.Assets){
    const start=at;
    for(let i=0;i<Base64.length;i+=524288){
     at=await circle.call("mediaChunk",{...params,At:at,Data:Base64.slice(i,i+524288)});
    }
    spec.Assets.push({Name,Size:at-start,Alt:line(Alt,300)});
   }
   await circle.call("mediaFinish",{...params,Publish:spec});
  }catch(e){
   await circle.call("mediaCancel",params).catch(()=>{});throw e;
  }
 }
 window.queuePublications=state=>{
  if(active||state.Paused)return;
  const nextScope=state.Day+"."+state.Live;
  if(scope!==nextScope){failures.clear();scope=nextScope}
  const c=state.Cards.find(c=>c.Status==="review"&&c.Manual&&c.FormatID&&(!state.GiphyOnly||item(state,c)?.Format==="poll")&&!failures.has(token(c))&&item(state,c));
  if(!c)return;
  const k=token(c);
  active=true;
  prepare(c,item(state,c),state.Live,k).catch(e=>{
   failures.set(k,e.message||"Could not prepare this package.");
  }).finally(async()=>{
   pending.delete(k);
   // Keep the old snapshot from starting the same work twice.
   try{await window.refresh()}finally{
    active=false;
    if(s.Cards.some(v=>token(v)===k&&v.Manual)&&!failures.has(k))failures.set(k,"Refresh to check the latest version.");
    window.queuePublications(s);
   }
  });
 };
 const archived=c=>s.GiphyOnly&&c.FormatID&&item(s,c)?.Format!=="poll"&&item(s,c)?.Motion?.Provider!=="giphy";
 const status=c=>archived(c)?"This saved package needs a GIPHY meme before approval.":s.Paused?"Resume the agent to prepare this package.":failures.get(token(c))||pending.get(token(c))||"Waiting to prepare media…";
 window.preparePublication=(root,it)=>{
  const c=s.Cards.find(c=>c.ID===it.CardID);
  if(!c)return;
  if(!c.Manual){
   const ready=document.createElement("button");ready.className="btn primary";ready.textContent="Review in Today";
   ready.onclick=()=>window.reviewCard(it.CardID);root.append(ready);return;
  }
  const k=token(c),el=document.createElement("p");
  el.className="pubState";el.dataset.token=k;el.textContent=status(c);root.append(el);
  if(!s.Paused&&failures.has(k)){
   const b=document.createElement("button");b.type="button";b.className="btn";b.textContent="Retry preparation";
   b.onclick=()=>{b.remove();failures.delete(k);window.queuePublications(s)};root.append(b);
  }
 };
 window.publicationSummary=c=>{
  if(!c.Publish)return '<section class="pubBox"><strong>Chrome package</strong><div class="pubState" data-token="'+esc(token(c))+'">'+esc(c.Status==="review"?status(c):"Preparation closed")+'</div></section>';
  const p=c.Publish;
  const note=p.Kind==="poll"?'<h3>'+esc(p.Question)+'</h3>'+p.Options.map(t=>'<div class="pubChoice">'+esc(t)+'</div>').join(""):'<strong>'+esc(p.Title)+'</strong>';
  return '<section class="pubBox" id="pubPreview" data-token="'+esc(token(c))+'"><div class="eyebrow">'+titleOf(p.Kind)+'</div>'+note+'<div class="pubFiles">'+(p.Kind==="poll"?"":"Opening saved media…")+'</div></section>';
 };
 window.formatFooter=c=>{
  if(archived(c))return btn("deny","Deny","x")+mini("openFormat","View package","post",c.FormatID)+'<div class="spacer"></div><small>Saved package · GIPHY meme required</small>';
  const prompt=c.Manual?"Preparing for Chrome":!s.Live?"Demo only":c.At?"Scheduled for "+clock(c.At):"Publishes on approval";
  let approve=btn("approve",s.Live?"Approve":"Simulate","check","primary");
  if(c.Publish&&c.Publish.Kind!=="poll")approve=approve.replace("<button ","<button disabled ");
  return btn("deny","Deny","x")+btn("edit","Adjust","studio")+mini("openFormat","View package","post",c.FormatID)+'<div class="spacer"></div><small>'+esc(prompt)+'</small>'+(c.Manual?"":approve);
 };
 // Our PDF encoder stores a JPEG stream of known length per page. Read the
 // saved bytes so the preview never needs to regenerate artwork or load a URL.
 function pdfImages(b64){
  const raw=atob(b64),out=[];
  const re=/\/Filter \/DCTDecode \/Length (\d+) >>\nstream\n/g;
  let m;
  while((m=re.exec(raw))){
   const end=re.lastIndex+Number(m[1]);
   if(!raw.startsWith("\nendstream",end))throw Error("Could not read this PDF page.");
   out.push("data:image/jpeg;base64,"+btoa(raw.slice(re.lastIndex,end)));re.lastIndex=end;
  }
  if(!out.length)throw Error("Review the PDF in Formats.");
  return out;
 }
 async function loadImage(list,src,desc,i){
  const figure=document.createElement("figure"),img=document.createElement("img"),caption=document.createElement("figcaption");
  caption.textContent="Slide "+i;img.alt=desc;img.src=src;
  figure.append(img,caption);list.append(figure);await img.decode();
 }
 window.loadPublication=async c=>{
  const box=document.getElementById("pubPreview"),p=c.Publish;
  if(!box||p.Kind==="poll")return;
  const dest=box.querySelector(".pubFiles"),grid=document.createElement("div"),controls=document.createElement("div");
  const key=token(c),Live=s.Live;
  grid.className="pubGrid";controls.className="pubControls";
  let i=0;
  try{
   for(const [index,asset] of p.Assets.entries()){
    const bytes=await circle.call("mediaRead",{Live,ID:c.ID,Rev:c.Rev,Posts:index});
    if(!box.isConnected||box.dataset.token!==key)return;
    if(p.Kind==="video"){
     const video=document.createElement("video");
     video.controls=true;video.playsInline=true;video.preload="auto";video.setAttribute("aria-label",asset.Alt);
     grid.classList.add("pubVideo");grid.append(video);dest.replaceChildren(grid);
     const ready=new Promise((resolve,reject)=>{
      video.onloadedmetadata=resolve;
      video.onerror=()=>reject(Error("The MP4 preview is unavailable. Check playback on your Mac."));
     });
     video.src="data:video/mp4;base64,"+bytes;await ready;
    }else{
     const images=p.Kind==="document"?pdfImages(bytes):["data:image/png;base64,"+bytes];
     for(const src of images)await loadImage(grid,src,asset.Alt,++i);
    }
    if(circle.saveMedia){
     const save=document.createElement("button");save.type="button";save.className="btn";
     save.textContent="Save "+(p.Kind==="gallery"?"slide "+(index+1):p.Kind==="video"?"MP4":"PDF");
     save.onclick=async()=>{try{await circle.saveMedia(asset.Name,bytes)}catch(e){window.toast(e.message)}};
     controls.append(save);
    }
   }
   if(!box.isConnected||box.dataset.token!==key)return;
   dest.replaceChildren(grid,controls);
   const foot=document.querySelector(".focus .foot");
   if(foot&&foot.dataset.card===c.ID&&Number(foot.dataset.revision)===c.Rev){
    const approve=foot.querySelector('[data-a="approve"]');if(approve)approve.disabled=false;
   }
  }catch(e){dest.textContent=e.message||"Check the saved package in Formats."}
 };
})();
