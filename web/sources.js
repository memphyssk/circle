// Only intentionally selected text can leave the notebook as a public brief.
// Export files travel on the private WebKit bridge in bounded, ordered chunks.
(() => {
 "use strict";
 const labels={Note:"Notebook",Telegram:"Telegram",WhatsApp:"WhatsApp",Podcast:"Podcast",YouTube:"YouTube",Substack:"Substack",Reddit:"Reddit"};
 const glyph={Note:"N",Telegram:"T",WhatsApp:"W",YouTube:"▶",Podcast:"◉",Substack:"S",Reddit:"r/"};
 const date=t=>t?new Date(t).toLocaleDateString("en-US",{month:"short",day:"numeric",year:"numeric"}):"No check yet";
 const time=t=>new Date(t).toLocaleString("en-US",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"});
 const isChat=kind=>kind==="WhatsApp"||kind==="Telegram";
 const platforms={
  YouTube:["YouTube channel","Channel handle, ID or URL","@GoogleDevelopers","Circle looks up the channel once, then follows new uploads by ID. It reads titles and descriptions."],
  Substack:["Substack publication","Publication name or URL","example.substack.com","Use the publication’s address or its public HTTPS home page. Circle reads the public newsletter feed."],
  Reddit:["Reddit community","Community name or URL","r/programming","Circle follows the newest public discussions. Find matches across Reddit automatically in Today → Discussions."],
  Podcast:["Podcast","Public RSS or Atom feed","https://example.org/podcast.xml","Use a public HTTPS feed address without a private token or query string."]
 };
 const isMedia=kind=>Object.hasOwn(platforms,kind);
 const make=(parent,tag,cls="",txt="")=>{
  const n=document.createElement(tag);n.className=cls;n.textContent=txt;
  if(parent)parent.append(n);
  return n;
 };
 const box=(p,c)=>make(p,"div",c);
 const hint=(p,t)=>make(p,"p","sc-help",t);
 const choice=(p,k,t)=>{const opt=make(p,"option","",t);opt.value=k;return opt};
 const modal=()=>document.getElementById("modal");
 function error(e) {
  const el=modal()?.querySelector(".sc-error");
  if(el&&modal().open)el.textContent=e.message||String(e);
  else window.toast(e.message||String(e));
 }
 function button(p,t,cb,cls="btn"){
  const b=make(p,"button",cls,t);b.type="button";
  b.addEventListener("click",async ev=>{
   if(b.disabled)return;
   b.disabled=true;
   try{await cb(ev)} catch(e){error(e)}
   finally{b.disabled=false}
  });
  return b
 }
 function field(p,title,value="",tag="input"){
  const wrap=make(p,"label","field",title);
  const el=make(wrap,tag);el.value=value;el.autocomplete="off";
  return el;
 }
 function show(title){
  const dlg=modal();
  dlg.replaceChildren();
  const top=box(dlg,"row");make(top,"h2","",title);
  button(top,"Close",()=>dlg.close(),"link");
  const content=box(dlg,"sc-dialog");
  const failure=box(dlg,"error sc-error");failure.setAttribute("role","alert");
  const actions=box(dlg,"actions");
  if(!dlg.open)dlg.showModal();
  dlg.scrollTop=0;
  return {content,actions,dlg}
 }
 function summary(kind){
  if(isChat(kind))return "Private history";
  return isMedia(kind)?"Public subscription":"Private note"
 }
 function badge(p,kind){make(p,"span","sc-icon sc-"+kind,glyph[kind])}
 function fileChunk(bytes){
  let text="";
  for(let i=0;i<bytes.length;i+=16384)text+=String.fromCharCode(...bytes.subarray(i,i+16384));
  return btoa(text);
 }

 let filter="all",lastLive=null,query="";
 window.renderSources=function(root,s){
  if(lastLive!==s.Live){filter="all";query="";lastLive=s.Live}
  const online=!!s.Config?.WorkspaceURL;
  const records=s.Sources?.Records||[], busy=s.Jobs?.includes("sourcesRefresh")||s.Jobs?.includes("daily");
  const request=(method,params={})=>window.circle.call("sources"+method,{Live:s.Live,...params});
  const finish=async(title)=>{
   if(modal().open)modal().close();
   await window.refresh(true);
   if(title)window.toast(title)
  };
  async function remove(r) {
   if(!window.confirm("Remove “"+r.Title+"” from Sources? Imported content will be removed from this workspace. Existing contacts, decisions and prepared cards stay."))return;
   await request("Remove",{ID:r.ID});await finish("Source removed.")
  }
  function toStudio(story){
   if(modal().open)modal().close();
   window.makePost(story)
  }
  function preview(text){
   const {content,actions}=show("Prepare a public excerpt");
   hint(content,"Only the headline and excerpt enter the post brief. Cloud drafts use OpenAI.");
   const title=field(content,"Public headline");title.maxLength=160;
   const excerpt=field(content,"Public context",text,"textarea");
   excerpt.rows=8;excerpt.maxLength=3000;
    window.offerPerspective(title,s,"headline",()=>({Title:title.value,Summary:excerpt.value}),{watch:[excerpt]});
   button(actions,"Back",()=>editNote(currentNote));
   button(actions,"Review in Studio",()=>{
    if(!title.value.trim()||!excerpt.value.trim()||excerpt.value.length>3000)throw Error("Add a headline and a passage of up to 3,000 characters.");
    toStudio({title:title.value.trim(),summary:excerpt.value.trim(),source:"Selected excerpt",url:""})
   },"btn primary");
  }
  let currentNote;
  function editNote(n={}){
   currentNote=n;
   const {content,actions}=show(n.ID?"Notebook entry":"New note");
   if(online)hint(content,"Saved notes are stored in your encrypted online workspace.");
   const title=field(content,"Title",n.Title);title.maxLength=140;
   const body=field(content,"Your note",n.Text,"textarea");
   body.maxLength=100000;body.rows=10;
   if(query&&n.Text){
    const pos=n.Text.toLowerCase().indexOf(query.toLowerCase());
    if(pos>=0){body.focus();body.setSelectionRange(pos,pos+query.length)}
   }
   if(n.ID)button(actions,"Remove",()=>remove(n),"btn danger");
   box(actions,"spacer");
   button(actions,"Use selection",()=>{
    const text=body.value.slice(body.selectionStart,body.selectionEnd).trim();
    if(!text||text.length>3000)throw Error("Highlight a passage of up to 3,000 characters first.");
    if(!n.ID||title.value.trim()!==n.Title||body.value.trim()!==n.Text)throw Error("Save this note before creating a post from it.");
    preview(text)
   }).hidden=!n.ID;
   button(actions,"Save note",async()=>{
    await request("Note",{ID:n.ID||"",Rev:n.Rev||0,Title:title.value,Text:body.value});
    filter="notes";query="";await finish("Saved privately in your notebook.")
   },"btn primary")
  }

  async function upload(file,p,hintEl,dlg){
   if(!file||!file.size||file.size>24*1024*1024)throw Error("Choose a nonempty file of up to 24 MB.");
   const ID=await request("Begin");
   let Rev=0;
   try{
    while(Rev<file.size){
     if(!dlg.open||!hintEl.isConnected)throw Error("Import canceled.");
     const part=new Uint8Array(await file.slice(Rev,Rev+384*1024).arrayBuffer());
     Rev=await request("Part",{ID,Rev,Data:fileChunk(part)});
     hintEl.textContent=(online?"Uploading to your workspace · ":"Reading file locally · ")+Math.round(Rev*100/file.size)+"%";
    }
    if(!dlg.open||!hintEl.isConnected)throw Error("Import canceled.");
    const result=await request("Import",{...p,ID,Rev,Name:file.name});
    hintEl.textContent="";
    return result
   }catch(e){
    await request("Abort",{ID}).catch(()=>{});
    hintEl.textContent="";
    throw e
   }
  }
  function importFile(kind="Note"){
   const {content,dlg,actions}=show("Import a file");
   if(online)hint(content,"Import file uploads the entire selected file to your online workspace for parsing. Chat imports save messages immediately. Review document text before saving it as a note.");
   const type=field(content,"File type","","select");
   choice(type,"Note","Document or presentation");
   choice(type,"Telegram","Telegram chat");
   choice(type,"WhatsApp","WhatsApp chat");
   type.value=kind;
   const detail=hint(content,"");
   const file=field(content,"Choose file");file.type="file";
   const title=field(content,"Title or unique chat name");title.maxLength=120;
   const order=field(content,"WhatsApp date order","","select");
   choice(order,"dmy","Day / month / year");choice(order,"mdy","Month / day / year");
   const note=hint(content,"");
   const status=hint(content,"");status.setAttribute("role","status");
   function update(){
    const k=type.value;
    file.value="";title.value="";
    file.accept=k==="Telegram"?".json":k==="WhatsApp"?".txt,.zip":".docx,.pptx,.txt,.md,.markdown";
    order.parentElement.hidden=k!=="WhatsApp";
    detail.textContent=k==="Telegram"?"In Telegram Desktop, open one conversation and select Export chat history in its menu. Choose JSON, skip media and select result.json.":k==="WhatsApp"?"Open the chat information in WhatsApp, select Export chat and choose Without media. Choose the TXT file or its ZIP archive. Use the same chat name for later exports.":"Select TXT, Markdown, Word DOCX or PowerPoint PPTX. You can edit the extracted text before saving.";
    note.textContent=k==="Note"?"Up to 24 MB per file and 100,000 extracted characters.":"Circle keeps up to 2,000 recent text messages per chat. Reimport for updates. Link senders to People after importing.";
   }
   type.onchange=update;update();
   file.onchange=()=>{
    if(!file.files?.[0])return;
    if(!title.value&&type.value!=="Telegram")title.value=file.files[0].name.replace(/\.[^.]+$/,"").replace(/^WhatsApp Chat with /i,"").slice(0,120)
   };
   button(actions,"Import file",async()=>{
    const Kind=type.value,Title=title.value.trim();
    if(!Title&&Kind!=="Telegram")throw Error("Enter a title or a unique chat name.");
    const selected=file.files?.[0];
    const r=await upload(selected,{Kind,Title,Style:order.value},status,dlg);
    if(!dlg.open||!status.isConnected)return;
    if(Kind==="Note"){editNote({Title,Text:r.Text});return}
    filter="chats";query="";
    await window.refresh(true);
    const chat=await request("Show",{ID:r.ID});
    if(dlg.open)showChat(chat,r.Changed+" new or changed · "+r.Count+" saved · "+r.Skipped+" skipped"+(r.Truncated?" · Limited history":""))
   },"btn primary")
  }
  function showChat(c,notice=""){
   const {content,actions}=show(c.Title);
   if(notice)make(content,"p","sc-stat",notice);
   hint(content,c.Channel+" · "+c.Items.length+" messages. Identify yourself, then link other senders to saved people. Group messages you wrote stay out of individual timelines.");
   const self=field(content,"I am","","select");
   choice(self,"","Select your name");
   for(const author of c.Participants)choice(self,author,author);
   self.value=c.Owner||"";
   async function assign(name,kind,other=""){
    try{
     await request("Link",{ID:c.ID,At:c.At,Name:name,Kind:kind,OtherID:other});
     const next=await request("Show",{ID:c.ID});
     if(content.isConnected&&modal().open)showChat(next,"Updated conversation links.")
    }catch(e){error(e)}
   }
   self.onchange=()=>{if(self.value)assign(self.value,"owner")};
   const people=(s.People||[]).slice().sort((a,b)=>a.Name.localeCompare(b.Name));
   if(c.Owner){
    if(!people.length)hint(content,"Add or import a contact in People to connect this conversation.");
    for(const author of c.Participants){
     if(author===c.Owner)continue;
     const pick=field(content,author,"","select");
     choice(pick,"","Unlinked");
     for(const p of people)choice(pick,p.ID,p.Name+" · "+[p.Email,p.XProfile,p.Profile].filter(Boolean).join(" / "));
     pick.value=c.Links?.[author]||"";
     pick.onchange=()=>assign(author,"peer",pick.value)
    }
   }
   const find=field(content,"Find in conversation",query);find.type="search";
   const thread=box(content,"sc-scroll");
   let take=40;
   function display(){
    thread.replaceChildren();
    const match=find.value.trim().toLowerCase();
    const result=c.Items.filter(m=>(m.Text+" "+m.Author).toLowerCase().includes(match));
    for (const m of result.slice(0,take)){
     const line=box(thread,"sc-message");
     make(line,"small","",(m.Author===c.Owner?"You":m.Author)+" · "+time(m.At));
     make(line,"p","",m.Text)
    }
    if(result.length>take)button(thread,"Show older messages",()=>{take+=50;display()},"link");
    if(!result.length)hint(thread,"No matching messages.");
   }
   find.oninput=()=>{take=40;display()};display();
   button(actions,"Remove import",()=>remove(c),"btn danger");
   box(actions,"spacer");button(actions,"Done",()=>finish(),"btn primary")
  }
  function redditAccess(back){
   const {content,actions}=show("Reddit access");
   hint(content,"By default Circle reads public discussions in Chrome. You can also use an approved Reddit installed app for read-only search.");
   button(content,"Reddit’s API access guide",()=>window.circle.openExternal("https://support.reddithelp.com/hc/en-us/articles/16160319875092-Reddit-Data-API-Wiki"),"link");
   const id=field(content,"Installed app client ID",s.RedditAccess?.ClientID||"");
   const user=field(content,"Developer username",s.RedditAccess?.Username||"");
   user.placeholder="u/username";
   hint(content,"This applies to all Reddit communities in this workspace. Leave passwords and client secrets out.");
   async function save(clear){
    const access={ClientID:id.value.trim(),Name:user.value.trim()};
    await request("Reddit",clear?{Clear:true}:access);
    s.RedditAccess=clear?null:{ClientID:access.ClientID,Username:access.Name};
    if(back){back();return}
    await finish(clear?"Switched to Circle Bridge.":"Reddit settings saved.");
    if(!busy&&!s.Paused)await window.act("sourcesRefresh",{Kind:"Reddit"})
   }
   if(s.RedditAccess)button(actions,"Use Chrome",()=>save(true),"btn danger");
   box(actions,"spacer");
   if(back)button(actions,"Back",back);
   button(actions,"Save access",()=>save(false),"btn primary")
  }
  function subscribe(initial="YouTube",url="",title=""){
   const {content,actions}=show("Subscribe to a feed");
   const kind=field(content,"Source","","select");
   for(const [k,props] of Object.entries(platforms))choice(kind,k,props[0]);
   kind.value=initial;
   const address=field(content,"Address");
   address.autocapitalize="off";address.spellcheck=false;address.maxLength=1600;
   const desc=hint(content,"");
   const access=button(content,s.RedditAccess?"Manage Reddit API access":"Set up Reddit API access",()=>{
    const value=address.value,label=name.value;
    redditAccess(()=>subscribe("Reddit",value,label))
   },"link");
   const name=field(content,"Display name (optional)",title);
   name.maxLength=90;
   kind.onchange=()=>{
    const [,label,example,detail]=platforms[kind.value];
    address.parentElement.firstChild.textContent=label;
    address.placeholder=example;address.value="";
    access.hidden=kind.value!=="Reddit";
    desc.textContent=kind.value==="Reddit"&&s.RedditAccess?"Circle requests public posts with your registered Reddit app.":detail
   };
   kind.onchange();address.value=url;
   hint(content,"Public items from the last 48 hours can inspire drafts during your daily check.");
   const submit=button(actions,"Subscribe",async()=>{
    if(!address.value.trim()){address.focus();throw Error("Enter a source to follow.")}
    const args={Kind:kind.value,URL:address.value.trim(),Title:name.value.trim()};
    submit.textContent=args.Kind==="YouTube"&&args.URL.includes("@")?"Finding channel…":"Saving…";
    kind.disabled=address.disabled=name.disabled=access.disabled=true;
    try{
     await request("Subscribe",args);
     filter="feeds";query="";
     if(content.isConnected&&modal().open)await finish(busy||s.Paused?"Saved for the next daily check.":"Subscription saved.");
     if(!busy&&!s.Paused)await window.act("sourcesRefresh",{Kind:"new"})
    }finally{
     submit.textContent="Subscribe";
     kind.disabled=address.disabled=name.disabled=access.disabled=false
    }
   },"btn primary");
   address.onkeydown=e=>{if(e.key==="Enter"&&!e.isComposing){e.preventDefault();submit.click()}};
   address.focus()
  }
  async function muteFeed(f){
   await request("Mute",{ID:f.ID});
   await finish("Muted. You can unmute it in Sources.")
  }
  function showFeed(f,until){
   const {content,actions}=show(f.Title);
   if(f.AutoSince)make(content,"p","sc-stat",f.Useful?"Circle used this source in an approved draft on "+date(f.Useful)+".":"Circle found this source in public posts or news. Trial through "+date(until)+".");
   hint(content,f.URL);
   if(f.At)hint(content,"Last checked "+time(f.At));
   if(f.Kind==="Reddit")button(content,s.RedditAccess?"Manage Reddit API access":"Set up Reddit API access",()=>redditAccess(),"link");
   if(f.Issue)make(content,"p","sc-issue",f.Issue);
   if(!f.Items?.length&&!f.Issue)hint(content,busy?"Checking this subscription…":f.At?"No recent public items.":"Refresh feeds to check for new items.");
   for(const item of f.Items||[]){
    const block=box(content,"sc-entry");make(block,"small","",date(item.published)+(f.Kind==="Reddit"&&item.score?" · "+item.score+" points":""));
    make(block,"h3","",item.title);hint(block,item.summary||"");
    const row=box(block,"row");
    button(row,"View source",()=>window.circle.openExternal(item.url),"link");
    button(row,"Prepare post",()=>toStudio(item))
   }
   if(f.AutoSince){
    button(actions,"Mute source",()=>muteFeed(f),"btn danger");
    button(actions,"Keep permanently",async()=>{await request("Keep",{ID:f.ID});await finish("Saved to your reading list.")});
   }else button(actions,"Unsubscribe",()=>remove(f),"btn danger");
   box(actions,"spacer");button(actions,"Done",()=>finish(),"btn primary")
  }
  async function open(r){
   const item=await request("Show",{ID:r.ID});
   if(!root.isConnected)return;
   if(isChat(r.Kind))showChat(item);
   else if(isMedia(r.Kind))showFeed(item,r.Until);
   else editNote(item)
  }
  const panel=box(root,"sc-panel");
  const head=box(panel,"row sc-header");
  make(head,"h2","","Your sources");
  const controls=box(head,"flex wrap");
  button(controls,"Import file",()=>importFile(filter==="chats"?"Telegram":"Note"));
  button(controls,"New note",()=>editNote(),"btn primary");
  hint(panel,"Circle discovers YouTube channels and Substack publications from public posts and news. Keep the ones you like or let unused trials expire.");
  if(s.Live){
   const follow=box(panel,"sc-follow");
   make(follow,"small","","Follow");
   for(const platform of Object.keys(platforms)){
    const add=button(follow,"",()=>subscribe(platform),"btn sc-follow-add");
    badge(add,platform);make(add,"span","",platform);
    add.setAttribute("aria-label","Follow "+platform)
   }
   if(s.Roam)button(follow,"Discover discussions",()=>window.go("roam"),"btn");
   const muted=s.Sources?.MutedFeeds||[];
   if(muted.length){
    const details=make(panel,"details","sc-guide");
    make(details,"summary","","Muted sources ("+muted.length+")");
    for(const url of muted){
     const row=box(details,"row");
     let label=url;
     try{const u=new URL(url);label=u.searchParams.get("channel_id")||u.hostname}catch{}
     make(row,"small","grow",label);
     button(row,"Unmute",async()=>{await request("Unmute",{URL:url});await finish("Eligible for discovery again.")},"link")
    }
   }
   window.renderNewsletter?.(panel,s)
  }
  if(window.renderArchive)window.renderArchive(panel,s);
  if(s.Live)archiveOverview(panel,s);
  const nav=box(panel,"sc-nav");
  const find=make(nav,"input");find.type="search";find.placeholder="Search sources and content";find.value=query;find.setAttribute("aria-label",find.placeholder);
  const tabs=box(nav,"sc-tabs");
  const buttons=new Map();
  const group=k=>k==="Note"?"notes":isChat(k)?"chats":"feeds";
  const bar=box(panel,"row sc-status");
  const list=box(panel,"sc-list");
  const help=make(panel,"details","sc-guide");
  make(help,"summary","","What’s included in each source?");
  hint(help,"Telegram and WhatsApp are file imports. To update an existing WhatsApp chat, use its original display name and an export with overlapping messages. Select a conversation to link senders to People.");
  hint(help,"The notebook accepts notes and text from TXT, Markdown, DOCX and PPTX. Highlight a passage in a saved note to review an excerpt for a post.");
  hint(help,"Circle tries up to three new channels or publications per day. An approved draft extends the trial from seven days to four weeks. Keep permanently makes it a regular subscription. Muting or unsubscribing prevents automatic rediscovery.");
  hint(help,"Daily checks rank public items from the last 48 hours. Open a subscription to view the original or prepare a post. Older items stay available for manual drafts, except Reddit discussions, which expire after 48 hours.");
  let seq=0,timer;
  async function paint(){
   const order=++seq;
   for(const [key,b] of buttons)b.setAttribute("aria-pressed",String(filter===key));
   let items=records.filter(r=>filter==="all"||group(r.Kind)===filter);
   const hits=new Map();
   if(query){
    const results=await request("Search",{Text:query});
    if(seq!==order||!panel.isConnected)return;
    for(const m of results||[])hits.set(m.ID,m.Context);
    items=items.filter(r=>hits.has(r.ID))
   }
   bar.replaceChildren();list.replaceChildren();
   const fresh=s.Sources?.Fresh||0;
   make(bar,"small","",items.length+" "+(items.length===1?"source":"sources")+" · "+fresh+" recent feed "+(fresh===1?"item":"items"));
   if(s.Live)button(bar,busy?"Checking feeds…":records.some(r=>isMedia(r.Kind))?"Refresh feeds":"Discover feeds",()=>window.act("sourcesRefresh"),"link").disabled=!!busy||s.Paused;
   if(!items.length){
    const empty=box(list,"sc-blank");
    if(query){make(empty,"h3","","No matching sources");hint(empty,"Try another term or select All.");return}
    const cards=[
     ["notes","Note","Save your own writing","Search notes, documents and slides. Choose a passage before making it public.","Add a note",()=>editNote()],
     ["chats","Telegram","Connect your conversations","Import Telegram or WhatsApp history to add context to contact timelines.","Import a chat",()=>importFile("Telegram")],
     ["feeds","YouTube","Discover public sources","Circle checks public posts and news during your daily brief. Add a favorite anytime.","Add a subscription",()=>subscribe()]
    ];
    for(const [key,kind,label,body,cta,fn] of cards){
     if(filter!=="all"&&filter!==key)continue;
     const row=box(empty,"sc-record");
     badge(row,kind);const main=box(row,"grow");make(main,"h3","",label);hint(main,body);
     if(key!=="feeds"||s.Live)button(row,cta,fn);else hint(row,"Personal workspace only")
    }
   }
   for(const r of items){
    const holder=r.AutoSince?box(list,"sc-trial"):list;
    const row=button(holder,"",()=>open(r),"sc-record sc-open");
    if(r.AutoSince)button(holder,"Mute",()=>muteFeed(r),"link").setAttribute("aria-label","Mute "+r.Title);
    badge(row,r.Kind);
    const main=box(row,"grow");
    make(main,"small","",labels[r.Kind]+" · "+(r.AutoSince?(r.Useful?"Discovered by Circle":"Trial through "+date(r.Until)):summary(r.Kind)));
    make(main,"strong","",r.Title);
    const info=r.Kind==="Note"?r.Summary:isChat(r.Kind)?r.Count+" messages · "+r.Linked+" linked contacts":r.Issue||r.Count+" recent "+(r.Count===1?"item":"items");
    make(main,"p","sc-preview "+(r.Issue?"sc-issue":""),hits.get(r.ID)||info);
    make(row,"small","sc-date",isMedia(r.Kind)&&r.At?time(r.At):date(r.At));make(row,"span","sc-arrow","›")
   }
  }
  for(const [key,title] of [["all","All"],["notes","Notebook"],["chats","Chats"],["feeds","Feeds"]]){
   const b=button(tabs,title,()=>{filter=key;return paint()},"sc-tab");buttons.set(key,b)
  }
  find.oninput=()=>{query=find.value.trim().slice(0,160);clearTimeout(timer);timer=setTimeout(()=>paint().catch(error),160)};
  paint().catch(error)
 };
})();
