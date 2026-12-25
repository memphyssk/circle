// Preview on the paired Mac. In GIPHY mode the workspace fetches the
// selected asset independently using its GIPHY ID.
(()=>{
 "use strict";
 const session={};
 window.giphyStatus=(s,id)=>s.Paused?"Automatic meme matching is paused.":s.GiphyRetry?.[id]>Date.now()?"Retrying GIPHY automatically…":"Finding a matching GIPHY meme…";
 window.reviewGiphy=(page,c,s)=>{
   if(!page||!s.Live||!s.GiphyOnly)return;
   const it={...c,Standalone:true,CardID:c.ID,Format:"meme",Draft:{Title:c.Title,Caption:""},UseStill:!!(c.MentionURL||c.Thread?.length||s.Config?.DeviceBrowser)};
   window.renderCreative(page,it,s,session);
 };
 const eligible=new Set(["meme","video","case","roundup","experiment","prediction","debate"]);
 const labels={muse:"Muse Video 2",giphy:"GIPHY",screen:"Screen story"};
 const add=(p,name,cls="",text="")=>{
   const el=document.createElement(name);el.className=cls;el.textContent=text;p.append(el);return el;
 };
 const note=(p,t)=>add(p,"p","fm-note",t);
 const field=(p,label,value,max,change,rows=0)=>{
   const l=add(p,"label","fm-field",label),i=add(l,rows?"textarea":"input");
   i.maxLength=max;i.value=value;if(rows)i.rows=rows;
   i.oninput=()=>change(i.value);return i;
 };
 function play(root,b64,alt){
   const el=add(root,"video","fm-clip");
   el.controls=true;el.playsInline=true;el.preload="auto";
   el.setAttribute("aria-label",alt);
   el.src="data:video/mp4;base64,"+b64;
   return el;
 }
 const reaction=it=>{
   const phrase=it.Draft.Reaction?.trim()||"";
   if(/^[a-zA-Z ]{2,60}$/.test(phrase))return phrase;
   const source=(it.Draft.Title+" "+it.Draft.Caption+" "+it.Body).toLowerCase();
   for(const [re,q] of [[/wait|slow|late|delay/,"still waiting"],[/launch|win|finally|success/,"happy dance"],
     [/spreadsheet|error|bug|broken/,"frustrated computer"],[/price|cost|expensive/,"shocked reaction"],
     [/meeting|email|call/,"office eye roll"],[/fast|speed|race/,"running fast"]])if(re.test(source))return q;
   return "doubtful reaction";
 };
 const reference=(state,id)=>state.Formats.Memes?.find(r=>r.ID===id);
 function showReference(root,state,source){
   const ref=reference(state,source?.Meme);
   if(!ref)return;
   add(add(root,"div","fm-reference"),"strong","",ref.Name);
   note(root,source.MemeWhy);
 }
 const keyOf=it=>it.ID+"."+it.Rev;
 window.renderAttachedClip=(root,it,state,ui)=>{
   const c=state.Cards.find(c=>c.ID===it.CardID);
   const name=labels[it.Motion.Provider];
   add(root,"strong","",name+" · Saved video");
   showReference(root,state,it.Motion);
   if(!c?.Publish){note(root,"Open Today to view the saved package.");return}
   const k=keyOf(it)+"."+c.Rev;
   const show=v=>{if(root.isConnected){play(root,v,it.Motion.Alt);note(root,it.Motion.Alt)}};
   if(ui.savedClip?.k===k){show(ui.savedClip.video);return}
   circle.call("mediaRead",{ID:c.ID,Rev:c.Rev,Live:state.Live,Posts:0}).then(video=>{
     if(root.isConnected){ui.savedClip={k,video};show(video)}
   }).catch(()=>note(root,"Reopen the package to load this video."));
 };
 async function stage(args,pick,alt){
   const params={...args,OtherID:await circle.call("mediaClipStart",args)};
   try{
     let At=0;
     for(let i=0;i<pick.video.length;i+=524288)
       At=await circle.call("mediaClipChunk",{...params,At,Data:pick.video.slice(i,i+524288)});
     await circle.call("mediaClipFinish",{...params,At,Kind:pick.provider,Data:pick.id,Text:alt.trim()});
   }catch(e){await circle.call("mediaCancel",params).catch(()=>{});throw e}
 }
 window.renderCreative=(page,it,state,ui)=>{
   const only=!!state.GiphyOnly;
   if(!state.Live||!eligible.has(it.Format)&&!(only&&["interview","collab"].includes(it.Format)))return;
   const card=state.Cards.find(c=>c.ID===it.CardID);
   if(it.CardID&&(!card||card.Status!=="review"||card.Manual))return;
   const chosen=window.conceptWinner?.(it.Concepts);
   const args={ID:it.ID,Rev:it.Rev,Live:true,Posts:card?.Rev||0};
   const key=(it.Standalone?"card.":"format.")+keyOf(it)+"."+args.Posts+"."+(it.Concepts?.ID||"");
   if(ui.creative?.key!==key){
     clearTimeout(ui.creative?.timer);
     const matched=reference(state,it.Draft.Meme)&&it.Draft.MemeWhy&&it.Draft.Scene?.startsWith("Setup. ");
     ui.creative={key,meme:matched?it.Draft.Meme:"",why:matched?it.Draft.MemeWhy:"",
       mode:it.Motion?"":it.Muse?"muse":state.Formats.Critic?"":it.Format==="meme"?"giphy":it.Format==="video"?"muse":"",
       query:reaction(it),prompt:matched?it.Draft.Scene:"",matches:[],alt:"",error:""};
   }
   const u=ui.creative;
   if(only){
     u.mode="giphy";
     if(!u.initialized){
       u.initialized=true;
       u.query=chosen?.Kind==="gif"?chosen.Query:it.GiphyQuery&&it.GiphyQuery!=="reaction"?it.GiphyQuery:u.query;
       u.searched=true;
     }
   }
   let container=page;
   if(only&&!it.Standalone){
     container=add(page,"details","fm-edit");
     add(container,"summary","",it.Motion?"Change GIPHY meme":"Search GIPHY yourself (optional)");
     container.open=!!u.expanded;
     container.ontoggle=()=>{u.expanded=container.open};
   }
   const shell=add(container,"section","fm-card fm-creative");
   const call=(method,values={})=>circle.call(method,{...args,...values});
   const redraw=()=>{if(ui.creative===u)u.render?.()};
   const run=async(label,fn)=>{
     if(u.busy||state.Paused)return;
     u.error="";u.busy=label;redraw();
     try{await fn()}catch(e){u.error=e.message||"Unable to load media. Try again."}
     finally{u.busy="";redraw()}
   };
   const button=(p,title,fn,primary=false)=>{
     const b=add(p,"button",primary?"btn primary":"btn",title);b.type="button";
     b.disabled=!!u.busy||state.Paused;b.onclick=fn;return b;
   };
   const search=()=>run("Finding reactions…",async()=>{
     u.matches=[];u.pick=null;u.searched=true;u.requested=true;
     const ratings=state.Formats.Taste||[];
     const rank=id=>ratings.find(v=>v.Asset===id)?.Like;
     u.matches=(await call("giphySearch",{Text:u.query})).filter(m=>rank(m.ID)!==false)
       .sort((a,b)=>Number(!!rank(b.ID))-Number(!!rank(a.ID)));
   });
   const selectClip=(provider,id,video,alt)=>{u.pick={provider,id,video};u.alt=alt.slice(0,300)};
   const check=async id=>{
     const result=await call("museStatus",{Text:id});
     if(result.Status==="ready"){
       selectClip("muse",id,result.Video,it.Motion?.Ref===id?it.Motion.Alt:"");
       u.waiting=false;
     }else if(result.Status==="working")u.waiting=true;
     else{u.waiting=false;throw Error("Higgsfield stopped this generation. Check the job in your creator account.")}
   };
   function gifPane(body){
     const bar=add(body,"div","fm-media-bar");
     const q=field(bar,"Reaction to search",u.query,60,v=>u.query=v);
     q.onkeydown=e=>{if(e.key==="Enter"){e.preventDefault();search()}};
     button(bar,"Search GIPHY",search);
     note(body,"Powered by GIPHY · Only the reaction phrase is sent. Check the match and your right to share it.");
     if(u.matches.length){
       const grid=add(body,"div","fm-gifs");
       for(const match of u.matches){
         const cell=button(grid,"",()=>run("Loading MP4…",async()=>{
           const v=await call("giphyClip",{Text:match.ID});
           selectClip("giphy",match.ID,v,match.Title);
         }));
         cell.setAttribute("aria-pressed",String(u.pick?.id===match.ID));
         if(match.Preview){const img=add(cell,"img");img.alt="";img.src=match.Preview}
         add(cell,"span","",match.Title);
       }
     }
     if(u.pick?.provider==="giphy")button(body,"View original on GIPHY",()=>circle.openExternal("https://giphy.com/gifs/"+u.pick.id));
     if(u.requested&&!u.matches.length&&!u.busy)note(body,"No matching reactions. Try another phrase.");
   }
   const pitch=async(id,previous="")=>{
     const choice=await call("formatMusePlan",{Kind:id,Feedback:previous});
     if(!reference(state,choice.Meme)||id&&id!==choice.Meme||!choice.Scene||!choice.MemeWhy)
       throw Error("Choose a meme reference and try again.");
     return choice;
   };
   const applyPitch=choice=>{
     u.estimate=null;u.meme=choice.Meme;u.why=choice.MemeWhy;u.prompt=choice.Scene;
   };
   const plan=(id="")=>run(id?"Writing a scene for this reference…":"Matching a meme to this post…",async()=>{
     u.tried=true;u.estimate=null;u.meme=id;u.why="";u.prompt="";redraw();
     applyPitch(await pitch(id));
   });
   const suggest=()=>{
     if(u.mode==="muse"&&!it.Muse&&!u.meme&&!u.tried&&!u.busy&&!state.Paused)plan();
   };
   function videoPane(body){
     const job=it.Muse;
     if(!job){
       const label=add(body,"label","fm-field","Meme reference");
       const options=add(label,"select");
       add(options,"option","","Match to this post").value="";
       for(const ref of state.Formats.Memes||[])add(options,"option","",ref.Name).value=ref.ID;
       options.value=u.meme;options.disabled=!!u.busy||state.Paused;
       options.onchange=()=>plan(options.value);
       const ref=reference(state,u.meme);
       if(!ref){
         if(!u.busy&&u.tried)button(body,"Retry match",()=>plan());
         return;
       }
       if(u.why)add(body,"strong","",u.why);
       else if(!u.busy)note(body,"Write a scene for the selected reference or retry the match.");
       note(body,ref.Direction);
       if(u.busy&&!u.why)return;
       const t=field(body,"Scene direction",u.prompt,1200,v=>{
         u.prompt=v;u.estimate=null;generate.hidden=true;
       },7);
       t.disabled=!!u.busy;
       note(body,"Changing reference rewrites the scene. The critic checks the exact direction before any paid render.");
       note(body,"6 seconds · 720p · Landscape with sound. Higgsfield receives the scene and staging directions. Creator plan credits apply.");
       const bar=add(body,"div","fm-row");
       if(!u.why)button(bar,"Retry direction",()=>plan(u.meme));
       else button(bar,"Try another joke",()=>run("Writing another punchline…",async()=>{
         applyPitch(await pitch(u.meme,u.why));
       }));
       button(bar,"Check credit cost",()=>run("Checking price…",async()=>{
         u.estimate=await call("museEstimate",{Text:u.prompt.trim(),Kind:u.meme});
       }));
       const generate=button(bar,"Generate for "+u.estimate+" credits",()=>run("Checking the scene before submission…",async()=>{
          const Text=u.prompt.trim(),Data=String(u.estimate),Kind=u.meme;
          const OtherID=await call("formatMuseBegin",{Text,Kind,Feedback:u.why||ref.Fit,Data,Allow:true});
          let id;
          try{
            id=await call("museCreate",{Text,Kind,Data,Allow:true});
            await call("formatMuseJob",{Text:id,OtherID});
          }catch(e){
            if(id)u.orphan=id;
            throw e;
          }finally{await window.refresh(true)}
       }),true);
       generate.hidden=!u.estimate;
     }else{
       showReference(body,state,job);
       note(body,job.Prompt);
       note(body,"Estimated "+job.Credits+" credits · "+(job.ID?"Saved generation":"Waiting for the job ID"));
       if(job.ID&&!u.pick){
         button(body,"Check generation",()=>run("Checking generation…",()=>check(job.ID)));
         if(!u.busy&&!u.error&&!state.Paused){
           clearTimeout(u.timer);
           u.timer=setTimeout(()=>{
             if(shell.isConnected&&ui.creative===u&&u.mode==="muse"&&!u.pick)
               run("Checking generation…",()=>check(job.ID));
           },u.waiting?6000:50);
         }
       }
       if(!job.ID&&!u.busy){
         note(body,"If the response was interrupted, check Higgsfield before submitting again.");
         field(body,"Recover an existing Muse job ID",u.orphan||"",36,x=>u.orphan=x);
         button(body,"Recover job",()=>run("Verifying job…",async()=>{
           const id=(u.orphan||"").trim();
           await check(id);
           await call("formatMuseJob",{Text:id,OtherID:job.Ticket});
           await window.refresh(true);
         }));
       }
       if(job.ID&&it.Motion?.Ref===job.ID){
         button(body,"Pitch another joke",()=>run("Writing another punchline…",async()=>{
           u.alternative=await pitch(job.Meme||"",u.alternative?.MemeWhy||job.MemeWhy);
         }));
         if(u.alternative){
           const proposal=add(body,"section","fm-card");
           add(proposal,"strong","",u.alternative.MemeWhy);
           note(proposal,u.alternative.Scene);
           note(proposal,"Preview only. The saved video stays in review until you replace it.");
           button(proposal,"Use this script",()=>run("Opening the new script…",async()=>{
             if(!window.confirm("Unlink the previous generation and open this script? The saved review clip stays in place. No credits will be used."))return;
             await call("formatMuseReset",{OtherID:job.Ticket,Allow:true});
             applyPitch(u.alternative);
             u.pick=null;u.alternative=null;u.waiting=false;u.orphan="";
             await window.refresh(true);
           }));
         }
       }
       button(body,"Unlink job",()=>run("Unlinking…",async()=>{
         if(window.confirm("Forget this job in Circle? This does not cancel it or refund credits. An attached review clip stays saved.")){
           await call("formatMuseReset",{OtherID:job.Ticket,Allow:true});
           ui.creative=null;await window.refresh(true);
         }
       }));
     }
   }
   u.render=()=>{
     if(!shell.isConnected)return;
     const original=page.querySelector("[data-original-visual]");
     if(original&&!only)original.textContent=u.mode||it.Concepts?"Review original artwork":"Add to review";
     clearTimeout(u.timer);
     shell.replaceChildren();
     const top=add(shell,"div","fm-line");
     add(top,"strong","",only?"GIPHY memes":it.Motion?"Change the video":"Choose a visual");
     const tabs=add(top,"div","fm-row");
     if(!it.Standalone&&state.Formats.Critic&&state.Config?.AI){
       button(tabs,it.Concepts?"Try five new ideas":"Compare five ideas",()=>run("Writing five ideas and checking them independently…",async()=>{
         await call("formatConcepts");
         await window.refresh(true);
       }));
     }
     if(!only)for(const [mode,label] of [["giphy","GIPHY memes"],["muse","Muse Video 2"]]){
       const b=button(tabs,label,()=>{
         u.mode=u.mode===mode?"":mode;u.pick=null;u.error="";
         redraw();
         if(u.mode==="giphy"&&!u.searched)search();
         suggest();
       },u.mode===mode);
       b.setAttribute("aria-pressed",String(u.mode===mode));
     }
     if(it.Motion&&!only)button(tabs,"Restore original",()=>run("Restoring…",async()=>{
       await call("formatClearClip");await window.refresh(true);
     }));
     if(it.Concepts&&(!only||it.Concepts.Ideas?.every(v=>v.Kind==="gif")))window.renderConcepts(shell,it.Concepts,state,{
       body:it.Body,asset:()=>["gif","meme"].includes(chosen?.Kind)&&u.pick?.provider==="giphy"?u.pick.id:"",
       attach:(video,description)=>{selectClip("screen",it.Concepts.ID,video,description);u.mode="screen";redraw()},
       route:c=>{
         if(c.Kind==="film"){
           if(it.Muse){u.mode="muse";redraw();window.toast("Your saved job is still linked. Unlink it before changing the scene.");return}
           applyPitch({Meme:"observed",MemeWhy:c.Title,Scene:"Setup. "+c.Setup+" Turn. "+c.Turn+" Payoff. "+c.Payoff+" Staging. One candid moment in an ordinary setting."});
           u.mode="muse";u.pick=null;redraw();
         }else{
           u.mode="giphy";u.query=c.Query;u.pick=null;search();
         }
       }
     });
     if(!u.mode){if(u.busy||u.error)note(shell,u.busy||u.error);return}
     const body=add(shell,"div","fm-media-body");
     if(u.mode==="giphy")gifPane(body);else if(u.mode==="muse")videoPane(body);
     if(u.busy||u.error||u.waiting&&u.mode==="muse"&&!u.pick){
       const msg=note(body,u.busy||u.error||"Rendering your clip in Higgsfield…");
       msg.setAttribute("role","status");
     }
     if(u.pick&&u.pick.provider===u.mode){
       const panel=add(body,"div","fm-pair fm-clip-choice");
       const video=play(panel,u.pick.video,u.alt);
       const details=add(panel,"div");
       if(!only&&chosen?.Kind==="meme"&&u.mode==="giphy"){
         button(details,"Preview with captions",()=>run("Adding captions locally…",async()=>{
           video.muted=true;video.loop=true;video.currentTime=0;
           try{
             await video.play();
             const v=await window.recordConcept(chosen,null,video);
             if(v.extension!=="mp4")throw Error("Captioned clips require MP4 support.");
             selectClip("screen",it.Concepts.ID,v.bytes,[chosen.Setup,chosen.Payoff].join(" "));
             u.mode="screen";
           }finally{video.pause()}
         }));
       }
       field(details,"Describe what happens in the clip",u.alt,300,x=>{u.alt=x;ready()},3);
       note(details,only?(it.UseStill?"Circle uses GIPHY’s still frame for this post. Check it in Today before approval.":"The original GIPHY clip stays intact. Check it in Today before approval."):"The selected MP4 replaces the artwork. Your copy and source reply stay intact.");
       const use=button(details,only?"Use this GIPHY meme":card?"Replace video in review":"Add video to review",()=>run("Saving the reviewed clip…",async()=>{
         if(only){
           await call("giphyApply",{Kind:it.Standalone?"card":"format",Allow:true,Data:u.pick.id,Text:u.alt.trim()});
         }else await stage(args,u.pick,u.alt);
         await window.refresh(true);
         window.toast(only?"Saved the GIPHY meme for review.":"Saved the MP4 in Today for review.");
       }),true);
       use.disabled=true;
       const ready=()=>{use.disabled=state.Paused||!!u.busy||!u.alt.trim()||!video.videoWidth||!Number.isFinite(video.duration)};
       video.onloadedmetadata=ready;
       video.onerror=()=>note(details,"This Mac could not play the clip. Choose another video.");
     }
   };
   u.render();
   suggest();
   if(u.mode==="giphy"&&!u.searched&&!u.busy&&!state.Paused)search();
 };
})();
