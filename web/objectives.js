(() => {
 "use strict";
 const opened = new Set();
 const add = (parent,tag,cls,text) => {
  const el=document.createElement(tag);
  if(cls)el.className=cls;
  if(text!=null)el.textContent=text;
  parent.append(el);
  return el;
 };
 const link=(p,label,fn)=>{
  const b=add(p,"button","link",label);
  b.type="button";
  b.onclick=fn;
  return b;
 };
 const fmt=number=>Number(number).toLocaleString("en-US");
 const date=day=>new Date(day+"T12:00:00").toLocaleDateString("en-US",{month:"short",day:"numeric"});
 const lead=m=>m.Initiatives?.find(g=>g.ID===m.Objectives.Lead);
 window.renderDailyStrategy=(root,s)=>{
  root.replaceChildren(); const m=s.Mission,v=m?.Objectives;
  if(!v || !m.Ready || !m.Enabled || !v.Lead || s.Paused)return;
  const goal=lead(m);
  if(!goal)return;
  const row=add(root,"div","obj-brief");
  add(row,"strong","",goal.Name);
  const progress=fmt(goal.Current)+" / "+fmt(goal.Target)+" "+goal.Unit+" this month";
  add(row,"span","",progress).title=progress;
  link(row,"Weekly review",()=>{opened.add(s.Live);window.go("agent")});
 };

 function weekly(parent,m,s){
  const v=m.Objectives;
  const report=add(parent,"div","obj-report");
  const line=add(report,"div","obj-line");
  add(line,"strong","","Weekly review");
  add(line,"span","",date(v.Start)+" – "+date(v.Through)+" · vs. previous 7 days");
  const grid=add(report,"div","obj-metrics");
  const metric=(key,label,coverage="")=>{
   const box=add(grid,"div");
   const n=v.Last[key],prev=v.Prior[key];
   const measured=!coverage||v.Last[coverage];
   const comparable=measured&&(!coverage||v.Prior[coverage]);
   add(box,"small","",label);
   const result=add(box,"strong","",measured?fmt(n):"—");
   if(comparable)add(result,"span","",n===prev?"same":(n>prev?"+":"−")+fmt(Math.abs(n-prev)));
   if(coverage)box.title=fmt(v.Last[coverage])+" posts measured this period, "+fmt(v.Prior[coverage])+" previously";
  };
  metric("Respondents","People responding");
  metric("Reciprocal","Two-way conversations");
  metric("NewPeople","New correspondents");
  metric("Business","Business signals");
  if(v.Last.LinkedInMeasured||v.Prior.LinkedInMeasured)metric("LinkedInImpressions","LinkedIn impressions","LinkedInMeasured");
  if(v.Last.XMeasured||v.Prior.XMeasured)metric("XViews","X views","XMeasured");
  if(v.Last.ThreadsPublished||v.Prior.ThreadsPublished)metric("ThreadsPublished","Threads posts published");
  const d=v.Decisions;
  if(d.AsIs+d.Edited+d.Denied)add(report,"p","",fmt(d.AsIs)+" approved as written · "+fmt(d.Edited)+" approved after changes · "+fmt(d.Denied)+" declined");
  const names=(label,list)=>{
   if(!list?.length)return;
   const line=add(report,"p");
   add(line,"b","",label+" · ");
   add(line,"span","",list.join(", "));
  };
  names("New two-way exchanges",v.Stronger);
  names("Quiet after a two-way exchange",v.Quiet);
  const lessons=[];
  if(v.Adaptive&&v.Learning?.length)lessons.push(v.Learning.join(" · "));
  for(const data of m.Portfolio||[]){
   const channel=data.Network==="threads"?"Threads":data.Network==="x"?"X":"LinkedIn";
   if(v.Adaptive)for(const item of data.Adjustments||[])lessons.push(channel+" · "+item);
   const voice=data.Network==="x"?s.XVoice:s.Voice;
   if(voice?.Preferences?.length)lessons.push(channel+" · "+voice.Preferences.map(i=>i.Label+" ("+i.Count+" edits)").join(" · "));
  }
  if(lessons.length){
   add(report,"strong","obj-learn","What changed");
   const list=add(report,"ul");
   for(const item of lessons)add(list,"li","",item);
  }
  if(v.Next)add(report,"p","obj-next",v.Next);
  const nav=add(report,"div","obj-links");
  for(const [label,page] of [["Targets and experiments","mission"],["Relationships","relations"],["Writing profile","interview"]]){
   link(nav,label,()=>window.go(page));
  }
 }
 window.renderObjectives=(parent,s)=>{
  parent.replaceChildren(); const m=s.Mission,v=m?.Objectives;
  if(!v||!m.Ready)return;
  const box=add(parent,"section","obj-box");
  const update=async(method,params,input)=>{
   input.disabled=true;
   const ok=await window.act(method,{Rev:m.Rev,...params});
   if(!ok&&input.isConnected)await window.refresh(true);
  };
  const row=add(box,"div","obj-controls");
  if(!m.Enabled){
   add(row,"span","","Strategy paused");
   link(row,"Resume strategy",()=>window.act("missionEnabled",{Rev:m.Rev,Allow:true}));
   return;
  }
  const select=(label,options,value,method,key)=>{
   const wrap=add(row,"label");
   add(wrap,"span","",label);
   const input=add(wrap,"select");
   for(const item of options)add(input,"option","",item.Name).value=item.ID;
   input.value=value;
   input.onchange=()=>update(method,{[key]:input.value},input);
  };
  const choices=(m.Initiatives||[]).filter(g=>g.State==="active");
  select("First priority",[{ID:"",Name:"Auto"+(lead(m)?" · "+lead(m).Name:"")},...choices],v.Primary,"missionObjective","ID");
  select("Weekly series",v.Options,v.Series,"missionSeries","Kind");
  const adaptive=add(row,"label","obj-check");
  const check=add(adaptive,"input");
  check.type="checkbox";
  check.checked=v.Adaptive;
  check.onchange=()=>update("missionAdaptive",{Allow:check.checked},check);
  add(adaptive,"span","","Adaptive planning");
  const toggle=link(row,"Weekly review",()=>{
   if(opened.has(s.Live))opened.delete(s.Live);else opened.add(s.Live);
   render();
  });
  const detail=add(box,"div","obj-detail");
  function render(){
   detail.replaceChildren();
   const on=opened.has(s.Live);
   toggle.setAttribute("aria-expanded",String(on));
   if(!on)return;
   const series=v.Options.find(x=>x.ID===v.Series);
   const desc=series?.Prompt || (v.Series==="none"?"":"Circle chooses a weekly format from the content mix and your goals.");
   if(desc)add(detail,"p","obj-caption",desc);
   add(detail,"p","obj-caption",v.Adaptive?"Review choices and measured post response over 28 days help rank new ideas.":"Planning follows your publishing targets without adjusting them for reviews or response.");
   weekly(detail,m,s);
  }
  render();
 };
})();
