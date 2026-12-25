(() => {
 "use strict";
 const formats={
  spotlight:["Spotlight","Feature a person’s public work with your own perspective."],
  quote:["Quote & discuss","Choose their exact words, record permission and add your commentary."],
  roundup:["Weekly roundup","Choose two to four authors published in the past seven days. Each gets a credit and a source link."],
  people:["People to follow","Pick two to four authors whose public work you would recommend."],
  product:["Product highlight","Choose a public launch or product post. Keep the product name exactly as written."],
  comment:["Comment to post","Bring a public comment into a standalone post with the author’s permission."],
  recommendation:["Recommendation","Write a LinkedIn recommendation based on direct experience. This is a manual copy and paste."]
 };
 const el=(p,tag,t="",cl="")=>{const n=document.createElement(tag);n.className=cl;n.textContent=t;p.append(n);return n};
 const box=(p,c)=>el(p,"div","",c);
 const hint=(p,t)=>el(p,"p",t,"am-hint");
 const stamp=ms=>new Date(ms).toLocaleDateString("en-US",{month:"short",day:"numeric"});
 const channel=n=>n==="x"?"X":"LinkedIn";
 function button(p,label,fn,cl="btn"){
  const b=el(p,"button",label,cl);b.type="button";
  b.onclick=async()=>{if(b.disabled)return;b.disabled=true;try{await fn()}catch(e){window.toast(e.message||String(e))}finally{b.disabled=false}};
  return b
 }
 function select(p,label,items,chosen){
  const wrap=el(p,"label",label,"field");
  const node=el(wrap,"select");
  for(const [value,caption] of items){const option=el(node,"option",caption);option.value=value}
  node.value=chosen;
  return node
 }
 let state,opened="",last;
 const fresh=(scope,mode="spotlight",network="")=>({scope,Mode:mode,network,Sources:[],search:""});
 window.openAmplifyOffer=id=>{
  opened=id.replace(/^amplify-/,"");
  if(last?.root.isConnected)window.renderAmplify(last.root,last.s)
 };
 window.renderAmplify=function(root,s){
  last={root,s};
  const scope=JSON.stringify([s.Live,s.Config?.Account,s.Config?.XAccount]),v=s.Amplify||{},refs=v.Sources||[];
  const preferred=s.Live&&!s.Config?.Account&&s.Config?.XAccount?"x":"";
  if(state?.scope!==scope)state=fresh(scope,"spotlight",preferred);
  if(opened){
   const src=refs.find(x=>x.ID===opened);
   if(src){state=fresh(scope,src.Kind==="comment"?"comment":"spotlight",preferred);state.Sources=[src.ID]}
   opened=""
  }
  root.replaceChildren();
  const pane=box(root,"am-pane"),form=state,mode=form.Mode;
  const list=["roundup","people"].includes(mode),manual=mode==="recommendation",needs=["quote","comment","recommendation"].includes(mode);
  const chosen=form.Sources.map(id=>refs.find(x=>x.ID===id)).filter(Boolean);
  const src=chosen[0];
  const repaint=()=>window.renderAmplify(root,s);
  const call=(method,extra={})=>window.circle.call("amplify"+method,{Live:s.Live,Network:form.network,Amplify:{Mode:mode,Sources:form.Sources,Quote:form.Quote||"",Angle:form.Angle||"",Product:form.Product||"",Experience:form.Experience||"",Outcome:form.Outcome||"",How:form.How||"LinkedIn"},...extra});
  function field(parent,label,key,placeholder,size=4){
   const wrap=el(parent,"label",label,"field");
   const node=el(wrap,size===1?"input":"textarea");node.rows=size;node.value=form[key]||"";node.placeholder=placeholder;
   node.oninput=()=>{form[key]=node.value};
   return node
  }
  function switchTo(nextMode,nextIDs=[],net=form.network){
   state=fresh(scope,nextMode,["roundup","people","recommendation"].includes(nextMode)?"":net);
   state.Sources=nextIDs;repaint()
  }
  const head=box(pane,"am-head");
  const intro=box(head,"grow");el(intro,"h2","Give credit to your network");
  hint(intro,"Source links go in your first comment or reply.");
  const net=select(head,"Destination",list||manual?[["","LinkedIn"]]:[["","LinkedIn"],["x","X"]],form.network);
  net.onchange=()=>switchTo(mode,form.Sources,net.value);
  const types=box(pane,"am-formats");
  for(const [id,[name]] of Object.entries(formats)){
   const b=button(types,name,()=>switchTo(id),"am-type");b.setAttribute("aria-pressed",String(mode===id))
  }
  el(pane,"h3",formats[mode][0]);hint(pane,formats[mode][1]);
  if(form.Sources.length!==chosen.length){
   hint(pane,"This source changed or is unavailable. Choose a fresh source.");
   button(pane,"Reset selection",()=>switchTo(mode));return
  }
  const choices=refs.filter(x=>(x.Kind==="comment")===(mode==="comment")&&(!manual||!x.Network)&&(mode!=="roundup"||x.At>=(v.Now||Date.now())-7*86400000));
  const layout=box(pane,"am-layout");
  const browse=box(layout,"am-browse");
  const search=el(browse,"input");search.type="search";search.value=form.search;search.placeholder="Find an author or topic";search.setAttribute("aria-label",search.placeholder);
  const options=box(browse,"am-options");
  function results(){
   options.replaceChildren();
   const found=choices.filter(x=>(x.Name+" "+x.Topic+" "+x.Text).toLowerCase().includes(form.search.trim().toLowerCase()));
   if(!found.length){
    hint(options,form.search?"No matching sources.":mode==="comment"?"A comment needs a verified public parent post. Refresh your LinkedIn feed and own posts.":"Refresh LinkedIn or X to see dated public posts here. Recent sources stay eligible for 30 days.");
    return
   }
   for(const x of found.slice(0,100)){
    const picked=form.Sources.includes(x.ID);
    const row=button(options,"",()=>{
     if(!picked&&list&&chosen.length>=4)throw Error("Choose up to four authors.");
     if(!picked&&list&&chosen.some(c=>c.Profile===x.Profile))throw Error("Choose another author.");
     const ids=picked?form.Sources.filter(k=>k!==x.ID):list?[...form.Sources,x.ID]:[x.ID];
     switchTo(mode,ids)
    },"am-source");
    row.setAttribute("aria-pressed",String(picked));
    el(row,"strong",(picked?"✓ ":"")+x.Name);
    el(row,"small",channel(x.Network)+" · "+stamp(x.At)+(x.Cooldown?" · Rest until "+stamp(x.Cooldown):""));
    el(row,"span",x.Text.slice(0,145))
   }
   if(found.length>100)hint(options,"Showing the 100 most recent matches. Refine your search for more.")
  }
  search.oninput=()=>{form.search=search.value;results()};results();
  const compose=box(layout,"am-compose");
  if(!src){
   el(compose,"h3",list?"Choose your authors":"Choose the work to feature");
  }else{
   let excerpt;
   for(const source of chosen){
    const item=box(compose,"am-evidence"),top=box(item,"am-head");
    el(top,"strong",source.Name);
    button(top,"Open original",()=>window.circle.openExternal(source.URL),"link");
    excerpt=el(item,"p",source.Text);
    if(source.Topic)el(item,"small",source.Topic)
   }
   let eligible=!list||chosen.length>=2;
   if(!eligible)hint(compose,"Choose at least two different authors.");
   if(chosen.some(x=>x.Cooldown)){hint(compose,"An author is in the 14-day rest period.");eligible=false}
   if(needs){
    const permission=box(compose,"am-permission");
    const decision=src.Decisions?.[form.network+"/"+mode],status=decision?.Status||"not recorded";
    el(permission,"strong","Permission · "+status+(decision?" · "+decision.How+" · "+stamp(decision.At):""));
    const how=select(permission,"Answer received via",["LinkedIn","Email","In person","Other"].map(x=>[x,x]),form.How||"LinkedIn");
    how.onchange=()=>{form.How=how.value};
    const actions=box(permission,"am-actions");
    async function consent(Kind){
     if(Kind==="declined"&&!confirm("Withdraw permission and close pending cards for this source?"))return;
     await call("Consent",{Kind})
     await window.refresh(true)
    }
    if(status!=="granted")button(actions,"Record permission",()=>consent("granted"));
    if(status!=="declined")button(actions,status==="granted"?"Withdraw":"Declined",()=>consent("declined"),"link");
    if(status==="not recorded"&&src.CanAsk&&!form.network){
     button(actions,"Draft private request",async()=>{const id=await call("Ask");await window.refresh(true);window.reviewCard(id)},"link")
    }else if(status==="not recorded")hint(permission,"Private requests are available for LinkedIn contacts.");
    eligible=eligible&&status==="granted"
   }
   if(eligible){
    let quote;
    if(["comment","quote"].includes(mode)){
     quote=field(compose,"Exact excerpt","Quote","Select words above or paste a short passage.",3);
     button(compose,"Use highlighted passage",()=>{
      const selection=window.getSelection(),value=selection.toString().trim();
      if(!value||!excerpt.contains(selection.anchorNode)||!excerpt.contains(selection.focusNode))throw Error("Highlight the exact passage in the source first.");
      form.Quote=value;quote.value=value
      quote.dispatchEvent(new Event("change"));
     },"link")
    }
    if(mode==="product")field(compose,"Product name as written","Product","From the source",1);
    if(manual){
     field(compose,"Work you did together","Experience","Describe a specific project and what you observed.");
     field(compose,"What changed","Outcome","Describe the result you personally saw.")
    }else{
     const angle=field(compose,"Your perspective","Angle",needs?"What does the quotation change for you?":"Add an original point, or leave blank for a suggested question.");
     if(v.Writer)window.offerPerspective(angle,s,"amplify",()=>({Network:form.network,
      Amplify:{Mode:mode,Sources:form.Sources,Quote:form.Quote||""}
     }),{watch:[quote]});
    }
    if(manual){
     button(compose,"Prepare recommendation",async()=>{
      const copy=await call("Recommend");if(state!==form)return;
      const dlg=document.getElementById("modal");dlg.replaceChildren();
      el(dlg,"h2","Review your recommendation");
      hint(dlg,"Copy the text to their LinkedIn profile.");
      const text=el(dlg,"textarea");text.value=copy;text.rows=9;
      if(!dlg.open)dlg.showModal();
      const row=box(dlg,"actions");
      button(row,"Close",()=>dlg.close());
      button(row,"Open profile",()=>window.circle.openExternal(src.Profile),"link");
      button(row,"Copy",async()=>{
       text.select();
       try{await navigator.clipboard.writeText(text.value)}catch(e){if(!document.execCommand("copy"))throw Error("Press ⌘C to copy the selected text.")}
       window.toast("Recommendation copied.")
      },"btn primary");

     },"btn primary")
    }else{
     button(compose,"Add to review",async()=>{
      const id=await call("Draft");state=fresh(scope,mode,form.network);await window.refresh(true);window.reviewCard(id)
     },"btn primary")
    }
   }
  }
  if(v.Active?.length){
   el(pane,"h3","Today’s cards");
   for(const card of v.Active)button(pane,card.Title+" · "+card.Status,()=>window.reviewCard(card.ID),"am-jump")
  }
 };
})();
