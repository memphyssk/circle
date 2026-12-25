(() => {
  "use strict";
  // Canvas is the only layout engine. Attachments, previews and exports share
  // these drawing functions and never load a network resource.
  const size=1024, ink="#112E30", cream="#FFF8E9", green="#136451",
    mint="#B3F4CC", amber="#FFB439", coral="#F77455";
  const text=v=>typeof v==="string"?v.trim():"";
  const clamp=n=>Math.max(0,Math.min(1,n));
  const pad=n=>String(n).padStart(2,"0");
  function context(){
    const canvas=document.createElement("canvas");
    canvas.width=canvas.height=size;
    return canvas.getContext("2d",{alpha:false});
  }
  function rect(ctx,x,y,w,h,color,r=0,line=0){
    ctx.beginPath();
    if(r && ctx.roundRect)ctx.roundRect(x,y,w,h,r);
    else ctx.rect(x,y,w,h);
    ctx.fillStyle=color;ctx.fill();
    if(line){ctx.strokeStyle=ink;ctx.lineWidth=line;ctx.stroke()}
  }
  function circle(ctx,x,y,r,color,line=0){
    ctx.beginPath();ctx.arc(x,y,r,0,Math.PI*2);ctx.fillStyle=color;ctx.fill();
    if(line){ctx.strokeStyle=ink;ctx.lineWidth=line;ctx.stroke()}
  }
  function path(ctx,svg,color,width=0,stroke=ink){
    const p=new Path2D(svg);
    if(color){ctx.fillStyle=color;ctx.fill(p)}
    if(width){ctx.strokeStyle=stroke;ctx.lineWidth=width;ctx.stroke(p)}
  }
  function font(ctx,px,bold){
    ctx.font=(bold?"bold ":"")+px+"px 'Helvetica Neue', Arial, sans-serif";
  }
  function line(ctx,s,x,y,px,color,bold=true,align="left"){
    font(ctx,px,bold);ctx.fillStyle=color;ctx.textAlign=align;
    ctx.fillText(s,x,y);
  }
  // Preserve every word. Reject drafts that would require unreadably small
  // type, instead of silently cropping a disclaimer or altering a figure.
  function block(ctx,s,x,y,w,h,hi,lo,color,bold=true,align="left",vertical="middle"){
    const words=text(s).split(/\s+/);
    if(!words[0])return;
    for(let px=hi;px>=lo;px-=1){
      font(ctx,px,bold);
      const rows=[];let row="";
      for(const word of words){
        const next=row?row+" "+word:word;
        if(ctx.measureText(next).width<=w){row=next;continue}
        if(row)rows.push(row);
        row="";
        for(const ch of word){
          if(ctx.measureText(row+ch).width>w){rows.push(row);row=""}
          row+=ch;
        }
      }
      if(row)rows.push(row);
      const step=px*(bold?1.13:1.21),height=rows.length*step;
      if(height>h)continue;
      const start=y+px*.85+(vertical==="middle"?(h-height)/2:vertical==="bottom"?h-height:0);
      rows.forEach((r,i)=>line(ctx,r,align==="center"?x+w/2:x,start+i*step,px,color,bold,align));
      return;
    }
    throw Error("This text is too long to fit at a readable size. Shorten it and try again.");
  }
  function face(ctx){
    // A deliberately unimpressed desktop robot, holding its third coffee.
    ctx.save();
    ctx.translate(512,516);ctx.lineJoin=ctx.lineCap="round";
    const disk="#B5E4D7";
    circle(ctx,-34,12,257,disk);
    for(let i=0;i<16;i++){
      circle(ctx,258+i%4*21,-150+Math.floor(i/4)*21,4,green);
      circle(ctx,-357+i%4*21,63+Math.floor(i/4)*21,4,green);
    }
    path(ctx,"M-370 -117 l10 -36 10 36 35 10 -35 10 -10 36 -10 -36 -35 -10Z",amber,6);
    path(ctx,"M273 45 l6 -21 7 21 21 7 -21 7 -7 22 -6 -22 -22 -7Z",cream,5);
    path(ctx,"M-170 221 Q-152 93 -71 85 L43 85 Q126 85 146 221Z",coral,10);
    rect(ctx,-48,80,83,48,amber,12,8);
    ctx.save();ctx.rotate(-.07);ctx.translate(-18,-15);
    path(ctx,"M-45 -101 L-45 -137 L-83 -171",null,10);
    circle(ctx,-83,-171,21,coral,9);
    rect(ctx,-211,-45,407,96,amber,27,10);
    rect(ctx,-181,-105,358,218,cream,54,10);
    rect(ctx,-151,-71,299,148,ink,36);
    for(const x of [-72,70]){
      circle(ctx,x,7,31,mint);
      circle(ctx,x+14,10,13,ink);
      rect(ctx,x-35,-39,70,38,ink);
      rect(ctx,x-36,-6,71,7,mint,3);
    }
    path(ctx,"M-21 45 Q0 39 19 49",null,7,mint);
    for(let i=0;i<3;i++)rect(ctx,-77+i*16,84,8,13,ink,4);
    ctx.restore();
    path(ctx,"M-220 -205 Q-267 -220 -249 -236 Q-232 -254 -208 -232 Q-214 -257 -189 -253 Q-169 -245 -185 -226 L-208 -206",null,7);
    path(ctx,"M-160 218 L-268 218 Q-299 218 -302 198 L-333 99 Q-337 84 -320 84 L-118 84 Q-104 84 -100 104 L-70 217",green,10);
    path(ctx,"M-222 137 Q-194 119 -177 148 Q-165 176 -195 180 Q-217 183 -228 158Z",mint);
    rect(ctx,-300,198,301,23,mint,10,7);
    path(ctx,"M251 134 C349 89 347 221 254 195",null,33);
    path(ctx,"M251 134 C349 89 347 221 254 195",null,15,amber);
    rect(ctx,131,106,149,115,amber,27,9);
    path(ctx,"M171 80 C198 58 142 41 174 13 M216 79 C244 50 190 23 218 -6",null,8,green);
    path(ctx,"M192 140 Q206 125 215 142 Q230 125 240 144 Q241 160 216 178 Q190 162 192 140Z",coral,5);
    path(ctx,"M-389 222 H381",null,11);
    ctx.restore();
  }
  function meme(ctx,m){
    if(!text(m.Title)||!text(m.Caption))throw Error("Add a setup and a punchline for this meme.");
    rect(ctx,0,0,size,size,cream);
    face(ctx);
    block(ctx,m.Title,53,28,918,216,82,35,ink,true,"center");
    rect(ctx,0,784,size,240,ink);
    block(ctx,m.Caption,54,807,916,195,72,32,mint,true,"center");
  }
  function chart(ctx,m){
    const points=m.Chart;
    if(!Array.isArray(points)||points.length<1||points.length>7||!text(m.Title)||!text(m.Source)||!text(m.Unit))
      throw Error("A chart needs a source, unit and one to seven observed values.");
    if(points.some(p=>!text(p?.Label)||!Number.isSafeInteger(p.Value)||p.Value<0))
      throw Error("Chart labels need measured, non-negative whole counts.");
    const max=Math.max(...points.map(p=>p.Value));
    if(max===0)throw Error("No observed activity yet. Try another source.");
    rect(ctx,0,0,size,size,cream);
    rect(ctx,0,0,size,10,green);
    rect(ctx,64,48,16,33,green,4);
    block(ctx,text(m.Unit).toUpperCase(),95,44,850,42,29,22,green);
    block(ctx,m.Title,64,103,896,160,71,30,ink);
    const pitch=Math.min(192,602/points.length),start=275+(602-pitch*points.length)/2;
    const values=points.map(p=>p.Value.toLocaleString("en-US"));
    font(ctx,34,true);
    const numberWidth=Math.max(80,...values.map(v=>ctx.measureText(v).width))+12;
    for(const [i,p] of points.entries()){
      const y=start+pitch*i+pitch/2;
      const h=Math.min(pitch*.46,64),w=896-numberWidth-317;
      block(ctx,p.Label,64,y-pitch*.43,287,pitch*.86,34,20,ink);
      rect(ctx,367,y-h/2,w,h,"#E8E7DB");
      rect(ctx,367,y-h/2,w*p.Value/max,h,p.Value===max?green:"#70B596");
      line(ctx,values[i],960,y+11,34,ink,true,"right");
    }
    rect(ctx,64,896,896,2,"#D3D6C9");
    block(ctx,"Source · "+m.Source,64,911,896,80,31,20,green,false);
  }
  function petals(ctx,i,t,fill,center){
    ctx.save();
    ctx.translate(835,164);
    ctx.rotate(i*.6+t*.52);
    const count=[8,12,9][i%3];
    for(let k=0;k<count;k++){
      ctx.rotate(2*Math.PI/count);
      const reach=105+11*Math.sin(t*2*Math.PI+i+k*.45);
      rect(ctx,-14,22,28,reach,fill,14);
    }
    circle(ctx,0,0,49,center);
    circle(ctx,0,0,21,fill);
    ctx.restore();
  }
  function slide(ctx,m,i,t){
    const s=m.Slides[i],n=m.Slides.length;
    const [bg,fg,accent,hub]=[[ink,cream,mint,coral],[cream,ink,coral,amber],[mint,ink,green,amber],["#573753",cream,amber,coral]][i%4];
    rect(ctx,0,0,size,size,bg);
    petals(ctx,i,t,accent,hub);
    line(ctx,pad(i+1)+" / "+pad(n),70,106,37,fg);
    if(m.Source)block(ctx,m.Source,70,130,590,117,31,20,fg,false,"left","top");
    const body=text(s.Body);
    const video=m.Format==="video";
    const enter=video&&i>0?1-Math.pow(1-clamp(t*8),3):1;
    ctx.save();
    ctx.translate(0,(1-enter)*34);ctx.globalAlpha=.25+.75*enter;
    block(ctx,s.Title,66,301,892,body?277:537,body?93:115,38,fg,true,"left",body?"bottom":"middle");
    if(body)block(ctx,body,72,611,880,275,51,28,fg,false,"left","top");
    ctx.restore();
    const space=10,w=(880-(n-1)*space)/n;
    for(let j=0;j<n;j++){
      const x=72+(w+space)*j;
      ctx.globalAlpha=.22;rect(ctx,x,953,w,10,fg,5);
      ctx.globalAlpha=1;
      if(j<=i)rect(ctx,x,953,w*(video&&j===i?t:1),10,fg,5);
    }
  }
  function check(m){
    if(!m||!["carousel","video","meme","chart"].includes(m.Format))throw Error("Choose a media format.");
    if(["carousel","video"].includes(m.Format)&&(!Array.isArray(m.Slides)||!m.Slides.length||m.Slides.length>10||m.Slides.some(s=>!text(s?.Title))))
      throw Error("Add one to ten slides with a title on every page.");
  }
  function art(ctx,m,i=0,t=0){
    if(m.Format==="meme")meme(ctx,m);
    else if(m.Format==="chart")chart(ctx,m);
    else slide(ctx,m,i,t);
  }
  function data(ctx,type="image/png"){
    const url=ctx.canvas.toDataURL(type,.95);
    if(!url.startsWith("data:"+type+";base64,"))throw Error("Your Mac could not encode this image.");
    return url;
  }
  window.mediaPNG=async media=>{
    check(media);
    if(!["chart","meme"].includes(media.Format))throw Error("Export this format from its preview.");
    const ctx=context();art(ctx,media);
    return data(ctx);
  };
  // Small, self-contained PDF 1.4 document. Each square JPEG is placed at
  // 144 dpi. Offsets count binary bytes, including the embedded image streams.
  function documentPDF(m){
    const pieces=[],offsets=[0];
    let cursor=0;
    function append(s){
      const bytes=Uint8Array.from(s,c=>c.charCodeAt(0));
      pieces.push(bytes);cursor+=bytes.byteLength;
    }
    function object(id,content){
      offsets[id]=cursor;
      append(id+" 0 obj\n"+content+"\nendobj\n");
    }
    append("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n");
    const n=m.Slides.length,ctx=context();
    object(1,"<< /Type /Catalog /Pages 2 0 R >>");
    object(2,"<< /Type /Pages /Count "+n+" /Kids [ "+m.Slides.map((_,i)=>(3+i*3)+" 0 R").join(" ")+" ] >>");
    for(let i=0;i<n;i++){
      const page=3+i*3;
      art(ctx,m,i);
      const jpeg=atob(data(ctx,"image/jpeg").split(",")[1]);
      const draw="q 512 0 0 512 0 0 cm /Picture Do Q";
      object(page,"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 512 512] /Resources << /XObject << /Picture "+(page+1)+" 0 R >> >> /Contents "+(page+2)+" 0 R >>");
      object(page+1,"<< /Type /XObject /Subtype /Image /ColorSpace /DeviceRGB /BitsPerComponent 8 /Width 1024 /Height 1024 /Filter /DCTDecode /Length "+jpeg.length+" >>\nstream\n"+jpeg+"\nendstream");
      object(page+2,"<< /Length "+draw.length+" >>\nstream\n"+draw+"\nendstream");
    }
    const start=cursor;
    append("xref\n0 "+offsets.length+"\n0000000000 65535 f \n");
    for(const offset of offsets.slice(1))append(String(offset).padStart(10,"0")+" 00000 n \n");
    append("trailer\n<< /Size "+offsets.length+" /Root 1 0 R >>\nstartxref\n"+start+"\n%%EOF\n");
    return new Blob(pieces,{type:"application/pdf"});
  }
  function asBase64(blob){
    return new Promise((resolve,reject)=>{
      const reader=new FileReader();
      reader.onerror=()=>reject(Error("Could not read the exported file."));
      reader.onload=()=>resolve(reader.result.split(",")[1]);
      reader.readAsDataURL(blob);
    });
  }

  // A single timeline drives both the preview and the recorded frames. Hold
  // wordier scenes longer while keeping the sequence short.
  function timeline(m){
    const cuts=[0];
    for(const scene of m.Slides){
      const words=(scene.Title+" "+text(scene.Body)).split(/\s+/).length;
      cuts.push(cuts[cuts.length-1]+Math.min(8,Math.max(3,Math.ceil(words/3.6))));
    }
    const duration=cuts[cuts.length-1];
    return {duration,cuts,draw(ctx,seconds){
      let i=0;
      while(i<cuts.length-2 && seconds>=cuts[i+1])i++;
      art(ctx,m,i,clamp((seconds-cuts[i])/(cuts[i+1]-cuts[i])));return i;
    }};
  }
  function codec(canvas){
    if(typeof canvas.captureStream!=="function" || typeof MediaRecorder==="undefined")return "";
    return ["video/mp4;codecs=avc1.4D4028","video/mp4;codecs=avc1","video/mp4","video/webm;codecs=vp8","video/webm"]
      .find(type=>MediaRecorder.isTypeSupported(type))||"";
  }
  let recording=false;
  window.recordConcept=(idea,progress,clip)=>record(null,progress,window.conceptTimeline(idea,clip));
  async function record(m,progress,custom){
    if(recording)throw Error("A video is already recording. Wait for it to finish.");
    const ctx=context(),plan=custom||timeline(m),mimeType=codec(ctx.canvas);
    if(!mimeType)throw Error("This WebView cannot record video. Try exporting the slides as a PDF.");
    const interrupted="Keep Circle visible while exporting the entire video and try again.";
    if(document.hidden)throw Error(interrupted);
    // Preflight every scene, including the final frame of a long title.
    if(custom)plan.draw(ctx,plan.duration);
    else m.Slides.forEach((_,i)=>art(ctx,m,i,1));
    plan.draw(ctx,0);
    const stream=ctx.canvas.captureStream(24);
    recording=true;
    let recorder,timer,watchdog,onVisibility;
    try{
      const bps=Math.min(3500000,Math.floor(6*1024*1024*8/plan.duration));
      recorder=new MediaRecorder(stream,{mimeType,videoBitsPerSecond:bps});
      const chunks=[];
      await new Promise((resolve,reject)=>{
        let finished=false;
        recorder.ondataavailable=e=>{if(e.data.size)chunks.push(e.data)};
        recorder.onerror=()=>reject(Error("Your Mac could not finish encoding the video."));
        recorder.onstop=()=>finished&&chunks.length?resolve():reject(Error("The video ended early. Please try again."));
        onVisibility=()=>{if(document.hidden)reject(Error(interrupted))};
        document.addEventListener("visibilitychange",onVisibility);
        watchdog=setTimeout(()=>reject(Error(interrupted)),plan.duration*1000+12000);
        recorder.start();
        const start=performance.now();
        let last=start;
        function draw(){
          try{
            const now=performance.now(),t=Math.min((now-start)/1000,plan.duration);
            if(now-last>1200)throw Error(interrupted);
            last=now;
            plan.draw(ctx,t);
            progress?.(t,plan.duration);
            if(t>=plan.duration){
              finished=true;
              timer=setTimeout(()=>recorder.stop(),135);
            }else timer=setTimeout(draw,1000/24);
          }catch(e){reject(e)}
        }
        draw();
      });
      const type=(chunks[0].type||recorder.mimeType||mimeType).split(";")[0];
      const blob=new Blob(chunks,{type});
      if(blob.size<1024||blob.size>12*1024*1024)throw Error("This video did not fit the export limit. Try a shorter script.");
      return {bytes:await asBase64(blob),extension:type==="video/mp4"?"mp4":"webm"};
    }finally{
      clearTimeout(timer);clearTimeout(watchdog);
      if(onVisibility)document.removeEventListener("visibilitychange",onVisibility);
      if(recorder?.state==="recording")recorder.stop();
      stream.getTracks().forEach(track=>track.stop());
      recording=false;
    }
  }
  const slideText=s=>[text(s.Title),text(s.Body)].filter(Boolean).join(" ");
  function describe(m){
    if(m.Format==="chart")return [m.Title,m.Unit,...m.Chart.map(p=>p.Label+" "+p.Value),m.Source].join(" · ");
    if(m.Format==="meme")return m.Title+" A skeptical robot with coffee and a laptop. "+m.Caption;
    return m.Slides.map(slideText).join(" ");
  }
  function filename(m){
    return text(m.Title).toLowerCase().replace(/[^a-z0-9]+/g,"-").slice(0,64).replace(/^-|-$/g,"")||"circle-"+m.Format;
  }
  function copy(m){
    const clone=JSON.parse(JSON.stringify(m??null));
    check(clone);
    return clone;
  }
  window.mediaForChrome=async (media,network="",progress)=>{
    const m=copy(media);
    if(!["","linkedin","x"].includes(network))throw Error("Choose LinkedIn or X.");
    const base=filename(m),Title=(text(m.Title)||text(m.Slides?.[0]?.Title)).replace(/\s+/g," ");
    const Assets=[];
    const asset=(name,bytes,alt)=>{
      // The bridge accepts 300 Unicode code points for an attachment.
      const compact=text(alt).replace(/\s+/g," ");
      const runes=Array.from(compact);
      const Alt=runes.length>300?runes.slice(0,299).join("").trimEnd()+"…":compact;
      Assets.push({Name:name,Base64:bytes,Alt});
    };
    let Kind;
    if(m.Format==="carousel" && network==="x"){
      if(m.Slides.length<2||m.Slides.length>4)throw Error("Use two to four slides for an X gallery.");
      Kind="gallery";
      const ctx=context();
      for(const [i,s] of m.Slides.entries()){
        art(ctx,m,i);
        asset(base+"-"+pad(i+1)+".png",data(ctx).split(",")[1],slideText(s));
      }
    }else if(m.Format==="carousel"){
      Kind="document";
      asset(base+".pdf",await asBase64(documentPDF(m)),describe(m));
    }else if(m.Format==="video"){
      Kind="video";
      const video=await record(m,progress);
      asset(base+"."+video.extension,video.bytes,describe(m));
    }else{
      Kind="image";
      asset(base+".png",(await window.mediaPNG(m)).split(",")[1],describe(m));
    }
    return {Kind,Assets,Title};
  };
  function el(root,tag,cls,label){
    const n=document.createElement(tag);
    if(cls)n.className=cls;
    if(label!=null)n.textContent=label;
    root.append(n);
    return n;
  }
  window.renderMedia=(root,media)=>{
    const section=el(root,"section","cm-preview");
    let m;
    const ctx=context();
    try{
      m=copy(media);art(ctx,m);
    }catch(e){
      el(section,"p","cm-failure",e.message);
      return;
    }
    const video=m.Format==="video",multi=video||m.Format==="carousel";
    const plan=video?timeline(m):null;
    const n=multi?m.Slides.length:1;
    const pane=el(section,"div","cm-pane");
    pane.append(ctx.canvas);
    ctx.canvas.setAttribute("role","img");
    const nav=el(section,"div","cm-nav");
    const status=el(section,"small","cm-status");
    const exports=el(section,"div","cm-exports");
    status.setAttribute("role","status");
    let current=0,seconds=0,anim=0,seek,play,prev,next,indicator,position,saving=false;
    const controls=[];
    function button(parent,title,action,primary=false){
      const b=el(parent,"button","btn"+(primary?" primary":""),title);
      b.type="button";
      b.onclick=async()=>{
        if(saving)return;
        status.textContent="";status.classList.remove("cm-failure");
        try{await action()}catch(e){
          stop();status.textContent=e.message||"Media unavailable.";status.classList.add("cm-failure");
        }
      };
      controls.push(b);
      return b;
    }
    function stop(){
      if(anim)cancelAnimationFrame(anim);
      anim=0;
      if(play)play.textContent="Play";
    }
    function refresh(){
      if(multi){
        indicator.textContent=(current+1)+" / "+n;
        prev.disabled=saving||current===0;
        next.disabled=saving||current===n-1;
        ctx.canvas.setAttribute("aria-label",slideText(m.Slides[current]));
      }else ctx.canvas.setAttribute("aria-label",describe(m));
      if(video){
        seek.value=seconds;
        position.textContent=Math.floor(seconds)+"s / "+plan.duration+"s";
      }
    }
    function move(t){
      seconds=t;current=plan.draw(ctx,seconds);
      refresh();
    }
    function page(i){
      stop();
      if(video){move(plan.cuts[i]);return}
      art(ctx,m,i);current=i;refresh();
    }
    if(multi){
      prev=button(nav,"Previous",()=>page(current-1));
      indicator=el(nav,"strong","cm-page");
      next=button(nav,"Next",()=>page(current+1));
    }else el(nav,"small",null,"1024 × 1024 · PNG");
    if(video){
      const bar=el(section,"div","cm-playback");
      nav.before(bar);
      play=button(bar,"Play",()=>{
        if(anim){stop();return}
        if(seconds>=plan.duration)move(0);
        const start=performance.now()-seconds*1000;
        play.textContent="Pause";
        const frame=now=>{
          if(!section.isConnected || document.hidden){stop();return}
          try{
            move(Math.max(0,Math.min((now-start)/1000,plan.duration)));
            if(seconds===plan.duration)stop();
            else anim=requestAnimationFrame(frame);
          }catch(e){stop();status.textContent=e.message}
        };
        anim=requestAnimationFrame(frame);
      });
      seek=el(bar,"input",null);
      seek.type="range";seek.step="0.01";seek.max=plan.duration;
      seek.setAttribute("aria-label","Video position in seconds");
      controls.push(seek);
      seek.oninput=()=>{stop();move(Number(seek.value))};
      position=el(bar,"small",null);
    }
    async function save(kind){
      if(typeof window.circle?.saveMedia!=="function")throw Error("Use Circle on your Mac to save this file.");
      stop();
      saving=true;controls.forEach(b=>b.disabled=true);
      status.textContent="Preparing export…";
      try{
        let file;
        if(kind==="png"){
          const suffix=multi?"-"+pad(current+1):"";
          file={Name:filename(m)+suffix+".png",Base64:data(ctx).split(",")[1]};
        }else{
          const out=await window.mediaForChrome(kind==="pdf"?{...m,Format:"carousel"}:m,"",(t,end)=>{
            status.textContent="Recording · "+Math.round(t*100/end)+"% · Keep Circle visible";
            if(section.isConnected)move(t);
          });
          file=out.Assets[0];
        }
        status.textContent="Choose where to save the file.";
        const saved=await window.circle.saveMedia(file.Name,file.Base64);
        const msg=saved?"Saved "+file.Name:"Save canceled.";
        if(section.isConnected)status.textContent=msg;
        else window.toast?.(msg);
      }finally{
        saving=false;controls.forEach(b=>b.disabled=false);
        refresh();
      }
    }
    if(video){
      const type=codec(ctx.canvas);
      if(type)button(exports,type.startsWith("video/mp4")?"Save MP4":"Save WebM",()=>save("video"),true);
      else status.textContent="This device can export the storyboard only.";
    }
    if(multi)button(exports,video?"Storyboard PDF":"Save PDF",()=>save("pdf"),!video);
    if(!video)button(exports,multi?"Save slide PNG":"Save PNG",()=>save("png"),!multi);
    if(!multi){
      nav.append(exports);
      section.append(status);
    }
    refresh();
  };
})();
