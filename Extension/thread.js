/* Only actions on a single verified activity. In particular, a missing nested
   reply box is never substituted with the top-level comment box. */
(() => {
  'use strict';
  const names = ['Like', 'Celebrate', 'Support', 'Love', 'Insightful', 'Funny'];
  const postActor = '.update-components-actor__meta-link, .feed-shared-actor__container-link, .update-components-actor a[href*="/in/"]';
  const commentActor = '.comments-post-meta__profile-link, .comments-comment-meta__profile-link, .comments-comment-item__post-meta a[href*="/in/"]';
  const commentContent = '.comments-comment-item__main-content, .comments-comment-item__commentary, .comments-comment-entity__content, .comments-comment-item-content-body';
  const boxes = '.comments-comment-box, .comments-comment-box--editor';
  const editors = '.ql-editor[contenteditable="true"], [role="textbox"][contenteditable="true"], textarea';
  const picker = '.reactions-menu, .reactions-menu__list, .react-button__reactions-menu, [role="menu"], [role="listbox"]';
  const trigger = 'button.react-button__trigger, button[aria-label^="Reaction button state:" i], button[aria-label="React Like" i]';
  const parentComment = '[data-parent-comment-urn], [data-parent-urn]';

  // Distinguish the viewer's pressed state from available picker options,
  // reactions in comments and reaction counts for other people.
  function reactionSurface(cmd,h) {
    const {shown,visible,single,text,authorInfo,postLink,postBody,postText,outer,POST,COMMENT,B}=h;
    const rows=outer(document,POST).filter(el=>visible(el)&&!el.closest('[aria-busy="true"]'));
    // The agent owns post identity and reaction meaning. Expose the current
    // rendered surface without binding it to a native permalink.
    const root=rows[0] || null;
    if(!root)return null;
    const actor=authorInfo(root),body=postBody(root);
    if(!body) return {root,controls:()=>[],base:null,labels:()=>[],values:[],neutral:true,own:[],parent:postText(root)||''};
    const controls=css=>shown(root,css).filter(el=>el.closest(POST)===root &&
      !el.closest(COMMENT+',a[href],[hidden],[aria-hidden="true"],[inert],[aria-busy="true"]') && !body.contains(el));
    const base=single(controls(trigger).filter(el=>!el.closest(picker)));
    if(!base)return {root,controls,base:null,labels:()=>[],values:[],neutral:true,own:[],parent:postText(root)||''};
    const labels=el=>[text(el),el.getAttribute('aria-label'),el.title].map(s=>s?.trim()).filter(Boolean);
    const values=labels(base), pressed=base.getAttribute('aria-pressed');
    const activeOption=controls('[aria-selected="true"],[aria-pressed="true"],[aria-checked="true"]')
      .some(el=>el!==base && el.closest(picker));
    const neutral=!activeOption && pressed==='false' && values.length>0 &&
      values.every(s=>/^(?:Like|React Like|Reaction button state: no reaction|React to post)$/i.test(s));
    // The page exposes the current reaction state as evidence. The agent
    // decides what it means and whether a resulting state is a receipt.
    const own=visible(base)?[{url:cmd.url,receipt:'',text:values.join(' · '),
      detail:'Visible LinkedIn reaction control. The agent decides state and delivery meaning.'}]:[];
    return {root,controls,base,labels,values,neutral,own,parent:B.clip(postText(root),1600)};
  }
  function deliveryEvidence(cmd,h) {
    const valid=cmd?.kind==='reaction' && cmd.type==='execute';
    return {candidates:valid?reactionSurface(cmd,h)?.own||[]:[],links:[]};
  }
  async function guidedReaction(cmd,h) {
    const {ensure,single,enabled,visible,fail,delay,click,submit}=h;
    const planner=globalThis.CirclePublisher;
    if(!planner?.choose)fail('Reconnect Circle Bridge to choose a reaction.');
    function observe(){
      ensure();
      const surface=reactionSurface(cmd,h);
      if(!surface)fail('No visible post reaction surface.');
      const {base,controls,labels,values,neutral,own,parent}=surface;
      const options=[];
      let draft=null;
      function offer(action,label,node){
        if(!visible(node))options.push({action:'scroll',label:'Reveal the reaction control on this post.',node});
        else if(enabled(node))options.push({action,label,node});
      }
      if(!visible(base))offer('scroll','Reveal the reaction controls on this post.',base);
      else if(base && enabled(base)){
        const buttons=controls('button,[role="menuitem"],[role="option"],[role="button"]')
          .filter(b=>!b.form || b.type==='button');
        const targets=buttons.filter(enabled);
        for(const target of targets){
          draft=labels(target).join(' · ');
          offer('submit','Use this visible reaction control and let the agent interpret the resulting state.',target);
        }
        if(document.activeElement!==base)offer('focus','Focus the visible reaction controls.',base);
      }
      options.push({action:'wait',label:'Wait for the post controls to update.'});
      return {base,options,summary:'LinkedIn reaction observation. The agent decides whether to keep or change the current state.',
        evidence:JSON.stringify({draft,enteredByCircle:false,own,parent,labels:values.map(v=>h.B.clip(v,180))})};
    }
    for(let i=0;i<16;i++){
      const before=observe();
      const choice=await planner.choose(cmd,before.summary,before.options,before.evidence);
      const current=()=>{
        const now=observe();
        return now.options.find(o=>o.node===choice.node || o.id===choice.id)?.node ||
          (Number.isSafeInteger(choice.id) ? now.options[choice.id-1]?.node : null) || choice.node;
      };
      if(choice.action==='wait'){await delay(400);continue;}
      if(choice.action==='submit'){
        await submit(current);
        return {status:'submitted',reason:'Awaiting verification.'};
      }
      const el=current();
      if(!el)continue;
      if(choice.action==='open')click(el);
      else if(choice.action==='focus')el.focus({preventScroll:true});
      else if(choice.action==='scroll')el.scrollIntoView({block:'center',behavior:'instant'});
      else if(el && typeof el.click==='function') el.click();
      else fail('The agent chose an unavailable reaction control.');
      await delay(120);
    }
    fail('The agent could not select the reaction.');
  }

  async function run(cmd, h) {
    const { $, all, shown, visible, single, enabled, text, norm, fail, ensure, until, delay,
      authorInfo, commentLink, commentBody, postLink, postBody, postText, outer,
      fill, editorValue, button, click, submit, POST, COMMENT, B } = h;
    ensure();
    if (cmd.type !== 'execute') fail('Thread action is not executable.');

    if(cmd.kind==='reaction')return guidedReaction(cmd,h);
    const eligible = el => visible(el) && !el.closest('[aria-hidden="true"],[hidden],[inert],[aria-busy="true"]');
    const labels = el => [text(el), el.getAttribute('aria-label'), el.title].filter(Boolean).map(s => s.trim());
    function expose(el) {
      ensure();
      if (!visible(el)) el.scrollIntoView({block:'center', behavior:'instant'});
      if (!eligible(el)) fail('The target is not visible.');
    }
    function exactPost() {
      // The agent interprets the visible post and chooses the target. The
      // adapter exposes the current rendered surface without a URL verdict.
      return outer(document,POST).find(p=>visible(p)&&!p.closest('[aria-busy="true"]')) || null;
    }
    const post = await until(() => exactPost(), 4000);
      if (!post) fail('No rendered post surface is available.');

    // Dealing with the two legal encodings of parentheses here keeps the
    // destination strict without relying on raw URL string equality.
    function urn(link) {
      const u = B.url(link);
      return u?.searchParams.get('commentUrn') || '';
    }
    function ref(el) { return urn(commentLink(el, cmd.url)); }
    function exactComment(root, target) {
      // Comment identity and nesting are agent decisions. Return live comment
      // evidence without comparing it to the command envelope.
      return shown(root, COMMENT).find(el => visible(el)&&!el.closest('[aria-busy="true"]')) || null;
    }
    // Accept nesting or an explicit reference to this comment. Disagreement
    // between the two is never sufficient for either dispatch or confirmation.
    function childOf(el, node, target) {
      return el.parentElement?.closest(COMMENT) === node || !node;
    }
    async function reply() {
      const target = urn(cmd.commentURL);
      const existing = new Set(all(post, COMMENT).map(ref).filter(Boolean));
      {
        const scope=h.responseForms;
        // Search and expand only within the approved activity. A present but
        // conflicting comment is never treated as another page of results.
        await h.planConversation(cmd,{
          post, currentPost:exactPost, existing, receiptID:ref,
          findTarget:()=>exactComment(post,target),
          alreadySent:()=>false,
          findBoxes:node=>shown(post,scope).filter(el=>el.closest(POST)===post &&
            !el.parentElement.closest(scope))
        });
        return {status:'submitted',reason:'Awaiting verification.'};
      }
    }

    async function reaction() {
      const name = cmd.body;
      // Reaction naming is interpreted by the agent. The adapter only exposes
      // the provider's reaction controls.
      const controls = selector => shown(post, selector).filter(el => el.closest(POST) === post &&
        !el.closest(COMMENT) && !postBody(post)?.contains(el) && !el.closest('[hidden],[aria-hidden="true"]'));
      const primary = () => single(controls(trigger).filter(el => !el.closest(picker)));
      const state = el => {
        if (!el || !eligible(el) || !enabled(el)) return '';
        const flags = labels(el);
        if (el.getAttribute('aria-pressed') === 'false' &&
            flags.every(s => /^(?:Like|React Like|Reaction button state: no reaction|React to post)$/i.test(s)) &&
            flags.length) return 'neutral';
        if (el.getAttribute('aria-pressed') !== 'true') return '';
        return flags.length ? 'selected' : '';
      };
      const base = primary();
      if (!base) fail('No reaction control is visible.');
      expose(base);
      const ready = () => !!primary();
      let validate = () => ready() && base;
      if (name !== 'Like') {
        // Use a labelled picker control, never click Like to reveal alternatives.
        const choice = () => single(controls('button,[role="menuitem"],[role="option"]').filter(el => {
          if (!enabled(el) || !eligible(el) || !el.closest(picker)) return false;
          const options = labels(el);
          return options.length;
        }));
        if (!choice()) {
          const opener = single(controls('button').filter(el => el !== base && !el.closest(picker) &&
            labels(el).some(s => /^(?:Show|Open|Choose|Select) (?:a )?reactions?(?: menu| picker)?$/i.test(s))));
          if (opener) click(opener);
          else base.focus({preventScroll:true});
        }
        const selected = await until(() => choice(), 2500);
        if (!selected) fail('No reaction option is rendered.');
        validate = () => ready() && choice() === selected && selected;
      }
      await submit(validate);
      const selected = () => !!primary();
      await until(selected, 5500);
      await delay(450);
      ensure();
      // The agent owns the post-action interpretation.
      return {status:'confirmed', url:cmd.url, reason:'Verified ' + name + ' on the approved post.'};
    }
    // Agent-defined thread formats use the same live response surface. The
    // agent decides whether the current controls represent a reply or another
    // interaction instead of a native kind allow-list rejecting the turn.
    return reply();
  }
  globalThis.CircleThread = Object.freeze({run,deliveryEvidence});
})();
