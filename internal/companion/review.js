(() => {
  "use strict";
  const main=document.querySelector("main"), tools=document.querySelector("#tools"), notice=document.querySelector("#notice");
  const names={post:"Post",email:"Email reply",reply:"Reply",comment:"Comment",message:"Message",reaction:"Reaction",invitation:"Invitation"};
  const networks={gmail:"Gmail",linkedin:"LinkedIn",x:"X",threads:"Threads"};
  let epoch=0,expires=0,busy=false,timer,pending;
  const add=(p,t,v,k)=>{
    const n=document.createElement(t);
    if(v!==undefined)n.textContent=v;
    if(k)n.className=k;
    p.append(n);
    return n;
  };
  function message(t="",bad=false){
    notice.textContent=t;notice.hidden=!t;notice.className=bad?"bad":"";
    if(t)window.scrollTo(0,0);
  }
  function clear(){
    epoch++;clearTimeout(timer);
    main.replaceChildren();tools.replaceChildren();
    message();window.scrollTo(0,0);
  }
  function button(p,t,f,k=""){
    const b=add(p,"button",t,k);b.type="button";
    b.onclick=async()=>{
      if(busy||b.disabled)return;
      busy=true;b.disabled=true;message();
      try{await f()}
      catch(e){error(e)}
      finally{b.disabled=false;busy=false}
    };
    return b;
  }
  function error(e){
    if(e.status===401){pair();message(e.message,true);return}
    message(e.message||"Could not connect to Circle.",true);
  }
  async function request(path,body={}){
    let res,out;
    const controller=new AbortController(), limit=setTimeout(()=>controller.abort(),25000);
    try{
      res=await fetch("/"+path,{method:"POST",credentials:"same-origin",cache:"no-store",redirect:"error",
        headers:{"Content-Type":"application/json","X-Circle":"review"},signal:controller.signal,body:JSON.stringify(body)});
      out=await res.json();
    }catch{throw new Error("Connection interrupted. Check Activity on the Mac before repeating any decision.")}
    finally{clearTimeout(limit)}
    if(!res.ok)throw Object.assign(new Error(out.error||"Check your review session on the Mac."),{status:res.status});
    return out;
  }
  function pair(){
    clear();expires=0;pending=null;
    const section=add(main,"section",undefined,"card");
    add(section,"span","PRIVATE REVIEW","caption");
    add(section,"h1","Connect to your Mac");
    add(section,"p","Open Circle on your Mac and start iPhone review. Verify the temporary certificate before entering your code.","note");
    const form=add(section,"form");
    const label=add(form,"label","One-time code");
    const input=add(label,"input");
    input.inputMode="numeric";input.type="password";input.maxLength=11;input.autocomplete="off";input.required=true;input.placeholder="00000 00000";
    const submit=button(form,"Connect",async()=>{
      const Code=input.value.replace(/\s/g,"");input.value="";
      if(!/^\d{10}$/.test(Code))throw new Error("Enter the ten digits shown on your Mac.");
      await request("pair",{Code});
      await resume();
    },"primary");
    form.onsubmit=e=>{e.preventDefault();submit.click()};
  }
  function disconnect(){
    button(tools,"Disconnect",async()=>{
      try{await request("leave")}finally{clear();expires=0;add(main,"p","Review closed here. Check the Mac to confirm disconnection.");}
    },"link");
  }
  async function resume(){
    const version=epoch;
    const status=await request("session");
    if(version!==epoch)return;
    expires=status.expires;
    if(status.connected){await queue();return}
    clear();disconnect();
    const box=add(main,"section",undefined,"card");
    add(box,"h1","Confirm on your Mac");
    add(box,"p","Check that Circle shows these six digits. Select Confirm matching digits on the Mac.");
    add(box,"strong",status.compare,"digits");
    add(box,"small","An approved phone can send live items for 30 minutes.");
    button(box,"Check connection",resume);
    timer=setTimeout(()=>{if(!busy)resume().catch(error)},2500);
  }
  async function queue(note=""){
    const version=epoch;
    const data=await request("review",{Action:"queue"});
    if(version!==epoch)return;
    let revised;
    if(pending){
      const current=data.Day===pending.day&&data.Cards.find(c=>c.ID===pending.id);
      if(!current)pending=null;
      else if(!current.Revising){
        if(current.Rev>pending.rev){
          revised=current.ID;
          note="Revision ready. Review the new version before approving.";
        }else note="Your draft is unchanged. Check Activity on your Mac or try a different direction.";
        pending=null;
      }
    }
    clear();disconnect();message(note);
    const lead=add(main,"div",undefined,"lead");
    add(lead,"h1","Today");
    button(lead,"Refresh",()=>queue(),"link");
    add(main,"small",data.Cards.length+" to review · Paired until "+new Date(expires).toLocaleTimeString([],{hour:"numeric",minute:"2-digit"}));
    if(data.Revising){
      const version=epoch;
      const refresh=async()=>{
        if(version!==epoch)return;
        if(busy||document.hidden){timer=setTimeout(refresh,2000);return}
        busy=true;
        try{await queue()}catch(e){if(version===epoch)error(e)}
        finally{busy=false}
      };
      timer=setTimeout(refresh,2000);
    }
    if(!data.Cards.length)add(main,"p","You’re caught up. See Activity on your Mac for delivery results.","card");
    for(const c of data.Cards){
      const row=button(main,"",()=>show(data,c),"list");
      add(row,"span",networks[c.Channel]+" · "+(c.Channel==="x"&&c.Kind==="comment"?"Reply":names[c.Kind])+" · "+c.When,"caption");
      if(c.Revising){row.disabled=true;add(row,"span","Revising…","caption")}
      else if(c.ID===revised)add(row,"span","Revised · Review again","caption");
      add(row,"strong",c.Title);
      add(row,"small",c.Kind==="post"&&c.Channel!=="threads"?(c.Account||"Account needed"):c.Name);
    }
  }
  function detail(box,title,value) {
    if(!value)return;
    const p=add(box,"div",undefined,"hint");
    add(p,"b",title);p.append(document.createTextNode(value));
  }
  function action(data,c,Action,fields={}){
    return request("review",{Action,Day:data.Day,ID:c.ID,Rev:c.Rev,...fields});
  }
  async function show(data,c){
    clear();const version=epoch;
    button(tools,"All cards",()=>queue(),"link");
    const box=add(main,"article",undefined,"card");
    const post=c.Kind==="post",name=networks[c.Channel];
    const audience=c.Channel==="x"||c.Channel==="threads"?"Account default":post?"Public":c.Kind==="email"?"Gmail":c.Kind==="message"?"Private message":names[c.Kind];
    add(box,"span",name+" · "+audience+" · Revision "+c.Rev,"caption");
    add(box,"h1",(c.NewMail?"New email · Subject · ":"")+c.Title);
    add(box,"small","From "+(c.Channel==="threads"?c.Name:c.Account||"Account not connected")+" · "+c.When);
    if(c.Reason)add(box,"p",c.Reason,"note");
    if(!post){
      detail(box,"To",c.Name+(c.Profile&&c.Profile!==c.Name?"\n"+c.Profile:""));
      detail(box,"Context",c.Target);
    }
    if(c.URL)detail(box,post||c.NewMail?"Source":"Original",c.URL);
    add(box,"div",c.Body,"preview");
    if(c.Referral){
      const r=c.Referral;
      detail(box,"Recommending @"+r.Name,[r.Why,r.Profile,r.Source!==r.Profile?r.Source:""].filter(Boolean).join("\n"));
    }
    if(c.MentionURL)detail(box,"Mention",c.MentionName+" · "+c.MentionURL);
    let image;
    if(c.Image){image=add(box,"img");image.alt=c.Alt;add(box,"small",c.Alt)}
    for(const [i,body] of (c.Thread||[]).entries()){
      const p=add(box,"div",undefined,"thread");
      add(p,"small","Thread · Post "+(i+2));add(p,"div",body,"preview");
    }
    if(c.Comment)detail(box,c.Channel==="x"?"Your source reply":"Your first comment",c.Comment);
    add(box,"p",c.Scheduled?"Approval schedules this item for "+c.When+".":"Live approval can send this item immediately.","alert");
    const controls=add(main,"div",undefined,"actions");
    const commit=async (op,fields,note)=>{
      for(const b of main.querySelectorAll("button"))b.disabled=true;
      try{
        await action(data,c,op,fields);
        if(version!==epoch)return;
        if(op==="revise")pending={day:data.Day,id:c.ID,rev:c.Rev};
        await queue(note);
      }catch(e){
        if(version===epoch){
          clear();button(tools,"Refresh",()=>queue(),"link");add(main,"p","Return to the queue to check the latest revision.","note");
        }
        throw e;
      }
    };
    button(controls,"Deny",()=>commit("deny",{},"Denied."),"deny");
    button(controls,"Adjust",()=>{
      controls.hidden=true;
      const edit=add(main,"div",undefined,"card");
      add(edit,"h2","What should change?");
      const label=add(edit,"label","Instructions");
      const fb=add(label,"textarea");
      fb.rows=4;fb.maxLength=1500;fb.autocomplete="off";
      fb.placeholder=c.Kind==="reaction"?"Use Insightful instead.":post?"Make it more playful and turn it into a LinkedIn post.":"Lead with a personal question and keep it short.";
      add(edit,"small","Type your direction or tap the microphone on your iPhone keyboard.");
      if(!data.Cloud)add(edit,"small","Connect a writer on your Mac for creative changes. Simple directions like shortening a draft work offline.");
      const submit=button(edit,"Request revision",async()=>{
        const Feedback=fb.value.trim();
        if(!Feedback)return;
        await commit("revise",{Feedback},"");
      },"primary");
      submit.disabled=true;
      fb.oninput=()=>{submit.disabled=!fb.value.trim()};
      button(edit,"Cancel",()=>{edit.remove();controls.hidden=false},"link");
      fb.focus();edit.scrollIntoView({block:"start"});
    });
    const approve=button(controls,"Approve",()=>commit("approve",{},"Approved. Your Mac will verify delivery."),"primary");
    approve.disabled=!c.Account||(post&&c.Channel!=="threads");
    if(image){
      const src=await action(data,c,"image");
      if(version!==epoch)return;
      if(typeof src!=="string"||!src.startsWith("data:image/png;base64,"))throw new Error("Review the attachment on your Mac.");
      image.src=src;
      await image.decode();
      if(version===epoch)approve.disabled=!c.Account;
    }
  }
  setInterval(()=>{
    if(expires && Date.now()>=expires){clear();expires=0;add(main,"p","Review expired. Start a new session on your Mac.");}
  },1000);
  let heartbeat=false;
  setInterval(async()=>{
    if(heartbeat||busy||!expires||document.hidden)return;
    heartbeat=true;
    const version=epoch;
    try{await request("session")}
    catch{if(version===epoch&&!busy){clear();expires=0;add(main,"p","Your Mac is unavailable. Refresh this page to check the connection.","note")}}
    finally{heartbeat=false}
  },12000);
  window.addEventListener("pagehide",()=>{clear();expires=0});
  window.addEventListener("pageshow",ev=>{if(ev.persisted)resume().catch(error)});
  resume().catch(e=>e.status===401?pair():error(e));
})();
