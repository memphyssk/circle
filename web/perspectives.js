(() => {
 "use strict";
 // Keep suggestions in this window only. A workspace redraw should reuse a
 // pending request, never spend another writer call or overwrite an edit.
 const cache=new Map(), pending=new Map();
 let owner="", generation=0;
 const scope=s=>JSON.stringify([s.Live,s.Day,s.Paused,s.Config?.AI,s.Config?.Account,s.Config?.XAccount,s.Astra?.Active,s.Astra?.Plan,s.Config?.Style,s.Interview?.Rev]);
 window.perspectiveWorkspace=s=>{
  const key=scope(s);
  if(owner===key)return;
  owner=key;
  generation++;
  cache.clear();
  for(const node of pending.keys())watcher.unobserve(node);
  pending.clear();
  document.querySelectorAll(".pv-offer").forEach(el=>el.remove());
 };
 const watcher=new IntersectionObserver(entries=>{
  for(const entry of entries){
   if(!entry.isIntersecting)continue;
   const node=entry.target, load=pending.get(node);
   if(!load)continue;
   pending.delete(node);watcher.unobserve(node);
   load();
  }
 });
 new MutationObserver(()=>{
  for(const node of pending.keys()){
   if(!node.isConnected){pending.delete(node);watcher.unobserve(node)}
  }
 }).observe(document.body,{childList:true,subtree:true});

 const add=(parent,tag,css,text="")=>{
  const n=document.createElement(tag);n.className=css;n.textContent=text;
  if(tag==="button")n.type="button";
  parent.append(n);return n;
 };
 window.offerPerspective=(input,s,kind,get=()=>({}),options={})=>{
  if(!input||!s.Live||s.Paused||!s.Config?.AI||s.Astra?.Blocked||input.disabled||scope(s)!==owner)return;
  const epoch=generation, panel=document.createElement("div");
  panel.className="pv-offer";panel.dataset.field=kind;
  const anchor=options.after||input.closest("label")||input;
  const recorder=anchor.nextElementSibling;
  (recorder?.matches(".cv-controls")?recorder:anchor).after(panel);
  const field=({amplify:"perspective",style:"preference",angle:"angle",backlog:"title",audience:"audience",headline:"headline",opinion:"opinion",interview:"answer",revisit:"answer"})[kind]||"starting point";
  const title=add(panel,"div","pv-top");
  const status=add(title,"span","pv-status","Ideas for this field");
  status.setAttribute("role","status");
  const undo=add(title,"button","link","Undo");
  undo.hidden=true;
  const retry=add(title,"button","link","Suggest");
  const list=add(panel,"div","pv-pair");
  let ticket=0, previous="",lastKey="",lastPair,appended,updating=false,headlineTimer;
  const active=()=>panel.isConnected&&input.isConnected&&generation===epoch&&!input.disabled;
  const params=()=>({Live:true,Kind:kind,Network:s.Config?.XAccount&&!s.Config?.Account?"x":"",...get(),...(kind==="headline"?{Title:input.value}: {})});
  const apply=value=>{
   updating=true;
   input.value=value;
   input.dispatchEvent(new Event("input",{bubbles:true}));
   input.dispatchEvent(new Event("change",{bubbles:true}));
   updating=false;
   input.focus();
  };
  undo.onclick=()=>{if(active()){apply(previous);undo.hidden=true}};
  input.addEventListener("input",()=>{
   undo.hidden=true;
   if(kind==="headline"&&!updating){
    clearTimeout(headlineTimer);
    headlineTimer=setTimeout(()=>load(),450);
   }
  });
  async function load(refresh=false){
   if(!active()||!input.getClientRects().length)return;
   const request=params(),key=JSON.stringify(request), serial=++ticket;
   if(refresh&&lastKey===key&&lastPair)request.Feedback=lastPair.counterpoint+"\n"+lastPair.creative;
   lastKey=key;
   let job=cache.get(key);
   if(refresh||!job){
    // Retain failed requests too. Only an explicit retry can reissue one.
    job=window.circle.call("perspectives",request);
    cache.set(key,job);
    if(cache.size>32)cache.delete(cache.keys().next().value);
   }
   status.textContent="Writing two options…";retry.hidden=true;list.replaceChildren();
   const current=()=>active()&&ticket===serial;
   try{
    const pair=await job;
    if(!current())return;
    if(key!==JSON.stringify(params())){status.textContent="Context changed";retry.textContent="Update";return}
    const choices=[["Counterpoint",pair?.counterpoint],["Creative",pair?.creative]];
    if(!choices.every(([,value])=>typeof value==="string"&&value.trim()&&(input.maxLength<0||value.length<=input.maxLength)))throw Error("Try a shorter pair.");
    lastPair=pair;
    status.textContent=(/^[aeiou]/.test(field)?"Choose an ":"Choose a ")+field;retry.textContent="New pair";
    for(const [name,value] of choices){
     const choice=add(list,"button","pv-choice");
     add(choice,"strong","",name);
     add(choice,"span","",value);
     choice.onclick=()=>{
      if(!current())return;
      if(key!==JSON.stringify(params())){load();return}
      previous=input.value;
      const base=appended?.text===previous?appended.base:previous;
      const result=options.append&&base.trim()?base.trimEnd()+"\n\n"+value:value;
      appended={base,text:result};
      apply(result);
      undo.hidden=false;
     };
    }
   }catch(error){
    if(current()){status.textContent=error?.message||"Suggestions unavailable";retry.textContent="Retry"}
   }finally{
    if(current())retry.hidden=false;
   }
  }
  retry.onclick=()=>load(true);
  for(const node of options.watch||[])node?.addEventListener("change",()=>load());
  if(!options.manual){
   pending.set(panel,()=>setTimeout(()=>{if(!ticket&&active())load()},450));
   watcher.observe(panel);
  }
  return panel;
 };
})();
