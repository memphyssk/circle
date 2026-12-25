// Contact preferences and identity corrections are explicit, independent
// operations. Never guess that two people are the same from their names.
(() => {
  "use strict";
  const html = value => String(value ?? "").replace(/[&<>"']/g, c =>
    ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[c]);
  const channelFields = [
    ["linkedin","LinkedIn","Profile"], ["x","X","XProfile"], ["email","Email","Email"]
  ];
  const channels = p => channelFields.filter(([,,field]) => p[field]);
  const channelList = p => channels(p).map(([,label,field]) => label+" · "+p[field]).join("\n");
  // A matching display name is only a review hint. Ignore common single
  // tokens and ambiguous groups with more than one record on any channel.
  const fullName = p => {
    const name = String(p.Name||"").normalize("NFKC").trim().toLowerCase().replace(/\s+/gu," ");
    return name.split(" ").filter(w=>/\p{L}/u.test(w)).length>=2 ? name : "";
  };
  const suggestions = (p,s) => {
    const name=fullName(p);
    if(!name)return [];
    const group=s.People.filter(o=>fullName(o)===name&&channels(o).length);
    return compatible(group)?group.filter(o=>p.ID!==o.ID):[];
  };
  function compatible(group){
    if(group.length<2||group.length>3)return false;
    const keys=group.flatMap(o=>channels(o).map(([key])=>key));
    return new Set(keys).size===keys.length
  }
  window.contactMatches = s => {
    const groups=new Map();
    for(const person of s.People||[]){
      const name=fullName(person);
      if(!name||!channels(person).length)continue;
      if(!groups.has(name))groups.set(name,[]);
      groups.get(name).push(person)
    }
    const matches=[...groups.values()].filter(compatible);
    if(!matches.length)return "";
    const rows=matches.sort((a,b)=>Number(b.some(p=>p.Star))-Number(a.some(p=>p.Star))||
      a[0].Name.localeCompare(b[0].Name)).slice(0,12).map(group=>{
        const owner=group.find(p=>p.Star)||group[0];
        const labels=group.flatMap(p=>channels(p).map(([,label])=>label));
        return '<button type="button" class="cc-candidate" data-a="person" data-val="'+html(owner.ID)+'">'+
          '<strong>'+html(owner.Name)+'</strong><span>'+labels.join(" · ")+'</span></button>'
      });
    return '<details class="cc-review"><summary>Possible matches across channels · '+matches.length+'</summary>'+
      '<p class="sub">These records share a full name. Open a contact and choose Merge contacts to compare profiles.'+
      (matches.length>rows.length?' Showing the first '+rows.length+'.':'')+'</p>'+rows.join("")+'</details>';
  };
  const choices = (p, s) => (s.People || []).filter(other => other.ID !== p.ID &&
    channels(other).length && !channels(p).some(([,,field]) => other[field]))
    .sort((a,b) => a.Name.localeCompare(b.Name));
  const starOptions = (p,network) => {
    const rows = channels(p), history = p.LinkedOrigin?.Parts;
    const others = rows.filter(([key]) => key !== network);
    const removed = rows.find(([key]) => key === network);
    const wasStar = !!history?.[network]?.Star;
    const otherStar = others.some(([key]) => history?.[key]?.Star);
    const selected = wasStar ? (otherStar ? "both" : "detached") : "kept";
    return [["kept",others.map(([,label]) => label).join(" and ")],
      ["detached",removed[1]], ["both","Both contacts"]].map(([key,label]) =>
      '<option value="'+key+'"'+(selected===key?" selected":"")+'>'+html(label)+'</option>'
    ).join("");
  };
  const intervals = [0, 7, 14, 30, 60, 90, 180, 365];
  const interval = n => n ? "Every " + n + " days" : "Off";

  window.contactOptions = (p,s) => {
    if (!p?.ID) return "";
    const options = choices(p,s);
    const matches = suggestions(p,s);
    const option = o=>'<option value="'+html(o.ID)+'">'+html(o.Name+" · "+channels(o).map(([,,field])=>o[field]).join(" · "))+'</option>';
    const labels = matches.length ? '<optgroup label="Same full name">'+matches.map(option).join("")+'</optgroup>'+
      '<optgroup label="Other contacts">'+options.filter(o=>!matches.includes(o)).map(option).join("")+'</optgroup>' : options.map(option).join("");
    const rows = channels(p), linked = rows.length > 1;
    const days = Number(p.Cadence) || 0;
    const touched = p.LastTouch ? new Date(p.LastTouch).toLocaleDateString("en-US",
      {month:"short",day:"numeric",year:"numeric"}) : "";
    const summary = p.Muted ? "Muted" : days ? interval(days) : "Off";
    const selector = '<label class="field">Suggest a LinkedIn check-in<select id="cc-days">' +
      [...new Set([...intervals,days])].sort((a,b)=>a-b).map(n =>
        '<option value="'+n+'"'+(n===days?" selected":"")+'>'+interval(n)+'</option>'
      ).join("")+'</select></label>';
    const other = options.length ? '<label class="field">Choose a second record for this person'+
      '<select id="cc-other"><option value="">Select a contact…</option>'+
      labels+
      '</select></label><div class="cc-match" id="cc-match" hidden></div>'+
      '<button type="button" class="btn" id="cc-merge" disabled>Merge contacts</button>' :
      '<p class="sub">There are no other records with separate channels. You can merge one LinkedIn profile, one X profile and one email address.</p>';
    const split = linked ? '<label class="field">Move to a separate contact<select id="cc-channel">'+
      rows.map(([key,label,field],i)=>'<option value="'+key+'"'+(i===rows.length-1?" selected":"")+'>'+html(label+" · "+p[field])+'</option>').join("")+
      '</select></label>'+
      (p.Star ? '<label class="field">Keep the Tier 1 star on<select id="cc-star">'+starOptions(p,rows.at(-1)[0])+'</select></label>' : "")+
      '<p class="sub">Each profile keeps its visit history. A mute stays on both contacts.</p>'+
      '<button class="btn" type="button" id="cc-split">Split contact</button>' : "";
    return '<section class="contact-settings">'+
      '<details><summary>Stay in touch <span>'+html(summary)+'</span></summary>'+
      (p.Profile ? selector+
        '<p class="sub">'+(touched?"Last conversation action confirmed on "+html(touched)+". ":"The first interval starts when you save. ")+
        'Circle proposes a LinkedIn message only when there’s a shared public topic or a note to guide it. After two declines or a sent check-in, Circle waits an extra interval unless you reconnect sooner.</p>' :
        '<p class="sub">'+(touched?"Last conversation action confirmed on "+html(touched)+". ":"")+
          (p.XProfile?"Star this contact for daily X profile checks. ":"")+'Link a LinkedIn profile to enable private check-ins.</p>')+
      '<label class="cc-mute"><input type="checkbox" id="cc-muted"'+(p.Muted?" checked":"")+'>Mute outreach and mentions</label>'+
      '<p class="sub">Muting clears pending outreach and related approvals on every linked channel.</p>'+
      '<button class="btn" type="button" id="cc-preferences" disabled>Save preferences</button></details>'+
      (rows.length<3?'<details><summary>Merge contacts'+(matches.length?'<span>Possible match · '+matches.length+'</span>':'')+'</summary>'+other+'</details>':"")+
      (linked?'<details><summary>Split contact</summary>'+split+'</details>':"")+'</section>';
  };

  window.bindContactOptions = (p, s) => {
    const modal = document.getElementById("modal");
    if (!p?.ID || !modal?.querySelector(".contact-settings")) return;
    const find = id => modal.querySelector("#cc-" + id);
    const mute = find("muted"), days = find("days"), target = find("other");
    const save = find("preferences"), merge = find("merge"), split = find("split");
    const dirty = () => mute.checked !== !!p.Muted || Number(days?.value || 0) !== (p.Cadence || 0);
    const buttons = [save,merge,split].filter(Boolean);
    const changed = () => {save.disabled = !dirty();};
    const fields = ["name","email","profile","xprofile","note"].map(id=>modal.querySelector("#"+id)).filter(Boolean);
    const initial = fields.map(el=>el.value);
    const other = () => choices(p,s).find(o=>o.ID === target?.value);
    let busy = false;
    const run = async (method,values,message,question) => {
      if (busy) return;
      if (fields.some((el,i)=>el.value!==initial[i])) {
        window.toast("Save contact changes first, then reopen this contact.");
        return;
      }
      if (method!=="cadence" && dirty()) {
        window.toast("Save your outreach preferences first.");
        return;
      }
      if (question && !window.confirm(question)) return;
      busy = true;
      buttons.forEach(el=>el.disabled=true);
      try {
        const ok = await window.act(method,{ID:p.ID,Kind:"verified",Profile:p.Profile,XProfile:p.XProfile,Email:p.Email,...values});
        if (ok && modal.open && save.isConnected) {
          modal.close();
          window.toast(message);
        }
      } finally {
        busy = false;
        buttons.forEach(el=>el.disabled=false);
        changed();
        if (merge) merge.disabled = !other();
      }
    };
    mute.onchange = changed;
    if (days) days.onchange = changed;
    save.onclick = () => run("cadence", {Muted:mute.checked,Cadence:Number(days?.value||0)},
      "Contact preferences saved", mute.checked && !p.Muted ?
        "Mute this contact on every linked channel? Pending outreach and related approvals will be cleared." : "");
    if (target) {
      target.onchange = () => {
        const o = other(), preview = find("match");
        preview.hidden = !o;
        merge.disabled = !o;
        if (!o) return;
        preview.textContent = p.Name+"\n"+channelList(p)+"\n\n"+o.Name+"\n"+channelList(o)+
          "\n\nA star or mute on either contact will carry over.";
      };
      merge.onclick = () => {
        const o = other();
        if (!o) return;
        const identity = {OtherID:o.ID,Profile:p.Profile||o.Profile,XProfile:p.XProfile||o.XProfile,Email:p.Email||o.Email};
        return run("merge",identity,"Contacts merged",
          "Confirm these belong to the same person. Pending outreach and related approvals will be cleared.\n\n"+
          channelList(identity));
      };
    }
    if (split) {
      const channel = find("channel"), star = find("star");
      channel.onchange = () => { if (star) star.innerHTML = starOptions(p, channel.value); };
      split.onclick = () => run("split",{Network:channel.value,Allow:star?.value === "detached",
        Source:star?.value === "both" ? "both" : ""},
        "Contact split into two people","Move "+channel.selectedOptions[0].textContent+
        " to a separate contact? Pending outreach and related approvals will be cleared.");
    }
    const mainSave=modal.querySelector('[data-a="savePerson"]');
    if (mainSave) mainSave.addEventListener("click", event=>{
      if (busy || (dirty() && fields.every((el,i)=>el.value===initial[i]))) {
        event.preventDefault();
        event.stopPropagation();
        if (!busy) window.toast("Choose Save preferences to apply outreach changes.");
      }
    });
  };
})();
