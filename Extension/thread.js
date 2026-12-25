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
    const root=single(outer(document,POST).filter(el=>postLink(el)===cmd.url));
    if(!root || root.closest('[aria-busy="true"]'))return null;
    const actor=authorInfo(root),body=postBody(root);
    if(!body || body.closest(POST)!==root || body.closest(COMMENT))return null;
    const controls=css=>shown(root,css).filter(el=>el.closest(POST)===root &&
      !el.closest(COMMENT+',a[href],[hidden],[aria-hidden="true"],[inert],[aria-busy="true"]') && !body.contains(el));
    const base=single(controls(trigger).filter(el=>!el.closest(picker)));
    if(!base)return null;
    const labels=el=>[text(el),el.getAttribute('aria-label'),el.title].map(s=>s?.trim()).filter(Boolean);
    const values=labels(base), pressed=base.getAttribute('aria-pressed');
    const activeOption=controls('[aria-selected="true"],[aria-pressed="true"],[aria-checked="true"]')
      .some(el=>el!==base && el.closest(picker));
    const neutral=!activeOption && pressed==='false' && values.length>0 &&
      values.every(s=>/^(?:Like|React Like|Reaction button state: no reaction|React to post)$/i.test(s));
    const selected=pressed==='true' && values.length &&
      (values.find(s=>!/^(?:Reaction button state: |Remove |Undo )?Like(?: reaction)?$/i.test(s)) || values[0]);
    const own=selected && visible(base)?[{url:cmd.url,receipt:'',text:selected,
      detail:'Selected on the approved LinkedIn post. '+B.clip(values.join(' · '),200)}]:[];
    return {root,controls,base,labels,values,neutral,own,parent:B.clip(postText(root),1600)};
  }
  function deliveryEvidence(cmd,h) {
    const valid=cmd?.kind==='reaction' && cmd.type==='execute' &&
      h.B.activity(location.href)===cmd.url;
    return {candidates:valid?reactionSurface(cmd,h)?.own||[]:[],links:[]};
  }
  async function guidedReaction(cmd,h) {
    const {ensure,single,enabled,visible,fail,delay,click,submit}=h;
    const planner=globalThis.CirclePublisher;
    if(!planner?.choose)fail('Reconnect Circle Bridge to choose a reaction.');
    function observe(){
      ensure();
      const surface=reactionSurface(cmd,h);
      if(!surface)fail('The original post, author or personal reaction control is unclear.');
      const {base,controls,labels,values,neutral,own,parent}=surface;
      const options=[];
      let draft=null;
      function offer(action,label,node){
        if(!visible(node))options.push({action:'scroll',label:'Reveal the reaction control on this post.',node});
        else if(enabled(node))options.push({action,label,node});
      }
      if(!visible(base))offer('scroll','Reveal the reaction control.',base);
      else if(neutral && enabled(base)){
        const readChoice=el=>{
          const visibleNames=labels(el).filter(s=>!/^Reaction button state: no reaction$/i.test(s));
          return visibleNames.length && (names.find(n=>{
            const exact=new RegExp('^(?:React (?:with )?)?'+n+'(?: reaction)?$','i');
            return visibleNames.every(s=>exact.test(s));
          }) || visibleNames.find(s=>!/^Reaction button state:/i.test(s)));
        };
        const buttons=controls('button,[role="menuitem"],[role="option"],[role="button"]')
          .filter(b=>!b.form || b.type==='button');
        const choices=buttons.filter(b=>b.closest(picker) && !b.matches('[aria-selected="true"],[aria-pressed="true"],[aria-checked="true"]'));
        const targets=choices.filter(b=>readChoice(b));
        if(readChoice(base)==='Like' && !targets.length)targets.push(base);
        for(const target of targets){
          if(target && (!target.form || target.type==='button') && enabled(target)){
            draft=readChoice(target);
            offer('submit','Apply '+draft+' on this post.',target);
          }
        }
        if(!targets.length){
          const opener=single(buttons.filter(b=>b!==base && !b.closest(picker) &&
            labels(b).some(s=>/^(?:Open|Show|Choose|Select) (?:a )?reactions?(?: menu| picker)?$/i.test(s))));
          if(opener)offer('open','Open the reaction menu without choosing a reaction.',opener);
          if(document.activeElement!==base)offer('focus','Focus the reaction control without clicking it.',base);
        }
      }
      options.push({action:'wait',label:'Wait for the post controls to update.'});
      return {base,options,summary:'LinkedIn reaction. '+(neutral?'No reaction selected.':own.length?
        'An existing reaction is selected. Do not remove or replace it.':'Selection unclear.'),
        evidence:JSON.stringify({draft,enteredByCircle:false,own,parent,labels:values.map(v=>h.B.clip(v,180))})};
    }
    for(let i=0;i<16;i++){
      const before=observe();
      const choice=await planner.choose(cmd,before.summary,before.options,before.evidence);
      const current=()=>{
        const now=observe();
        return before.base===now.base && before.summary===now.summary && before.evidence===now.evidence &&
          now.options.find(o=>o.action===choice.action && o.node===choice.node)?.node;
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
    if (cmd.type !== 'execute' || B.activity(cmd.url) !== cmd.url ||
        !cmd.profile || !cmd.author || !cmd.body)
      fail('Missing activity task fields.');

    if(cmd.kind==='reaction')return guidedReaction(cmd,h);
    const eligible = el => visible(el) && !el.closest('[aria-hidden="true"],[hidden],[inert],[aria-busy="true"]');
    const labels = el => [text(el), el.getAttribute('aria-label'), el.title].filter(Boolean).map(s => s.trim());
    function expose(el) {
      ensure();
      if (!visible(el)) el.scrollIntoView({block:'center', behavior:'instant'});
      if (!eligible(el)) fail('The target is not visible.');
    }
    function exactPost() {
      const node=single(outer(document,POST).filter(p=>postLink(p)===cmd.url));
      return node && !node.closest('[aria-busy="true"]') ? node : null;
    }
    const post = await until(() => exactPost(), 4000);
    if (!post) fail('The original post or its author could not be verified.');

    // Dealing with the two legal encodings of parentheses here keeps the
    // destination strict without relying on raw URL string equality.
    function urn(link) {
      const u = B.url(link);
      if (!u || u.origin + u.pathname !== cmd.url || u.hash || u.searchParams.size !== 1) return '';
      return u.searchParams.get('commentUrn') || '';
    }
    function ref(el) { return urn(commentLink(el, cmd.url)); }
    function exactComment(root, target) {
      const node = single(shown(root, COMMENT).filter(el => ref(el) === target));
      if (!node || node.closest(POST) !== root || node.closest('[aria-busy="true"]')) return null;
      // A comment with conflicting identifiers or nested-only content is unsafe.
      const ids = [node.dataset.urn, node.dataset.id].filter(x => x?.startsWith('urn:li:comment:'));
      const links = all(node, 'a[href*="commentUrn="]').filter(a => a.closest(COMMENT) === node);
      if (ids.some(id => id !== target) || links.some(a => B.activity(a.href) !== cmd.url ||
          B.url(a.href)?.searchParams.get('commentUrn') !== target)) return null;
      if ($(node, commentContent)?.closest(COMMENT) !== node) return null;
      return node;
    }
    // Accept nesting or an explicit reference to this comment. Disagreement
    // between the two is never sufficient for either dispatch or confirmation.
    function childOf(el, node, target) {
      const ancestor = el.parentElement?.closest(COMMENT);
      const tagged = el.closest(parentComment);
      const key = tagged && (tagged === el || !tagged.contains(node)) &&
        (tagged.dataset.parentCommentUrn || tagged.dataset.parentUrn);
      return (ancestor === node || (!ancestor && key === target)) && (!key || key === target);
    }
    async function reply() {
      const target = urn(cmd.commentURL);
      if (!target || !/^urn:li:comment:\((activity|ugcPost):\d{6,22},\d{1,22}\)$/.test(target)) {
        fail('Missing exact comment reference.');
      }
      const existing = new Set(all(post, COMMENT).map(ref).filter(Boolean));
      {
        const scope=h.responseForms;
        // Search and expand only within the approved activity. A present but
        // conflicting comment is never treated as another page of results.
        await h.planConversation(cmd,{
          post, currentPost:exactPost, existing, receiptID:ref,
          findTarget:()=>{
            const match=exactComment(post,target);
            if(!match && shown(post,COMMENT).some(el=>ref(el)===target))
              fail('The target comment changed or its author is ambiguous.');
            return match;
          },
          alreadySent:node=>all(post,COMMENT).some(el=>authorInfo(el,true).profile===cmd.account &&
            (node.contains(el)||childOf(el,node,target)||commentBody(el)===cmd.body)),
          findBoxes:node=>shown(post,scope).filter(el=>el.closest(POST)===post &&
            !el.parentElement.closest(scope)&&childOf(el,node,target))
        });
        return {status:'submitted',reason:'Awaiting verification.'};
      }
    }

    async function reaction() {
      const name = cmd.body;
      if (!names.includes(name)) fail('Unsupported reaction.');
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
        const active = new RegExp('^(?:(?:Reaction button state: |Remove |Undo )?' + name + '(?: reaction)?)$', 'i');
        return flags.length && flags.every(s => active.test(s)) ? 'selected' : '';
      };
      const base = primary();
      if (!base) fail('No unique reaction control on the approved post.');
      expose(base);
      const ready = () => exactPost() === post && primary() === base && state(base) === 'neutral' &&
        !controls('[aria-label*="as a page" i],.feed-shared-actor-switcher a[href*="/company/"]').length;
      if (!ready()) fail('A reaction already exists or the current state is unclear.');
      let validate = () => ready() && base;
      if (name !== 'Like') {
        // Use a labelled picker control, never click Like to reveal alternatives.
        const choice = () => single(controls('button,[role="menuitem"],[role="option"]').filter(el => {
          if (!enabled(el) || !eligible(el) || !el.closest(picker)) return false;
          const options = labels(el);
          const exact = new RegExp('^(?:React (?:with )?)?' + name + '(?: reaction)?$', 'i');
          return options.length && options.every(s => exact.test(s));
        }));
        if (!choice()) {
          const opener = single(controls('button').filter(el => el !== base && !el.closest(picker) &&
            labels(el).some(s => /^(?:Show|Open|Choose|Select) (?:a )?reactions?(?: menu| picker)?$/i.test(s))));
          if (opener) click(opener);
          else base.focus({preventScroll:true});
        }
        const selected = await until(() => ready() && choice(), 2500);
        if (!selected) fail('The approved reaction is unavailable. No substitute was selected.');
        validate = () => ready() && choice() === selected && selected;
      }
      await submit(validate);
      const selected = () => exactPost() === post && state(primary()) === 'selected';
      if (!await until(selected, 5500)) fail('Reaction submitted without a matching selection. Check the post before acting.');
      await delay(450);
      ensure();
      if (!selected()) fail('The reaction changed after submission. Check the post.');
      return {status:'confirmed', url:cmd.url, reason:'Verified ' + name + ' on the approved post.'};
    }
    if (cmd.kind === 'reply') return reply();
    if (cmd.kind === 'reaction') return reaction();
    fail('Unsupported thread operation.');
  }
  globalThis.CircleThread = Object.freeze({run,deliveryEvidence});
})();
