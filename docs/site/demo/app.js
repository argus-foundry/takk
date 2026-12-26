(async () => {
  'use strict';
  function readLaunch(initial=false){
    const fragment=new URLSearchParams(location.hash.slice(1));
    const ticket=fragment.get('ticket');
    if(!initial&&!ticket)return null;
    const query=new URLSearchParams(location.search);
    const requested=new URLSearchParams(fragment.get('launch')||'');
    if(fragment.has('launch')||fragment.has('board')||fragment.has('item')){
      query.delete('board');query.delete('item');
    }
    for(const field of ['board','item']){
      const value=fragment.get(field)||requested.get(field);
      if(value)query.set(field,value);
    }
    const path=location.pathname+(query.size?'?'+query.toString():'');
    if(location.hash)history.replaceState(null,'',path);
    return {ticket,query,path};
  }
  const initialLaunch=readLaunch(true);
  const $=id=>document.getElementById(id),L=globalThis.BoardDecisions,T=globalThis.DecideAPI;
  globalThis.BoardLocalPaths?.configure({baseURL:document.body.dataset.localFilesBaseUrl,renderMarkdown:(text,doc)=>L.markup(text,doc,false,{frontMatter:true})});
  // Show the Tasks tab only when the embedding host configures a task kind.
  const TABS=T.taskKind?L.TABS:L.TABS.filter(kind=>kind!=='task');
  const {examplePrompt,reviewCommand,localHost,domainHost}=document.body.dataset;
  const storage={read(key){try{return JSON.parse(localStorage.getItem(key));}catch{return null;}},save(key,value){try{localStorage.setItem(key,JSON.stringify(value));return true;}catch{if(!finished)$('summary').textContent='Draft storage unavailable. Copy responses before leaving.';return false;}}};
  // A host's frame cannot be closed from here, and pages that refuse framing would show blank in it.
  const framed=window.top!==window.self;
  const principalKey='review.principal',returnKey='review.return-link';
  let principal='',savedReturnLink=null;
  try{
    principal=JSON.parse(sessionStorage.getItem(principalKey))||'';
    savedReturnLink=JSON.parse(sessionStorage.getItem(returnKey));
  }catch{}
  let showDeferred=false,showHistory=false,showFinished=false,historyRequest=null,eventCursors=new Map();
  let focusedTask=0,focusHistory=0;
  const expandedTasks=new Set();
  let panelPinned=false,kbKey='',expandedKey='';
  // Empty boards fold behind one control; its state is per browser for the whole installation.
  const showEmptyKey='review.rail.show-empty';
  let showEmpty=storage.read(showEmptyKey)===true,archivedRows=[],archivedOpen=false,boardMenu=false,confirmArchive=0,boardActionError='';
  let session=null,rows=[],records={},selected=0,tab='decision',screen='browse',busy=false,expired=false,finished=false,generation=0,acceptedSnapshot='';
  const cardOrder=new Map();
  let liveConnection=null,streamUp=false,refreshPending=false,refreshing=false,refreshTimer=0,restoringFocus=false;
  const acceptedCounts={answers:0,comments:0,dismissals:0,completions:0,starts:0,returns:0};
  // The result of the last Submit, floating over the page.
  let toast=null;
  let pendingLaunch=null;
  let answering=false,answerPoint=null,arrival=null;
  const reducedMotion=matchMedia('(prefers-reduced-motion: reduce)');
  const motionEase='cubic-bezier(.2,.8,.2,1)',springEase='cubic-bezier(.34,1.56,.64,1)';
  const wait=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  // Navigation and edits retire a success; a failure waits to be acted on.
  function clearNotice(){if(toast&&!toast.sticky)dismissToast();}
  const key=(role,id)=>`${role}:${id}`,base=role=>`/boards/${role}`;
  const el=(tag,cls,text)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(text!==undefined)n.textContent=text;return n;};
  const button=(text,fn,cls='btn')=>{const b=el('button',cls,text);b.type='button';b.onclick=fn;return b;};
  const phoneLayout=matchMedia('(max-width: 850px)');
  const compactQueue=matchMedia('(max-width: 480px)');
  const narrowHeader=matchMedia('(max-width: 480px)');
  // The header folds into the menu button at 720px and below: wider than that the totals, Back to Argus, Settings and the pager fit on one line, and the Claude desktop app's browser pane (up to 600px) is always folded.
  const foldHeader=matchMedia('(max-width: 720px)');
  const queueMore=$('queue-more'),queueSheet=$('queue-sheet'),queueDeferred=$('queue-deferred');
  const boardScroller=()=>phoneLayout.matches?$('board-scroll'):$('board-scroll').querySelector('.board-column');
  // Mark the sticky toolbar only while it sits over scrolled content, so it has no backdrop at rest.
  const markStuck=()=>{for(const t of document.querySelectorAll('.toolbar')){const top=parseFloat(getComputedStyle(t).top)||0,scroller=boardScroller(),offset=t.getBoundingClientRect().top-scroller.getBoundingClientRect().top;t.toggleAttribute('data-stuck',!phoneLayout.matches&&offset<=top+1&&scroller.scrollTop>0);}};
  addEventListener('scroll',markStuck,{passive:true,capture:true});addEventListener('resize',markStuck);
  // The document never scrolls, so hand scroll keys pressed with nothing focused to the board.
  addEventListener('keydown',e=>{
    if(e.defaultPrevented||e.target!==document.body||e.metaKey||e.ctrlKey||e.altKey||document.querySelector('dialog[open]'))return;
    const scroller=boardScroller(),page=scroller.clientHeight*.85;
    const by={ArrowDown:40,ArrowUp:-40,PageDown:page,PageUp:-page,' ':e.shiftKey?-page:page,Home:-scroller.scrollHeight,End:scroller.scrollHeight}[e.key];
    if(by===undefined)return;
    e.preventDefault();scroller.scrollBy({top:by,behavior:'instant'});
  });
  const fmt=(tag,cls,text,localPaths)=>{const n=el(tag,cls);L.inline(n,String(text||''),document,localPaths);return n;};
  const pathText=(tag,text)=>{const n=el(tag);if(globalThis.BoardLocalPaths)globalThis.BoardLocalPaths.append(n,text);else n.textContent=text||'';return n;};
  // Drafts on an archived board are set aside, not sent, until the board returns.
  const isQueued=r=>!r.archived&&(!!r.draft.sent||!r.closed&&!r.recovery&&!!(r.draft.choice||r.draft.action));
  const queued=()=>Object.values(records).filter(isQueued);
  const deferredCount=()=>Object.values(records).filter(r=>r.role===selected&&!r.closed&&!r.unavailable&&r.item.deferred_at).length;
  const attention=r=>!r.item.deferred_at&&!r.recovery&&!r.closed&&!r.unavailable&&(r.changed||r.attention);
  const ready=r=>!r.draft.sentRedacted&&(!!r.draft.sent||!r.changed&&L.valid(r.item,r.draft)&&images(r).every(image=>image.state==='ready'));
  // A queued draft was never sent, so its label must not say the human answered.
  const changeLabel='Draft needs review',reopenedLabel='Changed after you answered';
  // The latest authored comparison, fetched on demand and keyed by the revision it describes.
  const changeCache=new Map(),changeOpen=new Map();
  const redactions=new Map();
  const changeKey=i=>`${i.id}:${i.change_revision}`;
  const comparisonRedacted=i=>i.change_redacted||redactions.has(i.id)&&i.change_revision<=redactions.get(i.id)+1;
  function loadChange(i){
    const k=changeKey(i);let entry=changeCache.get(k);
    if(entry&&entry.state!=='error')return entry;
    entry={state:'loading'};changeCache.set(k,entry);
    api('/items/'+i.id+'/change').then(change=>{
      if(change?.redacted&&change.revision===i.change_revision){entry.state='redacted';return;}
      // A newer edit superseded this one; the next snapshot brings its key.
      if(change?.after?.revision!==i.change_revision){entry.state='stale';return;}
      entry.state='ready';entry.change=change;
    },()=>{entry.state='error';}).finally(()=>{
      if(changeCache.get(k)!==entry)return;
      for(const region of document.querySelectorAll(`[data-change-key="${CSS.escape(k)}"]`))paintChange(region,entry,region.changeDefinition,region.changeItem);
    });
    return entry;
  }
  function paintChange(region,entry,definition,i){
    if(entry.state==='ready'){
      const nodes=[];
      if(entry.change.note){const note=el('p','change-note');note.append(el('strong','','Author’s note: '));note.append(pathText('span',entry.change.note));nodes.push(note);}
      nodes.push(globalThis.BoardChanges.render(entry.change,definition,el));
      region.replaceChildren(...nodes);
    }else if(entry.state==='redacted'){
      region.replaceChildren(el('p','subtle','Previous version redacted'));
    }else if(entry.state==='error'){
      region.replaceChildren(el('p','subtle','The previous version is unavailable.'),button('Try again',()=>paintChange(region,loadChange(i),definition,i),'btn ghost'));
    }else region.replaceChildren(el('p','subtle',entry.state==='stale'?'The item changed again. Refreshing…':'Loading the previous version…'));
  }
  async function redactComparison(item){
    if(busy||expired||!session?.can_respond)return;
    if(!window.confirm('Permanently redact the previous version and its stored copies?'))return;
    busy=true;generation++;
    try{
      const raw=await api('/items/'+item.id,'PATCH',{expected_revision:item.revision,redact_previous:true});
      const current=T.item(raw,item.definition);
      observeRedaction(current);
      for(const r of Object.values(records)){
        if(r.item.id!==item.id)continue;
        cleanDraftRedaction(r,current);
        r.item=current;
      }
      if(historyRequest?.items)historyRequest.items=historyRequest.items.map(i=>i.id===item.id?current:i);
      persist();
      render(new Set([key(item.board_id,item.id)]));
      reconcile(await snapshot());
    }catch(e){
      message(e.status===409?'The item changed. Refresh and try again.':'Could not refresh the item after requesting redaction.');
    }finally{busy=false;refreshPending=true;render();applyPendingLaunch();scheduleRefresh();}
  }
  // The stale earlier answer of a reopened decision, and the latest edit's comparison.
  function changeBlock(i,k,{pending=false}={}){
    const wrap=el('div','change-block');
    const p=i.prior_answer;
    if(p&&!i.terminal){
      const box=el('section','prior-answer');box.setAttribute('role','note');
      const answer=p.choice_label||(p.choice==='other'?'Something else':p.choice||'Written answer');
      box.append(el('strong','',reopenedLabel),el('p','',`Your earlier answer, now stale: ${answer}`));
      if(p.note)box.append(pathText('p','Your earlier note: '+p.note));
      box.append(el('p','subtle','It answered an earlier version and no longer counts. Review the changes and answer again.'));
      wrap.append(box);
    }
    const redacted=comparisonRedacted(i);
    if(redacted){
      wrap.append(el('p','subtle','Previous version redacted'));
    }else if(i.change_revision&&(i.change_after_read||pending)){
      const remembered=`${k}|${changeKey(i)}|${pending}`,details=el('details','change-compare'),open=changeOpen.get(remembered)??pending;
      details.append(el('summary','',pending?'What changed':'Previous version'));
      const region=el('div','change-region');region.dataset.changeKey=changeKey(i);region.changeDefinition=i.definition;region.changeItem=i;
      details.append(region);details.open=open;
      if(open)paintChange(region,loadChange(i),i.definition,i);
      details.ontoggle=()=>{changeOpen.set(remembered,details.open);if(details.open)paintChange(region,loadChange(i),i.definition,i);};
      wrap.append(details);
    }
    if(i.change_revision&&!redacted&&session?.can_respond){
      const control=button('Redact previous version',()=>redactComparison(i),'clear');
      control.disabled=busy;
      wrap.append(control);
    }
    return wrap.children.length?wrap:null;
  }
  // The text, annotations and images of a response the server holds.
  function paintSent(box,i,sent){
    if(sent.note)box.append(pathText('p',sent.note));
    for(const a of sent.annotations||[]){
      if(a.quote)box.append(el('blockquote','',a.quote));
      box.append(a.comment?pathText('p',a.comment):el('p','subtle',a.type==='DELETION'?'Suggested deleting this':'Comment'));
    }
    if(sent.attachment_ids?.length){
      const list=el('div','sent-images');
      for(const [n,id] of sent.attachment_ids.entries()){
        const img=el('img');img.alt=`Attached image ${n+1}`;img.loading='lazy';
        img.src=`/api/v1/boards/${i.board_id}/receipts/${encodeURIComponent(sent.principal_id)}/${encodeURIComponent(sent.action_id)}/attachments/${encodeURIComponent(id)}`;
        list.append(img);
      }
      box.append(list);
    }
  }
  // Why an item was sent back, in the person's own words and images.
  function sentBackReason(i){
    const sent=i.sent_back,box=el('section','sent-back');box.setAttribute('role','note');
    box.append(el('strong','',i.kind==='todo'?'Sent back — not started, not done':'Sent back — not done'),el('p','subtle',`Waiting for the agent · ${sent.by}`));
    paintSent(box,i,sent);
    return box;
  }
  // What this person has already sent on an item that is still open.
  function sentComments(i){
    if(!i.sent_comments?.length)return null;
    const box=el('section','sent-comments');box.setAttribute('role','note');
    for(const sent of i.sent_comments){
      const one=el('div','sent-comment');one.append(el('strong','','You commented'));
      paintSent(one,i,sent);
      // A long comment scrolls in place, so it needs to take the keyboard.
      if((sent.note||'').length>400||(sent.note||'').split('\n').length>8||sent.annotations?.length>2||sent.attachment_ids?.length)one.tabIndex=0;
      box.append(one);
    }
    return box;
  }
  const queuedAction=r=>r.item.kind==='decision'&&r.draft.choice?'answer':r.draft.action;
  // Send back leaves the person's queue, so only the agent still has it open.
  const staysOpen=r=>queuedAction(r)!=='send_back'&&!T.closes(r.item,queuedAction(r));
  // What Submit will send for this draft, in words.
  function outcome(r){
    const i=r.item,d=r.draft,action=queuedAction(r);
    if(!action)return '';
    const transition=i.transitions.find(t=>t.key===action);
    let head=action==='comment'?'Comment only':ACTION_LABEL[action]||action;
    if(transition?.feedback==='answer'){
      const options=i.structured?.options||i.fields?.[transition.options_field]?.options;
      const chosen=options?.find(o=>o.id===d.choice)?.label;
      head=d.choice==='other'&&options?'Something else':r.previousChoice||chosen||'Answer';
    }
    const count=(n,word)=>n?[`${n} ${word}${n===1?'':'s'}`]:[];
    const silent=transition?.feedback==='silent',note=!!d.note.trim();
    const parts=[...note&&!silent&&action!=='comment'?['your note']:[],...count(images(r).length,'image'),...count(anns(r).length,'annotation')];
    if(action==='comment_and_dismiss'&&parts.length)head='Dismiss';
    if(parts.length)head+=', with '+(parts.length>1?parts.slice(0,-1).join(', ')+' and '+parts.at(-1):parts[0]);
    if(silent&&note)head+=' · your note is not sent';
    if(staysOpen(r))head+=' · stays open';
    return head;
  }
  // The queued response in words, beside the control that removes it.
  // discardable says there is a draft to remove even with no response chosen.
  function willSend(r,clear,discardable=()=>false){
    const node=el('div','will-send'),line=el('p'),lead=el('span'),words=el('span','will-send-words');words.dataset.outcome='';
    line.append(lead,words);node.append(line,clear);
    const update=()=>{
      const d=r.draft,text=L.valid(r.item,d)?outcome(r):'';
      lead.textContent=r.changed?'Queued once you reconfirm: ':'Will send: ';words.textContent=text;
      line.hidden=!text;clear.hidden=!(r.changed||d.choice||d.action||discardable());node.hidden=line.hidden&&clear.hidden;
    };
    update();return {node,update};
  }
  const changedBadge=i=>i.change_unread&&!i.terminal?el('span','pill changed','Changed'):null;
  // A queued draft only opens a comparison that records an edit made after the draft's revision.
  const pendingChange=r=>!!r.item.change_unread||!!r.changed&&r.item.change_revision>(r.changedFrom||0);
  function forgetEdit(r){
    delete r.changed;delete r.previousChoice;delete r.changedFrom;
    r.attention=false;r.status='';
  }
  function recover(r){
    if(r.draft.sent)return; // An uncertain payload must be reconciled before edits/discard.
    const d=r.draft,written=d.note.length||anns(r).length||images(r).length||d.stale?.note?.length||d.stale?.annotations?.length;
    r.recovery=!!written;forgetEdit(r);
    r.draft=written?{...draft(),note:d.note,annotations:anns(r),images:images(r),...(d.stale?{stale:d.stale}:{})}:draft();
  }
  function recoveryText(r){const d=r.draft;return [labelFor(r.role),`#${r.item.id} ${r.item.subject}`,d.note,...anns(r).map(a=>`${a.type}: ${a.quote}\n${a.comment||''}`),d.stale?.note!==d.note?d.stale?.note:'',...(d.stale?.annotations||[]).map(a=>`${a.type}: ${a.quote}\n${a.comment||''}`)].filter(Boolean).join('\n\n');}
  async function copyText(text){
    try{await navigator.clipboard.writeText(text);return true;}
    catch{if(!finished){const fallback=$('copy-fallback');fallback.hidden=false;fallback.value=text;fallback.select();}return false;}
  }
  function copyableStep(text,label,copyLabel){
    const step=el('div','command'),pre=el('pre','',text);
    pre.tabIndex=0;pre.setAttribute('aria-label',label);
    const copy=button('Copy',async()=>{
      if(await copyText(text)){copy.textContent='Copied';setTimeout(()=>{copy.textContent='Copy';},1500);}
    });
    copy.setAttribute('aria-label',copyLabel);copy.dataset.tip=copyLabel;copy.dataset.keys='C';
    step.append(el('p','subtle',label),pre,copy);return step;
  }
  function renderRecovery(main){
    for(const r of Object.values(records).filter(r=>r.recovery&&!r.elsewhere)){
      const detail=el('details','unsent-recovery');detail.dataset.key=key(r.role,r.item.id);
      const summary=el('summary','',r.unavailable?'Feedback was not sent. The item is unavailable.':'Feedback was not sent. The item is already closed.');
      const body=el('div','recovery-body');body.append(pathText('pre',recoveryText(r)));
      paintReplyImages(body,r,true);
      const actions=el('div','recovery-actions');actions.append(button('Copy unsent note',()=>copyText(recoveryText(r))),button('Discard unsent note',()=>{discardImages(r);r.draft=draft();r.recovery=false;persist();render();}));
      body.append(actions);detail.append(summary,body);main.append(detail);
    }
  }
  const rowFor=role=>rows.find(r=>r.board_id===role);
  const boardName=row=>row?.name;
  const boardWorkTip=action=>TIPS[action];
  const labelFor=role=>{
    const row=rowFor(role);
    if(row)return row.task_owner?`Task · ${row.name}`:row.name;
    return Object.values(records).find(r=>r.role===role)?.boardName||`Board ${role}`;
  };
  const draft=()=>({choice:'',action:'',note:'',annotations:[]});
  const anns=r=>Array.isArray(r.draft.annotations)?r.draft.annotations:[];
  const toolbar=$('selection-toolbar'),sheet=$('annotation-sheet');
  let activeItem='',activeAnnotation='',selectionDraft=null,composer=null,selectionTimer,restoreFocus=null,annotationError=null;
  const fieldsFor=r=>[...document.querySelectorAll(`#decision-${r.item.id} [data-field]`)];
  const fieldKey=n=>n.dataset.field;
  function selectable(r,path,node){
    node.dataset.field=path;node.classList.add('selectable');node.tabIndex=0;
    const name=path==='body'?'this passage':path==='reason'?'the recommendation reason':'this option '+path.split('.').at(-1);
    node.setAttribute('aria-label',`Annotate ${name}. Press Enter to select this passage.`);
    node.onkeydown=e=>{if(e.target===node&&e.key==='Enter'){e.preventDefault();const range=document.createRange();range.selectNodeContents(node);const s=getSelection();s.removeAllRanges();s.addRange(range);captureSelection();toolbar.querySelector('button')?.focus();}};
    return node;
  }
  // Synchronous SHA-256 also works on HTTP origins where SubtleCrypto is absent.
  function hashText(text){
    const bytes=new TextEncoder().encode(text),words=[],primes=[],constants=[];
    for(let n=2;constants.length<64;n++){if(primes.some(p=>n%p===0))continue;primes.push(n);constants.push((Math.cbrt(n)%1*4294967296)|0);}
    const state=primes.slice(0,8).map(n=>(Math.sqrt(n)%1*4294967296)|0),size=((bytes.length+9+63)>>6)<<4;
    for(let n=0;n<bytes.length;n++)words[n>>2]=(words[n>>2]||0)|(bytes[n]<<(24-(n%4)*8));
    words[bytes.length>>2]=(words[bytes.length>>2]||0)|(128<<(24-(bytes.length%4)*8));words[size-1]=bytes.length*8;
    const ro=(n,b)=>(n>>>b)|(n<<(32-b));
    for(let offset=0;offset<size;offset+=16){const w=Array.from({length:64},(_,n)=>words[offset+n]||0);for(let n=16;n<64;n++){const a=w[n-15],b=w[n-2];w[n]=(w[n-16]+(ro(a,7)^ro(a,18)^(a>>>3))+w[n-7]+(ro(b,17)^ro(b,19)^(b>>>10)))|0;}
      let [a,b,c,d,e,f,g,h]=state;for(let n=0;n<64;n++){const t=(h+(ro(e,6)^ro(e,11)^ro(e,25))+((e&f)^(~e&g))+constants[n]+w[n])|0,u=((ro(a,2)^ro(a,13)^ro(a,22))+((a&b)^(a&c)^(b&c)))|0;h=g;g=f;f=e;e=(d+t)|0;d=c;c=b;b=a;a=(t+u)|0;}[a,b,c,d,e,f,g,h].forEach((v,n)=>state[n]=(state[n]+v)|0);
    }return state.map(n=>(n>>>0).toString(16).padStart(8,'0')).join('');
  }
  function captureSelection(){
    if(busy||expired||finished||!session?.can_respond||sheet.open||composer||document.activeElement?.closest('#selection-toolbar'))return;
    const s=getSelection();if(!s?.rangeCount||s.isCollapsed){toolbar.hidden=true;return;}
    const range=s.getRangeAt(0),parent=n=>n.nodeType===3?n.parentElement:n;
    const start=parent(range.startContainer)?.closest('[data-field]'),end=parent(range.endContainer)?.closest('[data-field]');
    if(!start||!end||start.closest('.decision')!==end.closest('.decision')){toolbar.hidden=true;return;}
    const r=Object.values(records).find(r=>`decision-${r.item.id}`===start.closest('.decision').id);if(!r||r.closed||r.draft.sent||r.draft.stale)return;
    const fields=fieldsFor(r),a=fields.indexOf(start),b=fields.indexOf(end);if(a<0||b<a)return;
    const offset=(field,node,pos)=>{const p=document.createRange();p.selectNodeContents(field);p.setEnd(node,pos);return p.toString().length;};
    const lo=offset(start,range.startContainer,range.startOffset),hi=offset(end,range.endContainer,range.endOffset);
    const text=fields.slice(a,b+1).map((f,n)=>f.textContent.slice(n===0?lo:0,n===b-a?hi:undefined)).join('\n');if(!text.trim())return;
    const whole=fields.map(f=>f.textContent).join('\n'),from=fields.slice(0,a).reduce((n,f)=>n+f.textContent.length+1,0)+lo;
    let quote='',quoteBytes=0;for(const c of text){const size=new TextEncoder().encode(c).length;if(quoteBytes+size>512)break;quote+=c;quoteBytes+=size;}
    selectionDraft={record:key(r.role,r.item.id),revision:r.item.revision,quote,start_path:fieldKey(start),end_path:fieldKey(end),start_offset:lo,end_offset:hi,selected_text_hash:hashText(text),prefix:Array.from(whole.slice(0,from)).slice(-64).join(''),suffix:Array.from(whole.slice(from+text.length)).slice(0,64).join('')};
    activeItem=selectionDraft.record;annotationError=null;renderPanel();
    toolbar.replaceChildren(button('Copy',async()=>{try{await navigator.clipboard.writeText(text);}catch{message('Copy unavailable. Use the browser Copy command on the selected text.');}toolbar.hidden=true;}),button('Delete',()=>saveSelection('DELETION','')),button('Comment',()=>{composer={...selectionDraft,type:'COMMENT',comment:''};toolbar.hidden=true;openPanel(activeItem,true);}));
    const rect=range.getBoundingClientRect(),v=window.visualViewport;
    toolbar.hidden=false;toolbar.style.left=Math.max(8,Math.min(innerWidth-toolbar.offsetWidth-8,rect.left))+'px';toolbar.style.top=Math.max((v?.offsetTop||0)+8,Math.min((v?.height||innerHeight)+(v?.offsetTop||0)-60,rect.top-48))+'px';
  }
  function saveSelection(type,comment){
    const pending=composer||selectionDraft,r=records[pending?.record];if(!r||r.closed||r.draft.sent||busy||expired||!session?.can_respond)return;
    if(pending.revision!==r.item.revision){
      retainStaleAnnotations(r.draft,pending.revision,[{...pending,type,comment}]);
      composer=null;selectionDraft=null;toolbar.hidden=true;persist();render();message('The item changed. Your feedback is kept in a stale draft; review it before sending.');return;
    }
    if((type==='COMMENT'&&!comment.trim())||new TextEncoder().encode(comment).length>4096||(!pending.annotation_id&&anns(r).length>=20)){
      const text='Comments need text up to 4 KiB. Maximum 20 annotations per item.';annotationError={record:pending.record,text};message(text);renderPanel();
      if(!composer){const error=el('span','hint',text);error.setAttribute('role','alert');toolbar.append(error);}return;
    }
    const a={...pending,type,comment,annotation_id:pending.annotation_id||'ann-'+crypto.getRandomValues(new Uint32Array(4)).join('-')};delete a.record;
    const existing=anns(r).findIndex(v=>v.annotation_id===a.annotation_id);r.draft.annotations=[...anns(r)];if(existing<0)r.draft.annotations.push(a);else r.draft.annotations[existing]=a;
    if(!r.draft.choice&&!r.draft.action){r.draft.action=r.item.transitions.find(t=>t.feedback==='comment')?.key||'';r.draft.implicit=true;}
    if(r.draft.action==='dismiss')r.draft.action='comment_and_dismiss';
    clearNotice();r.attention=false;r.status='';activeAnnotation=a.annotation_id;activeItem=key(r.role,r.item.id);expandedKey=activeItem;composer=null;annotationError=null;selectionDraft=null;toolbar.hidden=true;getSelection()?.removeAllRanges();persist();render();
  }
  function openPanel(id,focusComposer=false){
    activeItem=id;expandedKey=id;restoreFocus=document.activeElement;renderPanel();if(innerWidth<=850&&!sheet.open)sheet.showModal();
    if(focusComposer)document.querySelector((sheet.open?'#sheet-content':'#annotation-panel')+' textarea')?.focus();
  }
  function closeSheet(){sheet.close();composer=null;const r=records[activeItem];(document.querySelector(`#decision-${r?.item.id} .annotation-trigger`)||restoreFocus)?.focus();}
  function sortedAnnotations(r){const paths=fieldsFor(r).map(fieldKey);return anns(r).map((a,n)=>({...a,sequence:n})).sort((a,b)=>paths.indexOf(a.start_path)-paths.indexOf(b.start_path)||a.start_offset-b.start_offset||paths.indexOf(a.end_path)-paths.indexOf(b.end_path)||a.end_offset-b.end_offset||a.sequence-b.sequence);}
  function chooseAnnotation(r,a,edit=false){
    activeItem=key(r.role,r.item.id);activeAnnotation=a.annotation_id;composer=edit?{...a,record:activeItem,revision:r.item.revision}:null;renderPanel();
    const marks=[...document.querySelectorAll('mark[data-ann]')].filter(n=>n.dataset.ann===a.annotation_id);for(const m of marks)for(let fold=m.closest('.md details');fold;fold=fold.parentElement.closest('.md details'))fold.open=true;
    marks[0]?.scrollIntoView({block:'center',behavior:'smooth'});for(const m of marks)m.classList.add('range-flash');setTimeout(()=>marks.forEach(m=>m.classList.remove('range-flash')),2000);if(edit)openPanel(activeItem,true);
  }
  const annotatable=r=>r.item.transitions.some(t=>t.allow_annotations);
  function renderPanel(){
    const r=records[activeItem]?.role===selected&&!records[activeItem].closed&&!records[activeItem].unavailable&&T.category(records[activeItem].item.kind)===tab?records[activeItem]:Object.values(records).find(r=>r.role===selected&&!r.closed&&!r.unavailable&&T.category(r.item.kind)===tab);
    $('annotation-panel').hidden=screen!=='browse'||!r||L.isCompletion(tab)&&!annotatable(r)||!(panelPinned||anns(r).length||composer?.record===key(r.role,r.item.id));
    document.body.classList.toggle('panel-open',!$('annotation-panel').hidden);
    for(const target of [$('annotation-panel'),$('sheet-content')]){
      target.replaceChildren();if(!r){target.append(el('p','subtle','Select an item to see its annotations.'));continue;}
      activeItem=key(r.role,r.item.id);const head=el('div','annotation-panel-head');head.append(el('h2','','Annotations'),el('span','subtle',`#${r.item.id} · ${anns(r).length} / 20`));if(target.id==='annotation-panel'){const hide=button('Hide',()=>{panelPinned=false;activeItem='';composer=null;hideAnnotationPanel();},'clear');hide.dataset.tip='Hide the annotations panel';hide.dataset.keys='A';head.append(hide);}target.append(head,el('p','subtle',r.item.subject),el('p','annotation-help','Select text → Comment or Delete. Activate an annotation to find its highlight.'));
      if(annotationError?.record===activeItem){const error=el('p','hint',annotationError.text);error.setAttribute('role','alert');target.append(error);}
      const locked=busy||expired||!session?.can_respond||!!r.draft.sent;
      for(const a of sortedAnnotations(r)){
        const card=el('section','annotation-card'+(activeAnnotation===a.annotation_id?' selected':''));card.tabIndex=0;card.setAttribute('aria-label',`${a.type==='DELETION'?'Delete suggestion':'Comment'}: ${a.quote}`);
        card.append(el('strong',a.type==='DELETION'?'delete-label':'comment-label',a.type==='DELETION'?'Delete suggestion':'Comment'),el('blockquote','',a.quote));if(a.comment)card.append(pathText('p',a.comment));
        const controls=el('div','actions');if(a.type==='COMMENT'){const b=button('Edit',()=>chooseAnnotation(r,a,true),'clear');b.disabled=locked;controls.append(b);}
        const remove=button('Remove',()=>{
          clearNotice();r.draft.annotations=anns(r).filter(v=>v.annotation_id!==a.annotation_id);
          // A comment with nothing left in it would only block Submit.
          const emptied=L.isCompletion(r.item.kind)?r.draft.action==='comment'&&!images(r).length:r.draft.implicit;
          if(!anns(r).length&&emptied&&!((r.item.kind==='fyi'||L.isCompletion(r.item.kind))&&r.draft.note.trim())){
            r.draft.action='';delete r.draft.implicit;
          }
          composer=null;persist();render();
        },'clear');remove.disabled=locked;controls.append(remove);card.append(controls);
        card.onclick=e=>{if(!e.target.closest('a,button'))chooseAnnotation(r,a);};card.onkeydown=e=>{if(e.target===card&&['Enter',' '].includes(e.key)){e.preventDefault();chooseAnnotation(r,a);}};target.append(card);
      }
      if(!anns(r).length)target.append(el('p','subtle','No annotations yet. Select a phrase to get started.'));
      if(composer?.record===activeItem){
        const edit=el('section','annotation-composer'),label=el('label','','Comment'),input=el('textarea');input.id=target===$('annotation-panel')?'compose-desktop':'compose-phone';label.htmlFor=input.id;input.value=composer.comment;input.oninput=()=>composer.comment=input.value;
        const save=()=>saveSelection('COMMENT',input.value);input.onkeydown=e=>{if((e.metaKey||e.ctrlKey)&&e.key==='Enter'){e.preventDefault();save();}if(e.key==='Escape'){e.preventDefault();composer=null;renderPanel();}};
        edit.append(el('strong','',composer.annotation_id?'Edit comment':'New comment'),el('blockquote','',composer.quote),label,input,el('p','subtle','Up to 4 KiB · maximum 20 annotations per item'));
        const controls=el('div','actions');controls.append(button('Save comment',save,'btn primary'),button('Cancel',()=>{composer=null;renderPanel();}));edit.append(controls);target.append(edit);
      }
      target.append(button('General comment ↗',()=>{if(sheet.open)closeSheet();document.getElementById('note-'+r.item.id)?.focus();},'clear'));
    }
  }
  function paintHighlights(retained){
    for(const r of Object.values(records)){
      if(r.changed&&r.draft.sent||retained?.has(key(r.role,r.item.id)))continue;
      const fields=fieldsFor(r),paths=fields.map(fieldKey);
      for(const a of anns(r)){
        const start=paths.indexOf(a.start_path),end=paths.indexOf(a.end_path);if(start<0||end<start)continue;
        for(let n=start;n<=end;n++){
          const field=fields[n],lo=n===start?a.start_offset:0,hi=n===end?a.end_offset:field.textContent.length;
          const walker=document.createTreeWalker(field,NodeFilter.SHOW_TEXT),pieces=[];let text,offset=0;
          while(text=walker.nextNode()){const len=text.textContent.length,from=Math.max(0,lo-offset),to=Math.min(len,hi-offset);const spacing=!text.textContent.trim()&&(text.parentElement.matches('table,thead,tbody,tr,ul,ol')||text.textContent==='\n'&&text.parentElement.matches('.md,.md-alert,blockquote,li,details,section'));
            if(to>from&&!spacing)pieces.push({text,from,to});offset+=len;}
          for(const p of pieces.reverse()){const range=document.createRange();range.setStart(p.text,p.from);range.setEnd(p.text,p.to);const mark=el('mark','range-highlight '+(a.type==='DELETION'?'range-delete':'range-comment'));mark.dataset.ann=a.annotation_id;mark.tabIndex=0;mark.setAttribute('aria-label',a.type==='DELETION'?'Delete suggestion':'Comment');mark.onclick=e=>{if(getSelection()?.toString().trim())return;e.preventDefault();e.stopPropagation();openPanel(key(r.role,r.item.id));chooseAnnotation(r,a);};mark.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();openPanel(key(r.role,r.item.id));chooseAnnotation(r,a);}};range.surroundContents(mark);}
        }
      }
    }
  }
  document.addEventListener('selectionchange',()=>{clearTimeout(selectionTimer);selectionTimer=setTimeout(()=>{if(!L.editable(document.activeElement))captureSelection();},400);});
  document.addEventListener('mouseup',e=>{if(!e.target.closest('#selection-toolbar,.annotation-card,.annotation-composer,button'))setTimeout(captureSelection,0);});
  document.addEventListener('touchend',()=>{clearTimeout(selectionTimer);selectionTimer=setTimeout(captureSelection,400);},{passive:true});
  document.addEventListener('click',e=>{if(e.target.closest('[data-field] a')&&getSelection()?.toString().trim())e.preventDefault();});
  toolbar.onpointerdown=e=>e.preventDefault();
  $('sheet-close').onclick=closeSheet;sheet.addEventListener('cancel',e=>{e.preventDefault();closeSheet();});
  sheet.addEventListener('keydown',e=>{if(e.key!=='Tab')return;const nodes=[...sheet.querySelectorAll('a[href],button,textarea,[tabindex="0"]')].filter(n=>!n.disabled),first=nodes[0],last=nodes.at(-1);if(e.shiftKey&&document.activeElement===first){e.preventDefault();last.focus();}else if(!e.shiftKey&&document.activeElement===last){e.preventDefault();first.focus();}});
  document.addEventListener('keydown',e=>{if(e.key==='Escape')toolbar.hidden=true;});
  document.addEventListener('click',e=>{if(boardMenu&&!e.target.closest?.('.board-actions')){boardMenu=false;render();}});
  const storedKey=()=>`review.port.drafts.${principal}`;
  const images=r=>r.draft.images||[];
  const maxReplyImage=25*1024*1024;
  const previewURLs=new Map();
  const draftImageBlobs=new Map();
  let imageDB,imageStorageWarned=false;
  function imageStorage(mode,operation){
    imageDB??=new Promise((resolve,reject)=>{
      const request=indexedDB.open('decide-reply-images',1);
      request.onupgradeneeded=()=>request.result.createObjectStore('images');
      request.onsuccess=()=>resolve(request.result);
      request.onerror=()=>reject(request.error);
    });
    return imageDB.then(db=>new Promise((resolve,reject)=>{
      const tx=db.transaction('images',mode);
      const request=operation(tx.objectStore('images'));
      tx.oncomplete=()=>resolve(request.result);
      tx.onabort=()=>reject(tx.error||Error('Draft image transaction aborted.'));
    }));
  }
  function warnImageStorage(error){
    if(imageStorageWarned)return;
    imageStorageWarned=true;
    console.warn('Could not persist Decide draft images. Images can still be used on this page.',error);
  }
  async function saveDraftImage(k,blob){
    draftImageBlobs.set(k,blob);
    try{
      // WebKit can reject Blob values even when it can store their bytes.
      const bytes=await blob.arrayBuffer();
      if(draftImageBlobs.get(k)!==blob)return;
      await imageStorage('readwrite',store=>store.put({bytes,type:blob.type},k));
    }catch(error){warnImageStorage(error);}
  }
  async function readDraftImage(k){
    if(draftImageBlobs.has(k))return draftImageBlobs.get(k);
    try{
      const saved=await imageStorage('readonly',store=>store.get(k));
      if(!saved||saved instanceof Blob)return saved;
      return new Blob([saved.bytes],{type:saved.type});
    }catch(error){warnImageStorage(error);}
  }
  const imageKey=(r,image)=>JSON.stringify([principal,r.role,r.item.id,r.item.created_at,image.localID]);
  function dropImage(r,image){
    const k=imageKey(r,image),url=previewURLs.get(k);
    if(url)URL.revokeObjectURL(url);
    previewURLs.delete(k);
    draftImageBlobs.delete(k);
    void imageStorage('readwrite',store=>store.delete(k)).catch(warnImageStorage);
  }
  function discardImages(r){for(const image of images(r))dropImage(r,image);}
  async function fitReplyImage(file){
    if(!['image/png','image/jpeg','image/webp','image/gif'].includes(file.type))throw Error('Choose a PNG, JPEG, WebP or GIF image.');
    const bitmap=await createImageBitmap(file);
    try{
      if(file.size<=maxReplyImage&&Math.max(bitmap.width,bitmap.height)<=8192&&bitmap.width*bitmap.height<=32*1024*1024)return file;
      const canvas=document.createElement('canvas'),context=canvas.getContext('2d');
      let scale=Math.min(1,2560/Math.max(bitmap.width,bitmap.height));
      for(let attempt=0;attempt<10;attempt++,scale*=.75){
        canvas.width=Math.max(1,Math.round(bitmap.width*scale));
        canvas.height=Math.max(1,Math.round(bitmap.height*scale));
        context.drawImage(bitmap,0,0,canvas.width,canvas.height);
        for(const type of ['image/webp','image/jpeg']){
          const blob=await new Promise(resolve=>canvas.toBlob(resolve,type,.84));
          if(blob?.type===type&&blob.size<=maxReplyImage)return blob;
        }
      }
      throw Error('This image could not be shrunk to 25 MiB.');
    }finally{bitmap.close();}
  }
  function imageFeedback(r){
    const d=r.draft;
    if(images(r).length){
      if(d.action==='dismiss'&&r.item.transitions.some(t=>t.key==='comment_and_dismiss'))d.action='comment_and_dismiss';
      if(!d.choice&&!d.action){
        const comment=r.item.transitions.find(t=>t.feedback==='comment');
        if(comment){d.action=comment.key;d.implicit=true;}
      }
    }else if((d.implicit||L.isCompletion(r.item.kind)&&d.action==='comment')&&!d.choice&&!d.note.trim()&&!anns(r).length){
      d.action='';delete d.implicit;
    }
  }
  async function uploadReplyImage(r,image,blob){
    if(!blob)throw Error('Local image is unavailable. Paste it again.');
    if(image.revision!==r.item.revision){image.id=T.actionID();image.revision=r.item.revision;}
    const result=await fetch('/api/v1'+base(r.role)+`/items/${r.item.id}/reply-attachments/${image.id}`,{
      method:'PUT',credentials:'same-origin',signal:AbortSignal.timeout(15000),body:blob,
      headers:{'X-CSRF-Token':session?.csrf||'','X-Expected-Revision':String(image.revision),'Content-Type':blob.type},
    });
    if(!result.ok){
      if(framed&&[404,405,413,502,503].includes(result.status))throw Error('This frame cannot upload the image. Download it and retry from standalone Decide.');
      if(result.status===401)throw Error('Open a fresh review link to retry this image.');
      if(result.status===409)throw Error('The item or upload changed. Review the item and retry the image.');
      throw Error('Could not upload this image. Retry or remove it.');
    }
    image.state='ready';delete image.error;
  }
  const redrawImages=r=>{persist();preserveView(()=>render(new Set([key(r.role,r.item.id)])));};
  async function stageDraftImages(r,items,reset=false){
    const owner=principal;
    for(const image of items){
      if(owner!==principal||!images(r).includes(image))continue;
      if(reset)image.id=T.actionID();
      image.state='pending';delete image.error;
    }
    for(const image of items){
      if(owner!==principal||!images(r).includes(image))continue;
      try{
        const blob=await readDraftImage(imageKey(r,image));
        if(owner!==principal||!images(r).includes(image))continue;
        await uploadReplyImage(r,image,blob);
      }catch(error){image.state='error';image.error=error.message;}
    }
  }
  async function addReplyImages(r,files){
    if(busy||expired||r.draft.sent||r.recovery||!session?.can_respond)return;
    const owner=principal,revision=r.item.revision;
    expandedKey=key(r.role,r.item.id);
    for(const file of files){
      const id=T.actionID(),image={id,localID:id,revision,name:file.name||'Screenshot',state:'pending'};
      (r.draft.images??=[]).push(image);imageFeedback(r);clearNotice();redrawImages(r);
      const k=imageKey(r,image);
      try{
        const blob=await fitReplyImage(file);
        if(owner!==principal||!images(r).includes(image))return;
        void saveDraftImage(k,blob);
        await uploadReplyImage(r,image,blob);
      }catch(error){image.state='error';image.error=error.message;}
      if(owner===principal)redrawImages(r);
    }
  }
  function paintReplyImages(parent,r,locked){
    if(!images(r).length)return;
    const list=el('div','reply-images');
    for(const image of images(r)){
      const view=el('figure'),thumb=el('img');thumb.alt=image.name;thumb.hidden=true;
      const k=imageKey(r,image);
      void readDraftImage(k).then(blob=>{
        if(!blob||!view.isConnected)return;
        if(!previewURLs.has(k))previewURLs.set(k,URL.createObjectURL(blob));
        const url=previewURLs.get(k);
        thumb.src=url;thumb.hidden=false;
        const download=el('a','clear','Download image');download.href=url;
        download.download='reply-image.'+(blob.type.split('/')[1]||'png');view.append(download);
      }).catch(()=>{});
      view.append(thumb);
      if(image.state==='pending')view.append(el('figcaption','hint','Preparing image…'));
      if(image.error){const hint=el('figcaption','hint',image.error);hint.setAttribute('role','alert');view.append(hint);}
      if(!locked){
        view.append(button('Remove image',()=>{
          dropImage(r,image);r.draft.images=images(r).filter(other=>other!==image);imageFeedback(r);redrawImages(r);
        },'clear'));
        if(image.state==='error')view.append(button('Retry image',async()=>{
          const pending=stageDraftImages(r,[image],true);redrawImages(r);await pending;redrawImages(r);
        },'clear'));
      }
      list.append(view);
    }
    parent.append(list);
  }
  function mountReplyImages(group,note,r,locked){
    const supports=!r.item.setup&&r.item.transitions.some(t=>t.feedback!=='silent');
    if(supports&&!locked){
      note.onpaste=event=>{
        const files=[...event.clipboardData.files].filter(file=>file.type.startsWith('image/'));
        if(files.length){event.preventDefault();void addReplyImages(r,files);}
      };
      note.ondragover=event=>{if(event.dataTransfer.types.includes('Files'))event.preventDefault();};
      note.ondrop=event=>{const files=[...event.dataTransfer.files];if(files.length){event.preventDefault();void addReplyImages(r,files);}};
    }
    paintReplyImages(group,r,locked);
  }
  function persist(){
    if(!principal)return;
    const drafts=Object.fromEntries(Object.entries(records).filter(([,r])=>r.draft.sent||r.draft.choice||r.draft.action||r.draft.note||r.draft.stale||anns(r).length||images(r).length).map(([k,r])=>{
      const {sent_comments,...item}=r.item;return [k,{...r,item}];
    }));
    if(storage.save(storedKey(),drafts)&&redactions.size){
      try{localStorage.removeItem(`review.drafts.${principal}`);}catch{}
    }
  }
  function loadDrafts(){
    if(!principal)return {};
    const current=storage.read(storedKey());
    if(current){
      for(const r of Object.values(current))for(const image of images(r)){
        if(image.state==='pending'){image.state='error';image.error='The image upload was interrupted. Retry or remove it.';}
      }
      return current;
    }
    const legacy=storage.read(`review.drafts.${principal}`)||{};
    return Object.fromEntries(Object.entries(legacy).map(([id,d])=>{
      const item={id:Number(id),subject:d.subject,revision:d.revision,kind:'',body:''};
      const response={...draft(),action:d.action||'',choice:d.choice||'',note:d.note||'',annotations:d.annotations||[],implicit:d.implicit,sent:d.frozen};
      return [key(d.board,item.id),{role:d.board,boardName:d.boardName,item,draft:response,legacy:true}];
    }));
  }
  function message(text){if(!finished&&!expired)$('status').textContent=text;}
  function returnLink(){
    const {url:returnUrl,label:returnLabel}=session?.return_link||savedReturnLink||{
      url:document.body.dataset.returnUrl,label:document.body.dataset.returnLabel
    };
    if(!returnUrl||!returnLabel)return null;
    try{
      const url=new URL(returnUrl,location.href);
      if(!['http:','https:'].includes(url.protocol))return null;
      const link=el('a','btn',returnLabel);link.href=url.href;if(framed)link.target='_top';return link;
    }catch{return null;}
  }
  function localReviewInstructions(target){
    target.append('From your project, run ',el('code','',reviewCommand),' and open the one-use link it prints. For a checkout install, use ',el('code','','./quickstart.sh --no-demo --no-browser'),'.');
  }
  async function openReviewOnDomain(control){
    control.disabled=true;
    try{
      const {url}=await api('/human-sessions/domain-handoff','POST');
      const target=new URL(url);
      if(target.origin!=='https://'+domainHost||target.pathname!=='/decide')throw Error('Unexpected review address.');
      if(selected)target.searchParams.set('board',selected);
      location.assign(target.href);
    }catch{
      message('Could not open the new address. Try again or use the terminal command on the card.');
      control.disabled=false;
    }
  }
  function expire(){
    if(finished)return;
    const link=returnLink();
    expired=true;session=null;stopWatching();$('updates').hidden=true;
    $('return-link').replaceChildren();$('return-link').hidden=true;
    for(const [k,r] of Object.entries(records)){
      saveClosedComposer(k,r);recover(r);
      r.closed=true;r.unavailable=true;delete r.elsewhere;
    }
    rows=[];taskBoards.clear();resetHistory();acceptedSnapshot='';selected=0;
    const status=$('status');
    status.textContent='This review session is unavailable. Drafts are kept on this address.';
    if(link)status.append(' ',link);
    else if(reviewCommand&&['127.0.0.1','localhost',localHost,domainHost].includes(location.hostname)){
      status.append(' ');localReviewInstructions(status);
    }else status.append(' Open a fresh review link from your launcher.');
    persist();render();
  }
  async function api(path,method='GET',body,signal){
    const epoch=generation;
    try{
      return await T.request(path,{method,data:body,csrf:session?.csrf,signal});
    }catch(e){
      if(e.status===401&&epoch===generation)expire();
      throw e;
    }
  }
  function update(){
    if(finished)return;
    const q=queued(),invalid=q.some(r=>!ready(r)),recovering=q.some(r=>r.draft.sentRedacted);
    const boards=railRows().length,queuedBoards=new Set(q.map(r=>r.role)).size;
    $('tally').textContent=`${q.length} queued · ${boards} ${boards===1?'board':'boards'}`;$('tally').dataset.queued=String(!!q.length);
    $('submit').disabled=busy||answering||expired||!session?.can_respond||!q.length||invalid;
    $('review').disabled=busy||answering||!q.length;
    $('copy').disabled=answering;
    $('submit-close').disabled=$('submit').disabled;
    // A disabled Submit says why in its tooltip.
    const imageBlocked=q.some(r=>!r.draft.sent&&images(r).some(image=>image.state!=='ready'));
    const blocked=busy?'Sending your responses…':expired?'Your session expired. Open Decide again from your agent.':answering?'Finish the answer you are writing first.':!session?.can_respond?'This session can view the board but cannot respond.':!q.length?'Nothing is queued. Choose a response on a card first.':recovering?'Checking whether a response was sent before redaction.':q.some(r=>r.changed&&!r.draft.sent)?'An item changed after you chose a response. Review it and reconfirm.':imageBlocked?'Wait for image uploads, or retry or remove failed images.':invalid?'Add the required notes before submitting.':'';
    $('submit').dataset.tip=blocked||'Send queued responses. Unselected items stay open.';
    $('submit-close').dataset.tip=blocked||'Send, then close this tab';
    const compact=compactQueue.matches,empty=!q.length;
    $('submit').querySelector('.label').textContent=busy?'Sending…':compact?`Submit (${q.length})`:'Submit';
    $('submit-close').querySelector('.label').textContent=busy?'Sending…':'Submit & close';
    $('queued-description').textContent=recovering?'Checking whether a response was sent before redaction.':q.some(r=>r.changed&&!r.draft.sent)?'Review changed items before submitting.':invalid?'Add required notes before submitting.':q.length?`${q.length} ${q.length===1?'action':'actions'} across ${queuedBoards} ${queuedBoards===1?'board':'boards'}. Unselected items stay open.`:'Only selected actions are submitted. Everything else stays open.';
    $('submit').hidden=compact&&empty;
    $('queue-empty').hidden=!compact||!empty;
    $('review').hidden=$('copy').hidden=$('submit-close').hidden=$('queued-description').hidden=compact&&empty;
    if(framed)$('submit-close').hidden=true;
    const parked=compact&&screen==='browse'?deferredCount():0;
    queueDeferred.hidden=!compact||screen!=='browse'||!selected||!(parked||showDeferred);
    queueDeferred.textContent=showDeferred?'Hide deferred':`Show deferred (${parked})`;
    queueMore.hidden=!compact||(empty&&queueDeferred.hidden);
    queueMore.disabled=answering;
    if(queueMore.hidden)closeQueueSheet();
    // A failure toast goes once nothing it points to needs another look.
    if(expired)toast?.node.querySelector('.toast-show')?.remove();
    else if(toast?.found&&!toast.error&&!busy&&!toast.targets.some(needsLook))dismissToast();
    replaceToast();
  }
  const total=row=>Object.entries(row.open).reduce((sum,[kind,count])=>sum+(kind==='task'?0:count),0);
  // What waits on the person. Quiet kinds (todos), the host's tasks, deferred and sent-back items do not,
  // and neither does an action whose trigger is still pending.
  const pending=r=>r.item.kind==='action'&&!!r.item.trigger_pending;
  const asks=r=>!pending(r)&&!r.item.deferred_at&&!r.item.sent_back&&!r.item.definition?.quiet&&r.item.kind!=='todo'&&r.item.kind!==T.taskKind;
  const waiting=row=>Object.values(records).filter(r=>r.role===row.board_id&&!r.closed&&!r.unavailable&&asks(r));
  const firstBoard=()=>rows.find(row=>waiting(row).length)||rows.find(row=>total(row)>0)||rows.find(row=>row.returned>0)||rows.find(row=>row.deferred>0)||rows.find(row=>row.tasks>0)||rows.find(row=>row.mode==='onboarding');
  const hasWork=row=>total(row)>0||row.deferred>0||row.tasks>0||row.returned>0;
  const selectableRows=()=>rows.filter(row=>row.board_id===selected||hasWork(row));
  // Ancestors of shown boards are already in the rail as headings, so they are not hidden.
  function shownAncestors(){
    const ancestors=new Set();
    for(const row of selectableRows()){
      for(let parent=rowFor(row.parent_board_id);parent&&!ancestors.has(parent.board_id);parent=rowFor(parent.parent_board_id))ancestors.add(parent.board_id);
    }
    return ancestors;
  }
  const emptyRows=()=>{const ancestors=shownAncestors();return rows.filter(row=>row.board_id!==selected&&!hasWork(row)&&!ancestors.has(row.board_id));};
  const railRows=()=>showEmpty?rows:selectableRows();
  // Retry and attention states stay expanded even when they carry a draft.
  const foldable=r=>!r.recovery&&!r.closed&&!r.unavailable&&!r.draft.sent&&!r.changed&&!attention(r)&&ready(r);
  // Closing an item or sending it back takes it out of the person's queue.
  const settles=r=>foldable(r)&&(r.draft.action==='send_back'||T.closes(r.item,r.item.kind==='decision'&&r.draft.choice?'answer':r.draft.action));
  const baseCount=(row,kind)=>kind==='task'?row.tasks:showDeferred?Object.values(records).filter(r=>r.role===row.board_id&&!r.closed&&!r.unavailable&&!r.item.sent_back&&T.category(r.item.kind)===kind).length:row.open[kind]||0;
  const tabsFor=row=>TABS.filter(kind=>kind!=='other'||row?.open.other||Object.values(records).some(r=>r.role===row?.board_id&&!r.closed&&T.category(r.item.kind)==='other'));
  const countOf=(row,kind)=>Math.max(0,baseCount(row,kind)-Object.values(records).filter(r=>r.role===row.board_id&&!r.item.sent_back&&T.category(r.item.kind)===kind&&(showDeferred||!r.item.deferred_at)&&settles(r)).length);
  const itemsLeft=row=>waiting(row).filter(r=>!settles(r)).length;
  // Actions the person cannot act on yet. They stay in the Actions tab.
  const onHold=row=>Object.values(records).filter(r=>r.role===row.board_id&&!r.closed&&!r.unavailable&&pending(r)&&!r.item.deferred_at&&!r.item.sent_back&&!settles(r));
  const waitingWords=n=>`${n} ${n===1?'action is':'actions are'} waiting on a trigger`;
  // Blockers are part of "items left": an agent is stuck until the person acts.
  const blockersOf=row=>waiting(row).filter(r=>r.item.blocking&&!settles(r));
  const urgent=r=>!!r.item.blocking&&asks(r);
  // A warning-colour pill with an icon, so it never relies on colour alone.
  function blockingMark(tag,cls,text){
    const mark=el(tag,`blocking-mark ${cls}`),svg=document.createElementNS('http://www.w3.org/2000/svg','svg'),shape=document.createElementNS(svg.namespaceURI,'path');
    svg.setAttribute('viewBox','0 0 12 12');svg.setAttribute('aria-hidden','true');
    shape.setAttribute('d','M3.8.5h4.4l3.3 3.3v4.4l-3.3 3.3H3.8L.5 8.2V3.8zM5.2 2.8v4h1.6v-4zm0 5v1.6h1.6V7.8z');
    shape.setAttribute('fill-rule','evenodd');svg.append(shape);mark.append(svg,el('span','',text));
    return mark;
  }
  // Opens the tab holding the first of these items and puts the focus on its card.
  function goToFirst(items){
    const kind=TABS.find(k=>items.some(r=>T.category(r.item.kind)===k));
    if(!kind||busy||answering)return;
    browse(selected,kind);
    const first=cards().find(c=>items.some(r=>key(r.role,r.item.id)===c.dataset.key));
    if(first)goToCard(first.dataset.key);
  }
  // Sent-back cards are not counted, but the tab keys still reach them.
  const hasOpen=kind=>{const row=rowFor(selected);return !!row&&(countOf(row,kind)>0||Object.values(records).some(r=>r.role===selected&&!r.closed&&r.item.sent_back&&T.category(r.item.kind)===kind));};
  const TAB_LABEL={decision:'Decisions',fyi:'FYIs',action:'Actions',todo:'Todos',task:'Tasks',other:'Other'},KIND_LABEL={decision:'Decision',fyi:'FYI',action:'Action',todo:'Todo',task:'Task',other:'Item'};
  function badge(kind,n){const b=el('span',`count-badge ${kind}${!n?' zero':''}`,String(n));b.setAttribute('aria-hidden','true');return b;}
  function updateBoardCounts(){
    const row=rowFor(selected),hero=document.querySelector('.hero-stat');
    if(!row||!hero)return;
    const left=itemsLeft(row),count=queued().filter(r=>r.role===selected).length;
    if(!hero.firstChild)hero.append(el('b','roll'),el('span'),el('b','q roll'),el('span','','queued'));
    const [remaining,label,queuedCount]=hero.children;
    roll(remaining,String(left));roll(queuedCount,String(count));
    label.textContent=left===1?'item left':'items left';
    // Zero alone would read as all done, so say what is still waiting.
    const held=left?[]:onHold(row);
    hero.setAttribute('aria-label',`${left} ${left===1?'item':'items'} left, ${count} queued${held.length?`, ${held.length} waiting`:''}`);
    const blockers=blockersOf(row),stat=hero.parentElement;
    let jump=stat.querySelector('.blocking-jump');
    if(!blockers.length)jump?.remove();
    else{
      if(!jump){
        jump=blockingMark('button','blocking-jump','');jump.type='button';jump.onclick=()=>goToFirst(blockersOf(rowFor(selected)));
        jump.dataset.tip='Go to the first blocking item';jump.dataset.act='blocking';stat.append(jump);
      }
      jump.querySelector('span').textContent=`${blockers.length} blocking`;
    }
    let later=stat.querySelector('.waiting-jump');
    if(!held.length)later?.remove();
    else{
      if(!later){
        later=button('',()=>goToFirst(onHold(rowFor(selected))),'pill later waiting-jump');
        later.dataset.tip='Go to the actions waiting on a trigger';later.dataset.act='waiting';stat.append(later);
      }
      later.textContent=`${held.length} waiting`;
    }
    for(const kind of TABS){
      const b=document.querySelector(`[data-tab="${kind}"]`),n=countOf(row,kind);
      if(!b)continue;
      b.querySelector('.count-badge').replaceWith(badge(kind,n));
      const needsAttention=Object.values(records).some(r=>r.role===selected&&T.category(r.item.kind)===kind&&attention(r));
      if(needsAttention)b.dataset.attention='true';else delete b.dataset.attention;
      b.querySelector('.tab-attention').hidden=!needsAttention;
      const blocking=blockers.filter(r=>T.category(r.item.kind)===kind).length;
      b.querySelector('.tab-blocking').hidden=!blocking;
      b.setAttribute('aria-label',`${TAB_LABEL[kind]}, ${n} open${blocking?`, ${blocking} blocking`:''}${needsAttention?', needs another look':''}`);
    }
  }
  function drawNav(){
    const boards=railRows(),kinds=TABS.filter(kind=>kind!=='other'||boards.some(row=>tabsFor(row).includes('other')));
    const selectable=new Set(boards.map(row=>row.board_id)),retained=new Set(selectable);
    for(const row of boards){
      for(let parent=rowFor(row.parent_board_id);parent&&!retained.has(parent.board_id);parent=rowFor(parent.parent_board_id)){
        retained.add(parent.board_id);
      }
    }
    const visible=rows.filter(row=>retained.has(row.board_id)).map(row=>({row,counts:kinds.map(kind=>[kind,countOf(row,kind)])}));
    const digits=visible.reduce((max,{counts})=>Math.max(max,...counts.map(([,count])=>String(count).length)),1);
    for(const id of ['desktop-nav','phone-nav']){
      // The list scrolls above the footer and is kept across redraws, so it holds its place.
      const nav=$(id),list=nav.querySelector('.rail-list'),scrolled=list.scrollTop;list.replaceChildren();
      nav.style.setProperty('--rail-count-digits',digits);
      nav.style.setProperty('--rail-count-kinds',kinds.length);
      if(boards.length){
        const legend=el('div','rail-legend'),labels=el('span','row-counts');
        legend.setAttribute('aria-hidden','true');
        for(const kind of kinds){const label=el('span','seg',kind==='task'?'Tk':TAB_LABEL[kind][0]);label.dataset.tip=TAB_LABEL[kind];labels.append(label);}
        legend.append(labels);list.append(legend);
      }
      let taskHeading=false;
      for(const {row,counts} of visible){
        if(row.task_owner&&!taskHeading){list.append(el('h3','rail-group','Tasks'));taskHeading=true;}
        let depth=0,parent=rowFor(row.parent_board_id),seen=new Set([row.board_id]);
        while(parent&&!seen.has(parent.board_id)){seen.add(parent.board_id);depth++;parent=rowFor(parent.parent_board_id);}
        if(!selectable.has(row.board_id)){
          const header=el('h3','rail-row rail-context');header.append(el('span','row-name',boardName(row)));
          header.style.paddingLeft=`${10+depth*16}px`;header.dataset.role=row.board_id;list.append(header);
          continue;
        }
        const n=counts.some(([,count])=>count>0),blocking=blockersOf(row).length;
        const b=button('',()=>{visit(row.board_id);if($('drawer').open)closeDrawer();},`rail-row${!n?' empty':''}`);
        const summary=counts.map(([kind,count])=>`${count} ${kind==='fyi'?'FYIs':TAB_LABEL[kind].toLowerCase()}`).join(', ');
        // Only open items count: a send left uncertain on an item that has since closed is not news.
        const flagged=Object.values(records).some(r=>r.role===row.board_id&&!r.closed&&!r.unavailable&&(isQueued(r)||attention(r)));
        const flagLabel='Queued response or needs another look';
        b.dataset.role=row.board_id;b.setAttribute('aria-current',String(selected===row.board_id));b.setAttribute('aria-label',`${labelFor(row.board_id)}, ${blocking?`${blocking} blocking, `:''}${summary}${flagged?', '+flagLabel:''}`);
        b.style.paddingLeft=`${10+depth*16}px`;
        if(depth)b.append(el('span','row-branch','↳'));
        b.append(el('span','row-name',boardName(row)));
        b.dataset.tip=`${row.name} · ${blocking?`${blocking} blocking · `:''}${summary}`;
        const dot=el('span',`queued-dot${flagged?'':' off'}`);
        dot.setAttribute('aria-hidden','true');
        if(flagged)dot.dataset.tip=flagLabel;
        const group=el('span','row-counts');
        group.setAttribute('aria-hidden','true');
        for(const [kind,count] of counts){
          const segment=el('span',`seg ${kind}${count?'':' zero'}`,String(count));
          segment.dataset.tip=`${count} ${count===1?KIND_LABEL[kind]:TAB_LABEL[kind]}`;
          group.append(segment);
        }
        if(blocking)b.append(blockingMark('span','row-blocking',String(blocking)));
        b.append(dot,group);
        list.append(b);
      }
      railFooter(nav);
      list.scrollTop=scrolled;
    }
    // The board list is behind this picker on a phone, so it speaks for the other boards.
    const trigger=$('drawer-trigger'),name=`${boardName(rowFor(selected))||'Boards'} ▾`;
    const elsewhere=rows.filter(row=>row.board_id!==selected).reduce((sum,row)=>sum+blockersOf(row).length,0);
    trigger.replaceChildren(el('span','trigger-name',name));
    if(elsewhere){
      trigger.append(blockingMark('span','trigger-blocking',`${elsewhere} blocking elsewhere`));
      trigger.setAttribute('aria-label',`${name}, ${elsewhere} blocking on other boards`);
    }else trigger.removeAttribute('aria-label');
  }
  function railFooter(nav){
    const hidden=emptyRows().length;
    const old=nav.querySelector('.rail-footer'),archivedScroll=old?.querySelector('.rail-archived ul')?.scrollTop;
    old?.remove();
    const foot=el('div','rail-footer');
    if(archivedRows.length)foot.append(archivedList());
    if(hidden){
      const fold=button('',()=>{
        showEmpty=!showEmpty;storage.save(showEmptyKey,showEmpty);render();
        nav.querySelector('.rail-fold')?.focus();
      },'rail-fold');
      const track=el('span','switch-track');track.setAttribute('aria-hidden','true');track.append(el('span','switch-thumb'));
      fold.append(el('span','fold-label','Show empty boards'),el('span','fold-count',String(hidden)),track);
      fold.setAttribute('role','switch');fold.setAttribute('aria-checked',String(showEmpty));
      fold.setAttribute('aria-label',`Show empty boards, ${hidden}`);
      fold.dataset.tip=showEmpty?'Fold boards with nothing open':'Boards with nothing open, deferred or sent back';
      foot.append(fold);
    }
    if(!foot.children.length)return;
    nav.append(foot);
    if(archivedScroll)foot.querySelector('.rail-archived ul').scrollTop=archivedScroll;
  }
  function archivedList(){
    const details=el('details','rail-archived');details.open=archivedOpen;
    details.addEventListener('toggle',()=>{archivedOpen=details.open;});
    details.append(el('summary','',`Archived boards (${archivedRows.length})`));
    const list=el('ul');
    for(const row of archivedRows){
      const item=el('li');item.dataset.role=row.board_id;
      const restore=button('Restore',()=>restoreBoard(row.board_id),'btn ghost rail-restore');
      restore.setAttribute('aria-label',`Restore ${row.name}`);restore.disabled=busy||expired;
      item.append(el('span','row-name',row.name),restore);list.append(item);
    }
    details.append(list);return details;
  }
  const canArchive=row=>!!row&&!!session?.can_respond&&(!row.external_key||!!session.archive_host_boards);
  async function setArchived(role,archived){
    if(busy||expired||archived&&!session?.can_respond)return false;
    busy=true;generation++;boardActionError='';render();
    try{
      await api(base(role)+(archived?'/archive':'/unarchive'),'POST');
      return true;
    }catch(e){
      boardActionError=archived?'Could not archive this board. Refresh and try again.':'Could not restore this board. Refresh and try again.';
      message(boardActionError);
      return false;
    }finally{
      busy=false;
      try{reconcile(await snapshot());}catch{render();}
      scheduleRefresh();
    }
  }
  async function archiveBoard(role){
    boardMenu=false;confirmArchive=0;
    if(await setArchived(role,true))message(`${archivedName(role)} archived. Restore it from Archived boards.`);
    $('main').focus({preventScroll:true});
  }
  async function restoreBoard(role){
    const name=archivedName(role);
    if(await setArchived(role,false)){
      message(`${name} restored.`);
      if(rowFor(role))browse(role,tab);
    }
  }
  const archivedName=role=>archivedRows.find(row=>row.board_id===role)?.name||boardName(rowFor(role))||'Board';
  function boardHeading(lede,row){
    const head=el('div','board-title');head.append(el('h1','',boardName(row)));
    lede.append(head);
    if(confirmArchive===row.board_id&&canArchive(row)){
      const confirm=el('div','archive-confirm');confirm.setAttribute('role','group');confirm.setAttribute('aria-label','Remove board');
      const text=el('p','',`Archive ${boardName(row)}? It leaves the rail. Its items and history are kept, and an agent posting to it brings it back.`);
      const yes=button('Archive board',()=>archiveBoard(row.board_id),'btn primary');yes.disabled=busy;
      const no=button('Cancel',()=>{confirmArchive=0;render();document.querySelector('.board-actions-trigger')?.focus();},'btn ghost');
      confirm.addEventListener('keydown',e=>{if(e.key==='Escape'){e.stopPropagation();no.click();}});
      const buttons=el('div','archive-confirm-buttons');buttons.append(yes,no);
      confirm.append(text,buttons);lede.append(confirm);
    }
  }
  // On a phone the toolbar has no room beside the tabs, so the menu rides at the end of the title row instead.
  function placeBoardMenu(main,bar,menu){
    if(!menu)return;
    const title=narrowHeader.matches&&main.querySelector('.board-title');
    (title||bar).append(menu);
  }
  // The ⋯ menu sits at the end of the toolbar. It holds History and Remove board, and is only drawn when it has an item.
  function boardMenuControl(row,{history=false}={}){
    const items=[];
    if(history)items.push({label:showHistory?'Hide history':'Show history',run(){showHistory=!showHistory;historyRequest=null;}});
    if(canArchive(row))items.push({label:'Remove board',run(){confirmArchive=row.board_id;}});
    if(!items.length)return null;
    const wrap=el('div','board-actions');
    const close=()=>{boardMenu=false;};
    const trigger=button('⋯',()=>{boardMenu=!boardMenu;confirmArchive=0;render();if(boardMenu)document.querySelector('.board-menu [role=menuitem]')?.focus();},'btn ghost icon-btn board-actions-trigger');
    trigger.setAttribute('aria-label','Board actions');trigger.setAttribute('aria-haspopup','menu');trigger.setAttribute('aria-expanded',String(boardMenu));trigger.dataset.tip='Board actions';
    wrap.append(trigger);
    if(boardMenu){
      const menu=el('div','board-menu');menu.setAttribute('role','menu');menu.setAttribute('aria-label','Board actions');
      for(const item of items){
        const entry=button(item.label,()=>{close();item.run();render();(confirmArchive?document.querySelector('.archive-confirm .btn.primary'):document.querySelector('.board-actions-trigger'))?.focus();},'board-menu-item');
        entry.setAttribute('role','menuitem');entry.tabIndex=-1;menu.append(entry);
      }
      menu.addEventListener('keydown',e=>{
        const nodes=[...menu.querySelectorAll('[role=menuitem]')],at=nodes.indexOf(document.activeElement);
        if(e.key==='Escape'){e.stopPropagation();close();render();document.querySelector('.board-actions-trigger')?.focus();}
        else if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();nodes[(at+(e.key==='ArrowDown'?1:nodes.length-1))%nodes.length].focus();}
        else if(e.key==='Home'||e.key==='End'){e.preventDefault();nodes[e.key==='Home'?0:nodes.length-1].focus();}
        else if(e.key==='Tab'){close();render();document.querySelector('.board-actions-trigger')?.focus();}
      });
      wrap.append(menu);
    }
    return wrap;
  }
  function selectBoard(role){
    if(role!==selected){
      resetHistory();
      for(const [k,r] of Object.entries(records)){
        if(!r.elsewhere)continue;
        if(r.recovery||r.draft.sent)delete r.elsewhere;
        else delete records[k];
      }
      clearNotice();boardMenu=false;confirmArchive=0;
      selected=role;persist();
      const settingsLink=$('settings-link');
      if(settingsLink)settingsLink.href=role?'/settings?board='+role:'/settings';
    }
  }
  function browse(role,kind){
    if(busy||answering)return;
    clearArrival();
    clearNotice();selectBoard(role);tab=tabsFor(rowFor(role)).includes(kind)?kind:'decision';resetHistory();kbKey='';expandedKey='';panelPinned=false;
    screen='browse';render();boardScroller().scrollTo(0,0);
  }
  function visit(role){browse(role,tab);}
  const taskBoards=new Map();
  const TASK_STATE={ready_to_release:'Ready to release',in_progress:'In progress',blocked:'Blocked',pending:'Pending',deferred:'Deferred'};
  const BLOCKER={aaron:'Aaron',external:'External',waiting_turn:'Waiting its turn',stuck:'Stuck'};
  function taskState(item){
    const fields=item.fields||{};
    return fields.effective_state||(fields.ready_to_release===true?'ready_to_release':fields.state)||item.state;
  }
  function taskPRSignals(evidence){
    if(!evidence.pr_available)return ['PR evidence unavailable'];
    const pr={open:evidence.pr_draft?'PR draft':'PR open',merged:'PR merged',closed:'PR closed without merge'}[evidence.pr_state]||'PR state unknown';
    const ci={passing:'CI passing',pending:'CI pending',failing:'CI failing',none:'No CI checks'}[evidence.ci_state]||'CI unknown';
    return [pr,ci,...(!evidence.fresh&&evidence.pr_state!=='merged'?['Stale evidence']:[])];
  }
  function taskCard(item){
    const fields=item.fields||{},evidence=fields.evidence||{},blocker=fields.blocker;
    const pr=evidence.pr_url||fields.pr_url,prSignals=pr?taskPRSignals(evidence):[];
    const current=taskState(item),dropped=[item.state,item.choice,item.outcome].includes('dropped');
    const state=item.terminal?(dropped?'Dropped':'Done'):(TASK_STATE[current]||'State unavailable');
    const card=el('details',`task-card${focusedTask===item.id?' focused':''}`),summary=el('summary');
    card.id=`decision-${item.id}`;card.open=expandedTasks.has(item.id);
    if(focusedTask===item.id)summary.setAttribute('aria-current','true');
    card.ontoggle=()=>{if(!card.isConnected)return;if(card.open)expandedTasks.add(item.id);else expandedTasks.delete(item.id);};
    summary.append(el('strong','',item.subject));
    const signals=el('span','task-signals');
    for(const label of [state,...prSignals,...(evidence.no_ci_override_active?['No CI override']:[])])signals.append(el('span','',label));
    summary.append(signals);
    const blockerText=blocker?.detail?`${BLOCKER[blocker.kind]||'Blocker'} · ${blocker.detail}`:'';
    if(!item.terminal&&current==='blocked'&&blockerText)summary.append(el('span','task-blocker',blockerText));
    const details=el('div','task-detail');
    if(item.body)details.append(L.markup(item.body,document,true));
    if(item.note)details.append(fmt('p','','Resolution note · '+item.note,true));
    if(!item.terminal&&blockerText)details.append(fmt('p','','Blocker · '+blockerText));
    if(!item.terminal&&fields.state&&fields.state!==current)details.append(el('p','',`Authored ${TASK_STATE[fields.state]||fields.state} · Effective ${state}`));
    if(fields.state_detail)details.append(el('p','',fields.state_detail));
    if(fields.work_link){
      const work=fields.work_link,availability=evidence.work_availability||'unknown';
      details.append(el('p','',`${work.kind==='plan_node'?'Plan node':'Role'} #${work.id} · ${availability}`));
      if(evidence.node_status)details.append(el('p','',`Plan status · ${evidence.node_status}`));
      if(evidence.role_status)details.append(el('p','',`Role status · ${evidence.role_status}`));
    }
    if(pr){
      details.append(fmt('p','',`${evidence.pr_source==='work_link'?'PR from linked work':'Tracked PR'} · ${pr}`));
      if(evidence.pr_head_sha)details.append(el('p','',`Head · ${evidence.pr_head_sha}`));
      if(evidence.observed_at)details.append(el('p','',`Observed · ${evidence.observed_at}`));
      if(evidence.pr_available)details.append(el('p','',evidence.fresh?'Fresh evidence':evidence.pr_state==='merged'?'Confirmed merge':'Stale observation'));
    }
    const evidenceSummary=fields.evidence_summary||evidence.summary;
    if(typeof evidenceSummary==='string'&&evidenceSummary)details.append(L.markup(evidenceSummary,document,true));
    if(evidence.no_ci_override_active)details.append(el('p','','No CI override'));
    else if(fields.allow_no_ci)details.append(el('p','',`No CI override inactive · ${evidence.no_ci_override_detail||'Current head eligibility is unverified'}`));
    card.append(summary,details);return card;
  }
  function taskGroup(title,items){
    const section=el('section','task-group');section.append(el('h2','',title));
    for(const item of items)section.append(taskCard(item));
    return section;
  }
  function revealFocus(id){
    const card=$(`decision-${id}`);
    if(!card)return false;
    card.classList.add('focused');
    (card.querySelector('summary')||card).focus({preventScroll:true});
    card.scrollIntoView({block:'nearest'});
    return true;
  }
  function resetHistory(){
    showHistory=false;showFinished=false;historyRequest=null;focusedTask=0;focusHistory=0;
    expandedTasks.clear();
  }
  function renderHistory(region,result){
    if(result.error){region.replaceChildren(el('p','subtle',result.error));return;}
    const {items,tasks}=result;
    if(!items){region.replaceChildren(el('p','subtle',tasks?'Loading finished tasks…':'Loading history…'));return;}
    if(!items.length){region.replaceChildren(el('p','subtle',tasks?'No finished tasks.':'No closed items.'));return;}
    if(tasks){region.replaceChildren(taskGroup('Finished',items));return;}
    region.replaceChildren();
    for(const item of items){
      const card=el('section','decision');card.id=`decision-${item.id}`;card.tabIndex=-1;
      card.append(el('p','state',item.outcome||item.state),fmt('h2','',item.subject),L.markup(item.body,document,true));
      const previous=changeBlock(item,'history:'+item.id);if(previous)card.append(previous);
      if(item.note)card.append(fmt('p','',item.note,true));
      region.append(card);
    }
  }
  async function loadHistory(result){
    try{
      const {items}=await T.readBoard(path=>api(path,'GET',undefined,AbortSignal.timeout(10000)),{id:result.role},
        {history:true,kind:result.tasks?T.taskKind:''});
      const openTasks=new Set((taskBoards.get(result.role)||[]).map(item=>item.id));
      result.items=items.filter(item=>item.terminal&&(result.tasks?!openTasks.has(item.id):item.kind!==T.taskKind));
      if(result.tasks)result.items.sort((a,b)=>Date.parse(b.updated_at)-Date.parse(a.updated_at)||b.id-a.id);
    }catch{
      result.error=result.tasks?'Finished tasks unavailable. Toggle Show finished to retry.':'History unavailable. Reopen it to retry.';
    }
    const region=$('board-history');
    if(historyRequest!==result||!region||finished||expired)return;
    for(const item of result.items||[])observeRedaction(item);
    renderHistory(region,result);
    if(focusHistory&&revealFocus(focusHistory))focusHistory=0;
  }
  function showBoardHistory(main,tasks){
    const region=el('div');region.id='board-history';region.setAttribute('aria-live','polite');main.append(region);
    const cursor=eventCursors.get(selected);
    if(historyRequest?.role!==selected||historyRequest.tasks!==tasks||historyRequest.cursor!==cursor){
      historyRequest={role:selected,tasks,cursor};
      void loadHistory(historyRequest);
    }
    renderHistory(region,historyRequest);
  }
  function renderTasks(main,bar){
    const toggle=button('Show finished',()=>{
      showFinished=!showFinished;historyRequest=null;focusHistory=0;
      if(!showFinished){
        const openIDs=new Set((taskBoards.get(selected)||[]).map(item=>item.id));
        for(const id of expandedTasks)if(!openIDs.has(id))expandedTasks.delete(id);
        if(!openIDs.has(focusedTask))focusedTask=0;
      }
      render();$('show-finished')?.focus({preventScroll:true});
    });
    toggle.id='show-finished';toggle.setAttribute('aria-pressed',String(showFinished));bar.append(toggle);
    placeBoardMenu(main,bar,boardMenuControl(rowFor(selected)));
    main.append(bar);
    const items=taskBoards.get(selected)||[],list=el('div','task-list');
    for(const [state,label] of Object.entries(TASK_STATE)){
      const group=items.filter(item=>taskState(item)===state);
      if(group.length)list.append(taskGroup(label,group));
    }
    const unknown=items.filter(item=>!Object.hasOwn(TASK_STATE,taskState(item)));
    if(unknown.length)list.append(taskGroup('State unavailable',unknown));
    if(!items.length)list.append(el('p','subtle','No open tasks.'));
    main.append(list);
    if(showFinished)showBoardHistory(main,true);
  }
  function renderCustom(main,r){
    const i=r.item,d=r.draft,definition=i.definition;
    const card=el('section','decision');card.id=`decision-${i.id}`;card.dataset.key=key(r.role,i.id);card.tabIndex=-1;
    const locked=busy||expired||!session?.can_respond||!!d.sent||r.closed;
    const meta=el('p','count');
    const stateLabel=el('span','state',r.elsewhere?'Resolved elsewhere':r.changed?changeLabel:r.status||(d.action?'Queued':i.prior_answer?reopenedLabel:'Open'));stateLabel.dataset.s=stateLabel.textContent;
    meta.append(el('span','kind',`${definition?.label||i.kind} #${i.id}`),stateLabel);
    const badge=changedBadge(i);if(badge)meta.append(badge);
    const tools=el('span','card-tools');
    const defer=button(i.deferred_at?'Restore':'Defer',()=>deferItem(r),'btn ghost');defer.disabled=locked;defer.dataset.act='defer';tools.append(defer);
    if(i.change_unread&&!i.read&&session?.can_respond){const read=button('Mark read',()=>setAttention(r,{read:true}),'btn ghost');read.disabled=locked;tools.append(read);}
    meta.append(tools);
    const canAnnotate=!locked&&i.transitions.some(t=>t.allow_annotations||t.feedback==='comment'||t.feedback==='answer');
    const field=(path,node)=>canAnnotate?selectable(r,path,node):node;
    const body=el('div','situation');body.append(field('body',L.markup(i.body,document,true)));
    card.append(meta,fmt('h2','',i.subject),body);
    const changes=changeBlock(i,key(r.role,i.id),{pending:pendingChange(r)});if(changes)card.append(changes);
    {const comments=!r.elsewhere&&sentComments(i);if(comments)card.append(comments);}
    if(r.elsewhere){
      paintReplyImages(card,r,true);
      if(r.recovery)card.append(button('Copy unsent note',()=>copyText(recoveryText(r))));
      main.append(card);return;
    }
    const actions=el('div','fyi-actions');
    let queued=null;
    function choose(action,choice=''){
      if(d.stale)return;
      clearNotice();forgetEdit(r);d.action=action;d.choice=choice;delete d.implicit;
      persist();render();
      if(choice==='other')$(`note-${i.id}`)?.focus();
    }
    for(const f of definition?.fields||[]){
      const value=i.fields?.[f.key];
      if(value===undefined||value===null)continue;
      const group=el('div','custom-field');group.append(el('h3','subtle',f.label||f.key));
      if(f.type==='options'){
        const answer=i.transitions.find(t=>t.feedback==='answer'&&t.options_field===f.key);
        for(const option of value.options||[]){
          const box=el('div','opt');
          for(const part of ['label','summary','upside','downside']){
            if(option[part])box.append(field(`${f.key}.${option.id}.${part}`,fmt(part==='label'?'strong':'p','',option[part],true)));
          }
          if(option.id===value.recommended&&value.reason)box.append(field(`${f.key}.reason`,fmt('p','',value.reason,true)));
          if(answer){
            const control=button('Choose '+option.label,()=>choose(answer.key,option.id));
            control.disabled=locked||!!d.stale;control.setAttribute('aria-pressed',String(d.action===answer.key&&d.choice===option.id));box.append(control);
          }
          group.append(box);
        }
        if(answer){const other=button('Something else',()=>choose(answer.key,'other'));other.disabled=locked||!!d.stale;group.append(other);}
      }else if(f.key==='command'){
        const command=el('div','command');command.append(el('pre','',value),button('Copy command',()=>copyText(value)));group.append(command);
      }else if(f.type==='text'){
        group.append(field('fields.'+f.key,fmt('p','',value,true)));
      }else group.append(el('p','',typeof value==='boolean'?(value?'Yes':'No'):String(value)));
      card.append(group);
    }
    for(const t of i.transitions){
      if(t.feedback==='answer'&&i.fields?.[t.options_field])continue;
      const control=button(ACTION_LABEL[t.key]||t.key,()=>choose(t.key));
      control.disabled=locked||!!d.stale;control.dataset.response=t.key;control.setAttribute('aria-pressed',String(d.action===t.key));actions.append(control);
    }
    if(actions.children.length)card.append(actions);
    if(i.transitions.length||d.note||d.sent||d.stale){
      const note=el('textarea'),label=el('label','','Note'),group=el('div','note');
      note.id=`note-${i.id}`;label.htmlFor=note.id;note.value=d.note;note.maxLength=4096;note.readOnly=locked;
      const hint=el('p','hint');
      const updateHint=()=>{hint.textContent=d.action&&!L.valid(i,d)?'Add a note or choose a valid response.':'';};
      note.oninput=()=>{
        d.note=note.value;clearNotice();
        const implicit=i.transitions.find(t=>t.feedback==='answer'&&!i.fields?.[t.options_field])||i.transitions.find(t=>t.feedback==='comment');
        if(implicit&&(!d.action||d.implicit)){
          const preferred=images(r).length&&!d.note.trim()?i.transitions.find(t=>t.feedback==='comment'):implicit;
          d.implicit=true;d.action=(d.note.trim()||anns(r).length||images(r).length)?preferred?.key||'':'';d.choice='';
        }
        for(const control of actions.children)control.setAttribute('aria-pressed',String(d.action===control.dataset.response));
        updateHint();queued?.update();persist();drawNav();updateBoardCounts();update();
      };
      updateHint();group.append(label,note,hint);mountReplyImages(group,note,r,locked);card.append(group);
    }
    if(d.stale){
      const stale=el('section','annotation-card');stale.append(el('strong','','Stale draft — review before sending'),pathText('p',d.stale.note));
      for(const annotation of d.stale.annotations||[])stale.append(el('blockquote','',annotation.quote),pathText('p',annotation.comment));
      stale.append(button('Remove stale draft',()=>{delete d.stale;persist();render();}));card.append(stale);
    }
    if(r.changed&&!d.stale)card.append(button('Reconfirm response',()=>{forgetEdit(r);persist();render();}));
    const clear=button('Clear queued response',()=>clearResponse(r),'clear');clear.disabled=locked;clear.dataset.act='undo';clear.dataset.keys='X';
    queued=willSend(r,clear,()=>!!(d.note||anns(r).length));card.append(queued.node);
    main.append(card);
  }
  function renderCard(main,r){
    if(T.category(r.item.kind)==='other'){renderCustom(main,r);return;}
    const i=r.item,d=r.draft,done=L.isCompletion(i.kind),started=!!i.started_at&&d.sent?.action!=='start',card=el('section',`decision${i.blocking?' blocking':''}${i.trigger_pending&&!started?' later':''}`);card.id=`decision-${i.id}`;
    const sentBack=i.sent_back;
    const responses=(i.kind==='fyi'?['comment','dismiss','comment_and_dismiss']:done&&!started?(i.kind==='todo'?['done','dropped','start','send_back']:['done','send_back']):[]).filter(action=>i.transitions.some(t=>t.key===action));
    // An item with a complete queued response folds to one line until you open it again.
    const k=key(r.role,i.id);
    if(r.elsewhere){
      card.classList.add('resolved-elsewhere');card.dataset.key=k;card.tabIndex=-1;
      const body=el('div','situation');body.append(L.markup(i.body,document,true));
      card.append(el('p','state','Resolved elsewhere'),fmt('h2','',i.subject),body);
      if(d.note.length||document.activeElement?.id===`note-${i.id}`){
        const label=el('label','','Unsent note'),text=el('textarea');
        text.id=`note-${i.id}`;label.htmlFor=text.id;text.defaultValue=d.note;text.readOnly=true;
        const note=el('div','note');note.append(label,text);card.append(note);
      }
      if(r.recovery||d.note.length||anns(r).length||d.stale)card.append(button('Copy unsent note',()=>copyText(recoveryText(r))));
      paintReplyImages(card,r,true);
      main.append(card);return;
    }
    if(foldable(r)&&expandedKey!==k){
      card.classList.add('collapsed');card.dataset.key=k;card.dataset.queued='true';card.tabIndex=0;
      if(responses.length)card.dataset.responseCount=String(responses.length);
      card.dataset.tip='Queued. Click or press Enter to change it.';card.dataset.keys='↵';
      const open=()=>{
        activateCard(k);expandedKey=k;render();
        const opened=document.getElementById(card.id);
        opened?.focus({preventScroll:true});opened?.scrollIntoView({block:'nearest'});
      };
      card.onclick=e=>{if(!e.target.closest('button'))open();};card.onkeydown=e=>{if(e.target===card&&e.key==='Enter'){e.preventDefault();open();}};
      const undo=button('Undo',()=>clearResponse(r),'btn ghost fold-undo');undo.dataset.tip='Clear this queued response';undo.dataset.keys='X';undo.disabled=busy||expired;
      const subject=fmt('span','fold-subject',i.subject);
      subject.textContent=subject.textContent;
      const kind=el('span','kind');
      kind.append(el('span','fold-kind',KIND_LABEL[i.kind]||'Decision'),` #${i.id}`);
      // A receipt that leaves the item open is not marked as finished.
      const unfinished=staysOpen(r),check=el('span',`fold-check${unfinished?' stays-open':''}`);
      check.setAttribute('aria-hidden','true');
      check.append($(unfinished?'receipt-comment':'receipt-check').content.cloneNode(true));
      card.append(check,kind,subject,el('span','fold-answer',outcome(r)),undo);
      main.append(card);return;
    }
    card.dataset.key=k;card.dataset.queued=String(!!(d.choice||d.action));card.tabIndex=-1;
    const count=el('p','count'),state=el('span','state',r.changed?changeLabel:started?'Started':attention(r)?'Needs another look':r.status||((d.choice||d.action)?'Queued':sentBack?'Sent back':i.deferred_at&&!i.read?'Unread':i.prior_answer?reopenedLabel:'Open'));state.dataset.s=state.textContent;
    count.append(el('span','kind',`${KIND_LABEL[i.kind]||'Decision'} #${i.id}`),state);if(i.deferred_at)count.append(el('span','pill later','Deferred'));{const badge=changedBadge(i);if(badge)count.append(badge);}
    const tools=el('span','card-tools'),defer=button(i.deferred_at?'Restore':'Defer',()=>deferItem(r),'btn ghost');defer.dataset.tip=i.deferred_at?'Bring this item back into the open list':'Park this item. It stays on the board, hidden until you show deferred.';defer.dataset.keys='E';defer.dataset.act='defer';defer.disabled=busy||expired||!session?.can_respond||!!d.sent;if(!sentBack)tools.append(defer);
    const canAnnotate=!i.setup&&(!done||annotatable(r));
    if(canAnnotate){const t=button('',()=>{panelPinned=true;openPanel(key(r.role,i.id));},'annotation-trigger');t.append('Annotations ',el('span',`count-badge${anns(r).length?'':' zero'}`,String(anns(r).length)));t.dataset.n=String(anns(r).length);t.dataset.tip='Select text in this item to comment on it or suggest a deletion';t.dataset.keys='A';t.dataset.act='annotate';tools.append(t);}
    if((i.kind==='fyi'||i.change_unread)&&!i.read&&session?.can_respond){
      const read=button('Mark read',()=>setAttention(r,{read:true}),'btn ghost');
      read.disabled=busy||expired||!!d.sent;tools.append(read);
    }
    const domainReady=i.setup&&i.kind==='fyi'&&domainHost&&reviewCommand&&i.subject==='Your board now lives at https://'+domainHost;
    count.append(tools);card.append(count,domainReady?el('h2','',i.subject):fmt('h2','',i.subject));const body=el('div','situation'),bodyMarkup=L.markup(i.body,document,true);body.append(canAnnotate?selectable(r,'body',bodyMarkup):bodyMarkup);card.append(body);{const changes=changeBlock(i,k,{pending:pendingChange(r)});if(changes)card.append(changes);}if(attention(r)&&r.status)card.append(el('p','hint item-status',r.status));
    if(domainReady&&!framed&&['127.0.0.1','localhost',localHost].includes(location.hostname)){
      const open=button('Open on the new address',()=>openReviewOnDomain(open));
      open.disabled=!session||expired;
      const help=el('p','subtle','To open the new address from a terminal, get a fresh review link. ');
      localReviewInstructions(help);body.append(open,help);
    }
    if(done){
      const meta=el('div','meta');if(i.blocking)meta.append(el('span','pill blocking','Blocking'));
      if(started&&i.trigger)meta.append(el('span','subtle',`Trigger: ${i.trigger}`));
      else if(i.trigger_pending)meta.append(el('span','pill later','Later'),el('span','subtle',`Waiting for: ${i.trigger}`));else if(i.trigger)meta.append(el('span','pill later','Ready'),el('span','subtle',`Trigger: ${i.trigger}`));
      if(meta.children.length)card.append(meta);
      if(i.command){
        if(i.setup&&i.subject.startsWith('Open Claude'))card.append(copyableStep(examplePrompt||i.command,'Example prompt','Copy example prompt'));
        else card.append(copyableStep(i.command,i.kind==='action'?'Step':'Command',`Copy step for ${KIND_LABEL[i.kind]} #${i.id}`));
      }
    }
    if(sentBack)card.append(sentBackReason(i));
    {const comments=sentComments(i);if(comments)card.append(comments);}
    card.onpointerdown=e=>{if(!e.target.closest('button,input,textarea')){activeItem=key(r.role,i.id);renderPanel();}};
    const locked=busy||expired||!session?.can_respond||!!d.sent;
    let confirm=null;
    const cannotConfirm=()=>locked||!!d.stale||!!(d.choice||d.action)&&!L.valid(i,d);
    const responseHelp=el('p','subtle');
    const responseHint=()=>{
      if(d.action&&d.action!=='comment')return boardWorkTip(d.action);
      if(sentBack)return `This is waiting on the agent. Add a comment, or ${i.kind==='todo'?'start, finish or drop it':'mark it Done'} if you changed your mind.`;
      if(responses.includes('send_back'))return `A note on its own is sent as a comment, and the ${i.kind} stays open.`;
      if(i.kind==='fyi')return 'Submit a note to send feedback and keep this FYI open.';
      if(i.setup)return 'Mark this done to skip it, or leave it open until the theme changes.';
      return 'Submit a note to send feedback to the agent and keep this open.';
    };
    const changed=()=>{
      clearNotice();r.status='';r.attention=false;card.querySelector('.item-status')?.remove();persist();
      hint.textContent=L.noteError(i,d);hint.hidden=!hint.textContent;
      state.textContent=r.changed?changeLabel:(d.action||d.choice)?'Queued':sentBack?'Sent back':started?'Started':i.prior_answer?reopenedLabel:'Open';
      if(done)label.textContent=noteLabel();state.dataset.s=state.textContent;
      card.dataset.queued=String(!!(d.action||d.choice));clear.hidden=!(r.changed||d.action||d.choice);queued.update();
      if(confirm)confirm.disabled=cannotConfirm();
      for(const b of card.querySelectorAll('.fyi-actions button'))b.setAttribute('aria-pressed',String(d.action===b.dataset.response));
      if(responses.length)responseHelp.textContent=responseHint();
      drawNav();updateBoardCounts();update();
    };
    if(i.kind==='decision'&&i.structured){
      const options=el('fieldset','options');options.setAttribute('aria-label',i.subject);
      const choices=i.setup?i.structured.options:[...i.structured.options,{id:'other',label:'Something else'}];
      for(const [n,o] of choices.entries()){
        const label=el('div',`opt${o.id==='other'?' other':''}${o.id===i.structured.recommended?' recommended':''}`),input=el('input');
        label.dataset.choice=String(n+1);
        label.onclick=e=>{
          if(locked||e.target===input||e.target.closest('a,button,mark')||getSelection()?.toString().trim())return;
          input.click();
        };
        input.type='radio';input.name=`choice-${i.id}`;input.value=o.id;input.setAttribute('aria-label',o.label);input.checked=d.choice===o.id;input.disabled=locked||!i.transitions.some(t=>t.key==='answer');
        input.onchange=()=>{
          d.choice=o.id;delete r.previousChoice;card.querySelector('.previous-response')?.remove();changed();
          if(foldable(r))settle(r,label,label.querySelector('.opt-label'));
          else if(o.id==='other')text.focus();
        };
        const ob=el('div','opt-body'),head=el('div','opt-head');head.append(o.id==='other'?el('span','opt-label',o.label):selectable(r,`options.${o.id}.label`,fmt('span','opt-label',o.label,true)));ob.append(head);
        if(o.summary)ob.append(selectable(r,`options.${o.id}.summary`,fmt('div','',o.summary,true)));for(const [k,v]of [['Upside',o.upside],['Downside',o.downside]])if(v){const trade=el('div','trade');trade.append(el('span',k==='Upside'?'k up':'k down',k),selectable(r,`options.${o.id}.${k.toLowerCase()}`,fmt('span','',v,true)));ob.append(trade);}

        if(o.id===i.structured.recommended&&i.structured.reason){const why=el('div','why');if(!i.setup)why.append(el('span','','Why the agent recommends it: '));why.append(selectable(r,'reason',fmt('span','',i.structured.reason,true)));ob.append(why);}
        const k=el('span','kbd opt-key',String(n+1));k.setAttribute('aria-hidden','true');k.dataset.tip=`Press ${n+1} to pick this option`;
        const side=el('span','opt-side');if(o.id===i.structured.recommended)side.append(el('span','pill rec-pill','Recommended'));side.append(k);label.append(input,ob,side);options.append(label);
      }
      card.append(options);
    }
    if(i.resolution_note)card.append(fmt('p','',i.resolution_note,true));
    const noteLabel=()=>sentBack?'Add a comment':d.action==='send_back'?'Why are you sending this back? (required)':'Note (optional)';
    const note=el('div','note'),label=el('label','',done?noteLabel():i.kind==='decision'&&!i.structured?'General comment / your answer (required)':'General comment'+(i.structured?' (required for Something else)':'')),text=el('textarea');text.id=`note-${i.id}`;label.htmlFor=text.id;text.value=d.note;text.disabled=locked;text.maxLength=4096;
    const noteAction=()=>d.note.trim()||images(r).length||anns(r).length?'comment':'';
    text.oninput=()=>{
      expandedKey=k;d.note=text.value;
      if(done&&(!d.action||d.action==='comment'))d.action=noteAction();
      if(i.kind==='fyi'){
        if(!d.action&&d.note.trim()){d.action='comment';d.implicit=true;}
        else if(d.implicit&&d.action==='comment'&&!d.note.trim()&&!anns(r).length&&!images(r).length){d.action='';delete d.implicit;}
      }
      if(i.kind==='decision'&&!i.structured&&d.action!=='comment')d.choice=d.note.trim()?'other':'';
      changed();
    };
    const asksDetails=i.setup&&i.structured?.options.some(o=>o.id==='named');
    if(asksDetails)label.textContent='Preference details';
    note.append(label,text);mountReplyImages(note,text,r,locked);if(!i.setup||asksDetails||i.kind==='fyi')card.append(note);
    const hint=el('p','hint',L.noteError(i,d));hint.hidden=!hint.textContent;hint.setAttribute('role','alert');card.append(hint);
    if(i.kind==='decision'&&!i.structured&&d.action==='comment'){const answer=button('Use general comment as answer',()=>{d.choice='other';d.action='';delete d.implicit;persist();render();});answer.disabled=locked;card.append(answer);}
    if(responses.length){
      const actions=el('div','fyi-actions');
      for(const [index,action] of responses.entries()){
        const number=String(index+1);
        const label=el('span','',ACTION_LABEL[action]);
        const b=button('',()=>{
          clearNotice();r.attention=false;r.status='';
          // A press always leaves this response chosen; only Clear queued response removes it.
          d.action=action;
          delete d.implicit;delete d.action_id;
          if(d.action==='dismiss'&&(d.note.trim()||anns(r).length||images(r).length))d.action='comment_and_dismiss';
          persist();
          // Send back needs a reason, so put the person in the box that takes it.
          if(d.action==='send_back'&&!L.valid(i,d)){expandedKey=k;render();document.getElementById('note-'+i.id)?.focus();return;}
          if(foldable(r)){
            if(settles(r))b.setAttribute('aria-pressed','true');
            settle(r,b,label);
          }else render();
        });
        b.disabled=locked;b.setAttribute('aria-pressed',String(d.action===action));
        b.setAttribute('aria-keyshortcuts',number);
        b.dataset.response=action;b.dataset.choice=number;b.dataset.keys=number;b.dataset.tip=boardWorkTip(action);
        const chip=el('span','kbd',number);chip.setAttribute('aria-hidden','true');b.append(label,chip);
        actions.append(b);
      }
      responseHelp.textContent=responseHint();card.append(actions,responseHelp);
    }
    if(d.stale){const recovery=el('section','annotation-card');recovery.append(el('strong','','Stale draft — review before sending'),pathText('p',d.stale.note));for(const a of d.stale.annotations||[])recovery.append(el('blockquote','',a.quote),pathText('p',a.comment));recovery.append(button('Remove stale draft',()=>{delete d.stale;persist();render();}),button('Copy stale draft',async()=>{const text=JSON.stringify(d.stale,null,2);try{await navigator.clipboard.writeText(text);}catch{$('copy-fallback').hidden=false;$('copy-fallback').value=text;$('copy-fallback').select();}}));card.append(recovery);}
    if(d.sent&&!attention(r))card.append(el('p','hint','Result unconfirmed. Retry this exact response before editing it.'));
    if(r.changed){
      if(r.previousChoice&&!i.structured?.options.some(option=>option.id===d.choice)){
        card.append(el('p','hint previous-response',`Previous response: ${r.previousChoice}. Choose an available option to reconfirm.`));
      }
      confirm=button('Reconfirm response',()=>{forgetEdit(r);persist();render();});
      confirm.disabled=cannotConfirm();
      card.append(confirm);
    }
    const clear=button(r.changed&&!d.choice&&!d.action?'Clear draft':'Clear queued response',()=>clearResponse(r),'clear');clear.disabled=locked;clear.hidden=!(r.changed||d.choice||d.action);clear.dataset.act='undo';clear.dataset.keys='X';
    const queued=willSend(r,clear);card.append(queued.node);
    const fa=card.querySelector('.fyi-actions');if(fa){const row=el('div','action-row'),help=fa.nextElementSibling;const note=card.querySelector('.note');if(note)note.before(row);else card.append(row);row.append(fa);if(help?.classList.contains('subtle'))row.append(help);}
    main.append(card);
  }
  function renderReview(main){
    const heading=el('section','lede');heading.append(el('h1','','Queued responses'),el('p','subtle queued-explainer','Answers you’ve chosen but not sent yet. Agents see them when you press Submit. Change one on its board, or clear it to leave the item open.'));main.append(heading);
    main.append(button('← Keep reviewing boards',()=>{screen='browse';render();}));
    const groups=new Map();for(const r of queued()){if(!groups.has(r.role))groups.set(r.role,[]);groups.get(r.role).push(r);}
    for(const [role,items]of groups){
      const group=el('section','review-group');group.append(el('h2','',labelFor(role)));
      for(const r of items){
        const i=r.item,d=r.draft,row=el('section','receipt');row.dataset.key=key(role,i.id);const words=el('p','subtle',outcome(r));words.dataset.outcome='';row.append(el('strong','',`#${i.id} ${i.subject}`),words);
        if(d.note)row.append(fmt('p','',d.note,true));
        paintReplyImages(row,r,true);
        if(i.resolution_note)row.append(fmt('p','',i.resolution_note,true));
        for(const a of anns(r)){const entry=el('div','annotation-card');entry.append(el('strong','',a.type==='DELETION'?'Delete suggestion':'Comment'),el('blockquote','',a.quote));if(a.comment)entry.append(pathText('p',a.comment));row.append(entry);}
        const status=r.unavailable||!rowFor(role)?'Board unavailable. Retry to confirm any uncertain response.':r.changed?changeLabel:r.status||L.noteError(i,d);if(status)row.append(el('p','hint',status));
        const actions=el('div','review-actions');
        if(rowFor(role)&&!r.unavailable&&!r.closed)actions.append(button('Edit on board',()=>{clearNotice();selectBoard(role);tab=T.category(i.kind);screen='browse';render();document.getElementById(`decision-${i.id}`)?.scrollIntoView();}));
        const clear=button('Clear queued response',()=>{discardImages(r);r.draft=draft();forgetEdit(r);persist();render();});clear.disabled=busy||!!d.sent;actions.append(clear);row.append(actions);group.append(row);
      }main.append(group);
    }
    if(!groups.size)main.append(el('p','subtle','Nothing queued.'));
  }
  function selectTab(kind){
    if(busy)return;
    browse(selected,kind);
    document.querySelector(`[data-tab="${kind}"]`)?.focus({preventScroll:true});
  }
  // A details block in item text stays open when its card is built again.
  const detailsKeys=()=>[...document.querySelectorAll('#main .md details')].map(node=>{
    const host=node.closest('.decision,.task-card');
    return [node,`${host?.id||host?.dataset.key}|${[...host?.querySelectorAll('.md details')||[]].indexOf(node)}|${node.querySelector('summary')?.textContent||''}`];
  });
  function render(changed=null){
    requestAnimationFrame(markStuck);
    if(finished)return;
    if(!changed)toolbar.hidden=true;
    const previousStat=$('main').querySelector('.stat-row');
    const openDetails=new Set(detailsKeys().filter(([node])=>node.open).map(([,id])=>id));
    const main=changed?document.createDocumentFragment():$('main');
    main.replaceChildren();drawNav();
    if(screen==='review')renderReview(main);
    else {
      const row=rowFor(selected),lede=el('section','lede');main.append(lede);
      if(!row){
        lede.append(el('h1','','No visible boards'),el('p','intro','Paste this prompt into Claude or Codex to have your agent post a sample item.'));
        if(examplePrompt)lede.append(copyableStep(examplePrompt,'Example prompt','Copy example prompt'));
        if(queued().length)lede.append(button('Review queued responses',()=>{screen='review';render();}));
      }
      else {
        boardHeading(lede,row);lede.append(el('p','subtle','Pick responses to queue. Anything you leave alone stays open.'));
        const stat=previousStat?.dataset.board===String(selected)?previousStat:el('div','stat-row');
        if(!stat.firstChild){const hero=el('div','hero-stat');hero.setAttribute('role','status');stat.append(hero);}
        stat.dataset.board=stat.firstChild.dataset.board=String(selected);lede.append(stat);
        const visible=Object.values(records).filter(r=>r.role===selected&&(!r.closed||r.elsewhere)&&!r.unavailable&&(showDeferred||!r.item.deferred_at)&&T.category(r.item.kind)===tab);
        visible.sort((a,b)=>urgent(b)-urgent(a)||cardOrder.get(key(a.role,a.item.id))-cardOrder.get(key(b.role,b.item.id)));
        const bar=el('div','toolbar'),tabs=el('div','tabs');tabs.setAttribute('role','tablist');tabs.setAttribute('aria-label','Board items');
        for(const kind of tabsFor(row)){
          const b=button('',()=>selectTab(kind));
          b.setAttribute('role','tab');b.setAttribute('aria-selected',String(tab===kind));
          b.dataset.tab=kind;b.dataset.tip=TAB_TIPS[kind];b.dataset.keys='[ ]';
          const mark=blockingMark('span','tab-blocking','');mark.setAttribute('aria-hidden','true');mark.hidden=true;
          b.append(el('span','',TAB_LABEL[kind]),badge(kind,0),mark,el('span','tab-attention','•'));tabs.append(b);
        }
        bar.append(tabs,el('span','spacer'));
        if(tab==='task')renderTasks(main,bar);
        else renderResponses(main,row,bar,visible);
      }
    }
    renderRecovery(main);
    const retained=changed?applyLiveLayout(main,changed):null;
    for(const [node,id] of detailsKeys())if(openDetails.has(id))node.open=true;
    updateBoardCounts();update();paintHighlights(retained);
    if(!changed||!composer)renderPanel();
    applyKb(false);
    paintArrival(activeCard());
  }
  function renderResponses(main,row,bar,visible){
    const parked=deferredCount();
    // Show deferred appears only when something is parked, or while parked items are shown so they can be hidden again.
    if(parked||showDeferred){const visibility=button(`${showDeferred?'Hide':'Show'} deferred (${parked})`,toggleDeferred,'btn ghost');visibility.setAttribute('aria-pressed',String(showDeferred));visibility.dataset.tip='Deferred items are parked, not answered';visibility.dataset.keys='D';visibility.dataset.act='deferred';bar.append(visibility);}
    placeBoardMenu(main,bar,boardMenuControl(row,{history:!!(row.closed||showHistory)}));
    main.append(bar);
    if(showHistory){
      showBoardHistory(main,false);
      return;
    }
    if(!visible.length){
      const empty=el('section','decision empty-state'),hint=el('p','subtle'),hasOpenItems=total(row)>0,needsYou=waiting(row).length>0;
      const held=needsYou?0:onHold(row).length;
      const noItems=held?`Nothing needs you now. ${waitingWords(held)}, in the Actions tab.`:'This board has nothing waiting on you.';
      hint.append(el('span','desktop-empty-hint',needsYou?'Try another tab, or show deferred items.':noItems),el('span','phone-empty-hint',held?noItems:parked&&!showDeferred?'Use the ⋯ menu to show deferred items.':needsYou||parked?'Try another tab.':noItems));
      empty.append(el('h2','',hasOpenItems?`No open ${TAB_LABEL[tab].toLowerCase()}`:`Nothing open for ${boardName(row)}`),hint);main.append(empty);
    }
    for(const r of visible)renderCard(main,r);
  }
  // Retained cards stay connected so native selection, cursor and composition
  // survive an arrival elsewhere. Only revised cards need new controls.
  function applyLiveLayout(next,changed){
    const main=$('main'),oldCards=new Map(cards().map(card=>[card.dataset.key,card]));
    const retained=new Set();
    const children=[...next.children].map(node=>{
      const old=node.classList.contains('decision')?oldCards.get(node.dataset.key):null;
      if(!old)return node;
      if(!changed.has(node.dataset.key)){retained.add(node.dataset.key);return old;}
      if(old.classList.contains('focused'))node.classList.add('focused');
      return node;
    });
    const keep=new Set(children);
    for(const child of [...main.children])if(!keep.has(child))child.remove();
    let cursor=main.firstElementChild;
    for(const child of children){
      if(child===cursor)cursor=cursor.nextElementSibling;
      else main.insertBefore(child,cursor);
    }
    return retained;
  }
  // The card being read: the focused one if it is on screen, else the first one there that did not just change.
  function readingCard(focused,changed){
    const scroller=boardScroller(),bar=$('main').querySelector('.toolbar');
    const top=scroller.getBoundingClientRect().top+(bar?.offsetHeight||0),bottom=Math.min(innerHeight,scroller.getBoundingClientRect().bottom);
    const visible=card=>{const box=card.getBoundingClientRect();return box.bottom>top&&box.top<bottom;};
    const own=focused?.closest('#main .decision[data-key]');
    if(own&&visible(own))return own;
    // While the counts are still in view, let the header stay put so a new blocker is seen.
    const stat=$('main').querySelector('.stat-row');
    if(scroller.scrollTop<=0||stat&&visible(stat))return null;
    const shown=cards().filter(visible);
    return shown.find(card=>!changed?.has(card.dataset.key))||shown[0]||null;
  }
  function preserveView(renderUpdate,changed){
    const focused=document.activeElement;
    const root=focused?.closest('[data-role], .decision[data-key], .receipt[data-key], .task-card, #main, #annotation-panel, #sheet-content');
    const rootID=root?.id;
    const role=root?.dataset.role,record=root?.dataset.key,navID=role&&root.parentElement.id;
    const selector='button, a, input, textarea, summary, [tabindex]';
    const controls=root?[...root.querySelectorAll(selector)]:[];
    const index=controls.indexOf(focused);
    const caret=typeof focused?.selectionStart==='number'?[focused.selectionStart,focused.selectionEnd,focused.selectionDirection]:null;
    const offsets=[$('desktop-list'),$('phone-list'),$('annotation-panel'),$('sheet-content'),boardScroller()]
      .map(node=>[node,node.scrollLeft,node.scrollTop]);
    // Hold the focused control itself: its card can grow above it when it is edited.
    const anchor=readingCard(focused,changed),typing=!!anchor?.contains(focused);
    const anchorTop=(typing?focused:anchor)?.getBoundingClientRect().top;
    const order=cards().map(card=>card.dataset.key);
    renderUpdate();
    // A node moved to a new place stays connected but loses the focus.
    if(focused&&(!focused.isConnected||document.activeElement===document.body)){
      const updatedRoot=rootID?$(rootID):role?$(navID).querySelector(`button[data-role="${role}"]`):record?$('main').querySelector(`.receipt[data-key="${record}"]`):null;
      const tab=focused.dataset.tab,action=focused.dataset.act,field=focused.dataset.field;
      const attr=(name,value)=>`[data-${name}="${CSS.escape(value)}"]`;
      const replacement=(focused.id&&$(focused.id))||(focused===root?updatedRoot:null)
        ||(tab&&updatedRoot?.querySelector(attr('tab',tab)))
        ||(action&&updatedRoot?.querySelector(attr('act',action)))
        ||(field&&updatedRoot?.querySelector(attr('field',field)))
        ||(focused.type==='radio'&&updatedRoot?.querySelector(`input[value="${CSS.escape(focused.value)}"]`))
        ||(index>=0&&updatedRoot?.querySelectorAll(selector)[index])||updatedRoot
        ||(root?.classList.contains('decision')&&activeCard());
      restoringFocus=true;
      replacement?.focus({preventScroll:true});
      restoringFocus=false;
      if(caret&&typeof replacement?.selectionStart==='number')replacement.setSelectionRange(...caret);
    }
    for(const [node,left,top] of offsets)if(node.scrollLeft!==left||node.scrollTop!==top)node.scrollTo({left,top,behavior:'instant'});
    // Blockers go to the top; when cards change places, the one being read stays where it was on screen.
    const now=anchor?cards():[],card=now.find(c=>c.dataset.key===anchor?.dataset.key);
    if(card&&now.map(c=>c.dataset.key).join()!==order.join()){
      const held=typing&&card.contains(document.activeElement)?document.activeElement:card;
      boardScroller().scrollBy({top:held.getBoundingClientRect().top-anchorTop,behavior:'instant'});
    }
  }
  function flagLiveEdit(r,revision){
    const d=r.draft;
    if(!r.changed){
      r.previousChoice=r.item.structured?.options.find(option=>option.id===d.choice)?.label;
      r.changedFrom=revision;
      r.changed=true;
    }
    if(anns(r).length&&!d.sent){
      retainStaleAnnotations(d,revision,anns(r));
      d.annotations=[];
    }
  }
  function retainStaleAnnotations(d,revision,annotations){
    const old=d.stale;
    const previous=(old?.annotations||[]).map(a=>({...a,revision:a.revision??old.revision}));
    d.stale={revision,note:old?.note||d.note,
      annotations:[...previous,...annotations.map(a=>({...a,revision:a.revision??revision}))]};
  }
  function saveClosedComposer(k,r){
    if(composer?.record!==k)return;
    if(composer.comment.length){
      retainStaleAnnotations(r.draft,composer.revision,[composer]);
    }
    composer=null;selectionDraft=null;toolbar.hidden=true;
  }
  function observeRedaction(item){
    const through=item.redacted_through_revision;
    if(!through||through<=(redactions.get(item.id)||0))return;
    redactions.set(item.id,through);
    for(const cached of changeCache.keys()){
      const [id,revision]=cached.split(':').map(Number);
      if(id===item.id&&revision<=through+1)changeCache.delete(cached);
    }
    const fallback=$('copy-fallback');
    fallback.value='';fallback.hidden=true;
  }
  const receiptLookups=new WeakSet();
  async function recoverRedactedResponse(r,d,sent){
    if(receiptLookups.has(d))return;
    receiptLookups.add(d);
    try{
      const receipt=await api(base(r.role)+'/receipts/'+encodeURIComponent(sent.action_id),'GET',undefined,AbortSignal.timeout(5000));
      if(r.draft!==d||receipt.item?.id!==r.item.id||receipt.action_id!==sent.action_id)return;
      // The receipt confirms the frozen payload only. Keep feedback that was
      // already moved to recovery and never sent with it.
      discardImages(r);r.draft={...draft(),note:d.note===sent.note?'':d.note,...(d.stale?{stale:d.stale}:{})};
      if(r.closed)recover(r);else forgetEdit(r);
      r.status='Response sent';
    }catch(e){
      if(e.status!==404||r.draft!==d)return;
      delete d.sent;delete d.sentRedacted;
      if(r.closed)recover(r);
    }finally{
      receiptLookups.delete(d);
      if(!finished&&!expired){persist();render(new Set([key(r.role,r.item.id)]));}
    }
  }
  function cleanDraftRedaction(r,item){
    const through=item.redacted_through_revision;
    if(!through)return false;
    const k=key(r.role,r.item.id),d=r.draft;
    const covered=revision=>!revision||revision<=through;
    const scrub=({quote,prefix,suffix,selected_text_hash,...a})=>a;
    const hasSource=a=>a.quote!==undefined||a.prefix!==undefined||a.suffix!==undefined||a.selected_text_hash!==undefined;
    const oldAnnotations=covered(r.item.revision)?anns(r):[];
    const oldComposer=composer?.record===k&&covered(composer.revision)?composer:null;
    let changed=false;
    const oldImages=images(r).filter(image=>covered(image.revision));
    if(oldImages.length){
      for(const image of oldImages)dropImage(r,image);
      d.images=images(r).filter(image=>!covered(image.revision));imageFeedback(r);changed=true;
    }
    if(oldAnnotations.length||oldComposer){
      retainStaleAnnotations(d,r.item.revision,[...oldAnnotations.map(scrub),...(oldComposer?.comment?[scrub(oldComposer)]:[])]);
      d.annotations=[];
      if(d.implicit&&!d.note.trim()&&!d.choice){delete d.action;delete d.implicit;}
      if(oldComposer)composer=null;
      changed=true;
    }
    if(d.stale?.annotations?.some(a=>covered(a.revision??d.stale.revision)&&hasSource(a))){
      d.stale.annotations=d.stale.annotations.map(a=>covered(a.revision??d.stale.revision)?scrub(a):a);
      changed=true;
    }
    if(selectionDraft?.record===k&&covered(selectionDraft.revision)){
      selectionDraft=null;toolbar.hidden=true;changed=true;
    }
    if(r.previousChoice&&covered(r.changedFrom)){delete r.previousChoice;changed=true;}
    if(d.sent&&covered(d.sent.expected_revision)&&(d.sent.annotations?.length||d.sent.attachment_ids?.length)){
      delete d.sent.annotations;delete d.sent.attachment_ids;d.sentRedacted=true;changed=true;
    }
    if(d.sentRedacted&&d.sent)void recoverRedactedResponse(r,d,d.sent);
    return changed;
  }
  function reconcile(next,{live=false,initial=false,paint=true}={}){
    const signature=JSON.stringify(next);
    if(live&&acceptedSnapshot===signature&&(!historyRequest||historyRequest.cursor===eventCursors.get(historyRequest.role))){
      for(const r of Object.values(records)){
        if(r.draft.sentRedacted&&r.draft.sent)void recoverRedactedResponse(r,r.draft,r.draft.sent);
      }
      return;
    }
    rows=next.rows.filter(row=>!next.unavailable.includes(row.board_id));acceptedSnapshot=signature;
    archivedRows=next.archived||[];
    taskBoards.clear();
    for(const board of next.boards)taskBoards.set(board.role,board.items.filter(item=>item.kind===T.taskKind&&!item.terminal));
    const changed=new Set(),archivedIds=new Set(archivedRows.map(row=>row.board_id));
    const latest=new Map(next.boards.flatMap(b=>L.order(b.items.filter(item=>!item.terminal&&item.kind!==T.taskKind)).map(item=>[key(b.role,item.id),{role:b.role,item}])));
    const historical=new Map((next.retainedItems||[]).map(item=>[key(item.board_id,item.id),item]));
    for(const {item} of latest.values())observeRedaction(item);
    for(const item of historical.values())observeRedaction(item);
    for(const [k,r] of Object.entries(records)){
      if(archivedIds.has(r.role)){
        r.archived=true;
        const item=historical.get(k);
        if(item?.redacted_through_revision){
          cleanDraftRedaction(r,item);
          if(r.item.revision<=item.redacted_through_revision)r.item=item;
        }
        continue;
      }
      if(r.archived){delete r.archived;changed.add(k);}
      if(r.status?.startsWith('Item changed.')){r.attention=true;r.status='Item changed. Review this version and choose your response again.';}
      if(r.status==='invalid'){r.attention=true;r.status='Could not save this response. Check it and try again.';}
      const unavailable=!rowFor(r.role)||next.unavailable.includes(r.role);
      const current=latest.get(k);
      const redaction=current?.item||historical.get(k);
      // A fresh install reuses board and item IDs. A draft saved for another item with the same ID is stale.
      if(current&&r.item.created_at&&current.item.created_at&&r.item.created_at!==current.item.created_at){
        discardImages(r);delete records[k];changed.add(k);
        continue;
      }
      if(unavailable||!current){
        if(!r.closed||!!r.unavailable!==unavailable)changed.add(k);
        saveClosedComposer(k,r);
        if(redaction?.redacted_through_revision){
          if(cleanDraftRedaction(r,redaction))changed.add(k);
          if(r.item.revision<=redaction.redacted_through_revision){
            r.item=redaction;changed.add(k);
          }
        }
        if(!initial&&!unavailable&&!r.closed&&r.role===selected)r.elsewhere=true;
        if(initial||unavailable)delete r.elsewhere;
        if(!r.closed||initial||unavailable)recover(r);
        r.unavailable=unavailable;r.closed=true;
        continue;
      }
      const owner=rowFor(r.role),item=current.item;
      if(r.closed&&!r.elsewhere&&!r.unavailable&&(r.recovery||r.status&&r.item.revision===item.revision)){
        if(cleanDraftRedaction(r,item))changed.add(k);
        if(r.item.revision<=item.redacted_through_revision){r.item=item;changed.add(k);}
        continue;
      }
      if(r.closed||r.unavailable||JSON.stringify(r.item)!==JSON.stringify(item))changed.add(k);
      const previous=r.item.revision;
      const edited=previous!==item.revision;
      // A closed card that comes back open at a new revision was reopened; its old result no longer applies.
      if(r.closed&&edited){r.status='';r.attention=false;}
      if(r.legacy){
        if(item.kind==='decision'&&r.draft.action==='answer'&&!r.draft.choice&&r.draft.note.trim())r.draft.choice='other';
        delete r.legacy;
      }
      if(edited&&(r.draft.choice||r.draft.action||r.draft.note.length||anns(r).length||composer?.record===k))flagLiveEdit(r,previous);
      if(cleanDraftRedaction(r,item))changed.add(k);
      if(!edited&&composer?.record===k&&composer.revision===previous)composer.revision=item.revision;
      if(selectionDraft?.record===k){
        if(edited&&!composer){toolbar.hidden=true;selectionDraft=null;}
        else if(!edited&&selectionDraft.revision===previous)selectionDraft.revision=item.revision;
      }
      r.item=item;r.boardName=owner.name;
      r.closed=false;r.unavailable=false;r.recovery=false;delete r.elsewhere;
    }
    for(const [k,b] of latest){
      if(!cardOrder.has(k))cardOrder.set(k,cardOrder.size);
      if(!records[k])records[k]={role:b.role,boardName:rowFor(b.role).name,item:b.item,draft:draft()};
    }
    if(!rowFor(selected)||next.unavailable.includes(selected))selectBoard(firstBoard()?.board_id||0);
    if(!tabsFor(rowFor(selected)).includes(tab))tab='decision';
    const selectedRow=rowFor(selected);
    if(selectedRow?.mode==='onboarding'&&!showHistory&&!showDeferred&&!countOf(selectedRow,tab)){
      tab=tabsFor(selectedRow).find(kind=>countOf(selectedRow,kind))||tab;
    }
    persist();
    if(paint){
      if(live)preserveView(()=>render(changed),changed);else render();
    }
    return changed;
  }
  function deferItem(r){return setAttention(r,{deferred:!r.item.deferred_at});}
  async function setAttention(r,patch){
    if(busy||expired||!session?.can_respond||r.draft.sent)return;busy=true;generation++;render();
    try{
      const item=await api('/items/'+r.item.id+'/attention','PATCH',{...patch,expected_revision:r.item.revision});
      r.item=T.item(item,r.item.definition);
      if(patch.deferred){r.draft.choice='';r.draft.action='';}
      persist();reconcile(await snapshot());
    }
    catch(e){r.status=e.status===409?'Item changed. Review this version and try again.':'Could not update the item. Refresh and try again.';r.attention=true;$('summary').textContent=r.status;}
    finally{busy=false;render();applyPendingLaunch();scheduleRefresh();}
  }
  async function snapshot(){
    const epoch=generation;
    const {cursors,...next}=await T.snapshot(path=>api(path,'GET',undefined,AbortSignal.timeout(10000)));
    const listed=new Set(next.boards.flatMap(board=>board.items.map(item=>item.id)));
    const scoped=new Set([...cursors.keys(),...next.archived.map(row=>row.board_id)]);
    const retained=Object.values(records).filter(r=>scoped.has(r.role)&&!listed.has(r.item.id)&&
      (r.draft.note||r.draft.stale||r.draft.sent||anns(r).length||images(r).length));
    next.retainedItems=(await Promise.all(retained.map(async r=>{
      try{return T.item(await api('/items/'+r.item.id,'GET',undefined,AbortSignal.timeout(5000)),r.item.definition);}
      catch{return null;} // Retain the draft and check its metadata on the next refresh.
    }))).filter(Boolean);
    if(epoch!==generation)throw Error('Board request superseded');
    eventCursors=cursors;
    return next;
  }
  function sent(){
    finished=true;generation++;stopWatching();
    try{window.close();}catch{}
    if(window.closed)return;
    const main=el('main','wrap');main.tabIndex=-1;const section=el('section','confirmation');section.append(el('h1','','Actions sent — you can close this tab'),el('p','intro',`${acceptedCounts.answers} answers · ${acceptedCounts.comments} comments · ${acceptedCounts.dismissals} dismissals · ${acceptedCounts.completions} completions`+(acceptedCounts.starts?` · ${acceptedCounts.starts} started`:'')+(acceptedCounts.returns?` · ${acceptedCounts.returns} sent back`:'')));const link=returnLink();if(link)section.append(link);main.append(section);document.body.replaceChildren(main);main.focus();
  }
  const unanswered=c=>{const r=records[c.dataset.key];return !!r&&!r.closed&&!foldable(r)&&!r.item.sent_back;};
  // Where the reader is on a board: the cards' places on screen and the active one.
  const takePlace=()=>({role:selected,tab,active:kbKey,offset:boardScroller().scrollTop,cards:cards().map(c=>({key:c.dataset.key,top:c.getBoundingClientRect().top}))});
  // Review queued shows no cards, so the board's place is kept for a Submit from there.
  let boardPlace=null;
  // Render without moving the reader: the active card keeps its place on screen.
  // When it leaves the list, the next unanswered card (or the nearest before it)
  // takes over, moved no further than it takes to be seen.
  function holdPlace(update,place=takePlace()){
    const {cards:before,offset,active}=place,at=before.findIndex(c=>c.key===active);
    update();
    const scroller=boardScroller();
    scroller.scrollTo({top:offset,behavior:'instant'});
    if(at<0)return;
    const now=new Map(cards().map(c=>[c.dataset.key,c]));
    const near=[...before.slice(at+1),...before.slice(0,at).reverse()].filter(c=>now.has(c.key));
    const stayed=now.has(active);
    const anchor=stayed?before[at]:near.find(c=>unanswered(now.get(c.key)))||near[0];
    if(!anchor)return;
    if(kbKey!==anchor.key){kbKey=anchor.key;applyKb(false);}
    const card=now.get(anchor.key);
    scroller.scrollBy({top:card.getBoundingClientRect().top-anchor.top,behavior:'instant'});
    if(stayed)return;
    const box=card.getBoundingClientRect(),view=scroller.getBoundingClientRect();
    const top=view.top+toolbarHeight()+12,bottom=view.bottom-12;
    const by=box.top<top?box.top-top:box.bottom>bottom?Math.min(box.bottom-bottom,box.top-top):0;
    if(by)scroller.scrollBy({top:by,behavior:'instant'});
  }
  function toolbarHeight(){
    const bar=$('main').querySelector('.toolbar');
    return bar&&getComputedStyle(bar).position==='sticky'?bar.offsetHeight:0;
  }
  // Where focus and the caret were, to put them back after the cards are rebuilt.
  function cardFocus(){
    const node=document.activeElement,card=node?.closest?.('#main .decision[data-key], #main .task-card');
    if(!card)return null;
    const caret=typeof node.selectionStart==='number'?[node.selectionStart,node.selectionEnd,node.selectionDirection]:null;
    return {key:card.dataset.key,card:card.id,id:node===card?'':node.id,caret};
  }
  function restoreCardFocus(spot){
    const now=document.activeElement;
    // Focus that has moved somewhere else since is left alone.
    if(now&&now!==document.body&&!now.closest('.queue, #queue-sheet'))return;
    const card=spot&&!spot.key?$(spot.card)?.querySelector('summary'):activeCard();
    if(!card)return;
    const field=spot?.id&&spot.key===kbKey?$(spot.id):null,target=field||card;
    restoringFocus=true;
    target.focus({preventScroll:true});
    restoringFocus=false;
    if(field&&spot.caret)field.setSelectionRange(...spot.caret);
  }
  // The busy render locks every field. The one being typed in keeps focus, and
  // stays editable unless its response is on the way.
  function keepTyping(spot,sending){
    const field=spot?.id&&$(spot.id),r=records[spot?.key];
    // A resolved card's kept note is read-only for good.
    if(field?.tagName!=='TEXTAREA'||!r||r.closed||r.elsewhere)return;
    field.disabled=false;field.readOnly=sending.includes(r);
    restoreCardFocus(spot);
  }
  const needsLook=k=>{const r=records[k];return !!r&&(!!r.recovery||!r.archived&&!!rowFor(r.role)&&(!r.closed||!!r.elsewhere)&&!!(r.attention||r.changed||isQueued(r)&&!ready(r)));};
  const toastTime=6000;
  function dismissToast(){
    if(!toast)return;
    const {node,timer}=toast,focused=node.contains(document.activeElement);
    clearTimeout(timer);toast=null;node.remove();$('toast-live').textContent='';
    if(focused)activeCard()?.focus({preventScroll:true});
  }
  function showToast({sent,failed,error,targets}){
    dismissToast();
    const sticky=!!(failed||error),node=el('div',`toast${sticky?' failed':''}`),text=el('div','toast-text');
    const title=failed?(sent?'Responses sent':'Responses need another look'):'Answers sent';
    const detail=failed?`${sent} sent · ${failed} needs another look`:'Your responses have been sent.';
    text.append(el('strong','',title),el('p','',detail));
    if(error)text.append(el('p','',error));
    node.append(text);
    const current={node,sticky,targets,error,found:targets.some(needsLook),left:toastTime,timer:0,hovered:false};
    if(current.found)node.append(button('Show item',showNeedsLook,'btn toast-show'));
    const close=button('✕',dismissToast,'btn ghost icon-btn');close.setAttribute('aria-label','Dismiss');node.append(close);
    // A success leaves by itself, but waits while it is hovered or focused.
    let started=0;
    const hold=()=>{if(!current.timer)return;clearTimeout(current.timer);current.timer=0;current.left=Math.max(2000,current.left-(performance.now()-started));};
    const run=()=>{if(sticky||current.timer||toast!==current||current.hovered||node.contains(document.activeElement))return;started=performance.now();current.timer=setTimeout(dismissToast,current.left);};
    node.onpointerenter=()=>{current.hovered=true;hold();};
    node.onpointerleave=()=>{current.hovered=false;run();};
    node.addEventListener('focusin',hold);
    node.addEventListener('focusout',()=>setTimeout(run,0));
    node.addEventListener('keydown',e=>{if(e.key==='Escape'){e.stopPropagation();dismissToast();}});
    toast=current;document.body.append(node);
    // The live region must already exist and change, so a repeat result is read again.
    $('toast-live').textContent='';
    setTimeout(()=>{if(toast===current)$('toast-live').textContent=[title,detail,error,current.found&&'Show item goes to it'].filter(Boolean).join('. ').replace(/\.\./g,'.');},50);
    placeToast();run();
  }
  // Sit just above the queue bar, or over the header when that would cover one of
  // the active card's controls. A card with controls in both places gets the
  // lowest gap between them, or else whichever spot covers least.
  function placeToast(moved=false){
    if(!toast||!moved&&(toast.hovered||toast.node.contains(document.activeElement)))return;
    const node=toast.node,column=$('board-scroll').querySelector('.board-column').getBoundingClientRect();
    const width=Math.min(440,column.width-24),left=column.left+(column.width-width)/2;
    node.style.width=width+'px';node.style.left=left+'px';
    node.classList.add('top');node.style.top='';
    const height=node.offsetHeight,high=node.getBoundingClientRect().top;
    const low=$('queue').getBoundingClientRect().top-height-10;
    const controls=[...activeCard()?.querySelectorAll('button,textarea,input,a,summary,.opt')||[]]
      .map(n=>n.getBoundingClientRect()).filter(r=>r.height&&r.right>left&&r.left<left+width);
    const covered=y=>controls.reduce((sum,r)=>sum+Math.max(0,Math.min(r.bottom,y+height)-Math.max(r.top,y)),0);
    const gaps=controls.flatMap(r=>[r.top-height-8,r.bottom+8]).filter(y=>y>high&&y<low).sort((a,b)=>b-a);
    const spot=[low,high,...gaps].reduce((best,y)=>covered(y)<covered(best)?y:best);
    if(spot!==high){node.classList.remove('top');node.style.top=spot+'px';}
  }
  let placing=0;
  const replaceToast=()=>{if(toast&&!placing)placing=requestAnimationFrame(()=>{placing=0;placeToast();});};
  // A resize can leave a hovered or focused toast off screen, so it moves too.
  addEventListener('scroll',replaceToast,{passive:true,capture:true});addEventListener('resize',()=>placeToast(true));
  document.addEventListener('focusin',replaceToast);
  function showNeedsLook(){
    if(busy||answering||!toast)return;
    const keys=toast.targets.filter(needsLook),k=cards().map(c=>c.dataset.key).find(k=>keys.includes(k))||keys[0],r=records[k];
    if(!r)return;
    if(r.recovery&&!r.elsewhere){
      const detail=document.querySelector(`.unsent-recovery[data-key="${k}"]`);
      if(detail){detail.open=true;detail.querySelector('summary').focus({preventScroll:true});detail.scrollIntoView({block:'nearest'});}
      return;
    }
    const kind=T.category(r.item.kind);
    if(screen!=='browse'||selected!==r.role||tab!==kind||showHistory||r.item.deferred_at&&!showDeferred){
      clearArrival();selectBoard(r.role);tab=kind;screen='browse';resetHistory();kbKey='';expandedKey='';
      if(r.item.deferred_at)showDeferred=true;
      render();
    }
    goToCard(k);
  }
  async function submit(closeAfter=false){
    if(busy||answering||expired||finished||!session?.can_respond)return;
    const q=queued();if(!q.length||q.some(r=>!ready(r)))return;
    dismissToast();clearArrival();
    let spot=cardFocus();
    const fromReview=screen==='review'&&boardPlace?.role===selected&&boardPlace.tab===tab?boardPlace:null;
    busy=true;generation++;expandedKey=spot?.id?spot.key:'';holdPlace(()=>render());
    keepTyping(spot,q);
    const targets=q.map(r=>key(r.role,r.item.id));
    let failed=false;const roundRole=selected,roundTab=tab;let failureCount=0,roundConfirmed=0;
    for(const group of L.batches(q)){
      for(const r of group.records){
        if(!r.draft.sent)await stageDraftImages(r,images(r).filter(image=>image.revision!==r.item.revision));
      }
      const candidates=group.records.filter(ready);
      if(candidates.length!==group.records.length){failed=true;failureCount+=group.records.length-candidates.length;}
      if(!candidates.length)continue;
      group.records=candidates;
      const previouslyUncertain=group.records.map(r=>!!r.draft.sent);
      const payload=group.records.map(r=>{
        const d=r.draft;if(d.sent)return d.sent;
        const action=r.item.kind==='decision'&&d.choice?'answer':d.action;
        const p={item_id:r.item.id,expected_revision:r.item.revision,action,action_id:T.actionID()};
        const transition=r.item.transitions.find(t=>t.key===action);
        if(transition?.feedback==='answer'&&d.choice)p.choice=d.choice;
        if(transition?.feedback!=='silent'&&d.note)p.note=d.note;
        if(images(r).length)p.attachment_ids=images(r).map(image=>image.id);
        if(anns(r).length){p.annotations=anns(r).map(({annotation_id,type,start_path,end_path,start_offset,end_offset,selected_text_hash,prefix,suffix,comment})=>({annotation_id,type,start_path,end_path,start_offset,end_offset,selected_text_hash,prefix,suffix,comment}));}
        d.sent=p;return p;
      });persist();
      try{
        const response=await api(base(group.role)+'/responses','POST',{actions:payload},AbortSignal.timeout(15000));
        for(let n=0;n<group.records.length;n++){
          const r=group.records[n],p=payload[n];const matches=Array.isArray(response.results)&&response.results.length===payload.length?response.results.filter(v=>v.item_id===p.item_id&&(!p.action_id||v.action_id===p.action_id)):[];const result=matches.length===1?matches[0]:null;
          if(T.accepted(p,result)||T.alreadyClosed(r.item,p,result)){
            roundConfirmed++;
            const staysOpen=!(result.receipt?.item||result.item).terminal;
            if(p.action==='start')acceptedCounts.starts++;
            else if(p.action==='comment')acceptedCounts.comments++;
            else if(r.item.kind==='fyi')acceptedCounts.dismissals++;
            else if(p.action==='send_back')acceptedCounts.returns++;
            else if(p.action==='answer')acceptedCounts.answers++;
            else if(!staysOpen)acceptedCounts.completions++;
            const savedItem=result.item||result.receipt.item;
            // Starting or finishing a sent-back item takes it back from the agent.
            if(r.item.sent_back&&!savedItem.sent_back){
              const row=rowFor(r.role),kind=T.category(r.item.kind);
              if(row){row.returned=Math.max(0,row.returned-1);if(staysOpen)row.open[kind]=(row.open[kind]||0)+1;}
            }
            if((!staysOpen||savedItem.sent_back)&&!r.item.sent_back){
              const row=rowFor(r.role),kind=T.category(r.item.kind);
              if(row&&!r.item.deferred_at)row.open[kind]=Math.max(0,(row.open[kind]||0)-1);
              if(row&&savedItem.sent_back)row.returned++;
            }
            if(savedItem.revision>=r.item.revision)r.item=T.item(savedItem,r.item.definition);
            discardImages(r);r.draft=draft();forgetEdit(r);r.recovery=false;delete r.elsewhere;r.status=p.action==='start'||p.action==='send_back'||savedItem.sent_back?'':p.action==='comment'?'Comment sent · still open':p.action==='dropped'?'Dropped':p.action==='done'?'Done':'Accepted';r.closed=!staysOpen;
          }else{
            failed=true;failureCount++;r.attention=true;r.status=result?.outcome==='invalid'?(r.item.setup&&result.error?result.error:'Could not save this response. Check it and try again.'):result?.outcome||'Result unconfirmed. Retry to confirm.';
            if(result?.outcome==='attachment_unavailable'){
              delete r.draft.sent;
              await stageDraftImages(r,images(r),true);
              r.status='Image uploads were renewed. Review and submit again.';
            }
            if(result&&['conflict','invalid','not_found','closed','forbidden'].includes(result.outcome)){
              const note=r.draft.note,stale=anns(r).length?{revision:r.item.revision,note,annotations:anns(r)}:undefined;r.draft={...r.draft,sent:undefined,action_id:undefined};
              if(result.outcome==='conflict'&&result.item){
                // The chosen response stays, waiting to be reconfirmed, as it does for an edit seen live.
                const {action,choice,implicit}=r.draft;
                r.previousChoice=r.item.structured?.options.find(option=>option.id===choice)?.label;
                r.item=T.item(result.item,r.item.definition);r.draft={...draft(),note,images:images(r),...(stale?{stale}:{})};
                if(r.item.transitions.some(t=>t.key===(action||(choice?'answer':''))))Object.assign(r.draft,{action,choice,implicit});
                imageFeedback(r);r.attention=true;r.changed=true;r.status='Item changed. Your draft is kept; review your response again.';}
              else if(result.outcome==='not_found'||result.outcome==='closed'||result.item?.terminal){
                if(result.item)r.item=T.item(result.item,r.item.definition);
                r.closed=true;recover(r);
              }
            }
          }
        }
      }catch(e){
        failed=true;failureCount+=group.records.length;for(const [n,r] of group.records.entries()){r.status=e.definitive?e.message:'Result unconfirmed. Retry to confirm.';r.attention=true;if(e.unavailable)r.unavailable=true;if(e.definitive&&!previouslyUncertain[n]){delete r.draft.sent;delete r.draft.action_id;if(e.unavailable)recover(r);}}
      }
      persist();
    }
    if(!failed&&closeAfter&&!framed&&!pendingLaunch){busy=false;sent();return;}
    screen='browse';selected=roundRole;tab=roundTab;
    let refreshError='',next=null;
    const refreshFailed=e=>{refreshError='Board refresh failed: '+e.message;};
    try{next=await snapshot();}catch(e){refreshFailed(e);}
    // The fresh snapshot paints once, with the reader's place held.
    spot=cardFocus()||spot;
    holdPlace(()=>{
      try{if(next)reconcile(next,{paint:false});}catch(e){refreshFailed(e);}
      busy=false;message('');render();
    },fromReview||takePlace());
    restoreCardFocus(spot);
    showToast({sent:roundConfirmed,failed:failureCount,error:refreshError,targets});
    applyPendingLaunch();scheduleRefresh();
  }
  function closeDrawer(){$('drawer').close();$('drawer-trigger').focus();}
  $('drawer-trigger').onclick=()=>{$('drawer').showModal();};$('drawer-close').onclick=closeDrawer;$('drawer').addEventListener('cancel',e=>{e.preventDefault();closeDrawer();});
  $('drawer').addEventListener('keydown',e=>{if(e.key!=='Tab')return;const nodes=[...$('drawer').querySelectorAll('button')],first=nodes[0],last=nodes.at(-1);if(e.shiftKey&&document.activeElement===first){e.preventDefault();last.focus();}else if(!e.shiftKey&&document.activeElement===last){e.preventDefault();first.focus();}});
  let touch=null;$('main').addEventListener('touchstart',e=>{touch=e.touches.length===1&&!L.editable(e.target)&&!e.target.closest('button,a,label,input,textarea,select,[data-field],.md-table,summary,pre,mark,[role="button"],[role="tab"]')?{x:e.touches[0].clientX,y:e.touches[0].clientY}:null;},{passive:true});
  $('main').addEventListener('touchend',e=>{const start=touch;touch=null;if(!start||!e.changedTouches.length||busy||answering||screen!=='browse'||getSelection()?.toString())return;const dx=e.changedTouches[0].clientX-start.x,dy=e.changedTouches[0].clientY-start.y;if(Math.abs(dx)>65&&Math.abs(dx)>Math.abs(dy)*1.5)browse(selected,L.adjacent(tab,dx));},{passive:true});
  $('main').addEventListener('input',clearNotice);
  $('main').addEventListener('change',clearNotice);
  $('main').addEventListener('click',e=>{if(e.target.closest('.fyi-actions button,.options input,.clear,.annotation-card button')&&!busy)clearNotice();},true);
  function layoutQueue(){
    if(finished)return;
    const description=$('queued-description'),summary=$('summary'),fallback=$('copy-fallback');
    const copy=$('copy'),review=$('review'),submitClose=$('submit-close');
    if(compactQueue.matches){
      $('queue-sheet-actions').append(review,copy,submitClose);
      queueSheet.querySelector('.queue-sheet-content').append(description);
      $('main').before(summary,fallback);
    }else{
      $('queue-actions').prepend(copy,review,submitClose);
      $('queue').querySelector('.queue-status').append(description,summary);
      $('queue').querySelector('.queue-inner').append(fallback);
    }
    update();
  }
  function closeQueueSheet(){
    if(!queueSheet.open)return;
    queueSheet.close();
    queueMore.setAttribute('aria-expanded','false');
    (queueMore.hidden?$('main'):queueMore).focus({preventScroll:true});
  }
  function toggleDeferred(){closeQueueSheet();showDeferred=!showDeferred;render();}
  queueDeferred.onclick=toggleDeferred;
  queueMore.onclick=()=>{
    queueSheet.showModal();
    queueMore.setAttribute('aria-expanded','true');
    $('queue-sheet-actions').querySelector('button:not([hidden]):not(:disabled)')?.focus();
  };
  queueSheet.addEventListener('click',e=>{if(e.target===queueSheet)closeQueueSheet();});
  queueSheet.addEventListener('cancel',e=>{e.preventDefault();closeQueueSheet();});
  compactQueue.addEventListener('change',layoutQueue);
  if(compactQueue.matches)layoutQueue();
  $('review').onclick=()=>{closeQueueSheet();if(screen==='browse')boardPlace=takePlace();screen='review';render();};
  $('submit').onclick=()=>submit(false);
  $('submit-close').onclick=()=>{closeQueueSheet();submit(true);};
  $('refresh').onclick=()=>location.reload();
  $('copy').onclick=async()=>{
    closeQueueSheet();
    const text=queued().map(r=>`${labelFor(r.role)}\n#${r.item.id} ${r.item.subject}\n${r.draft.choice||r.draft.action}\n${r.draft.action==='dismiss'?'':r.draft.note}\n${anns(r).map(a=>`${a.type==='DELETION'?'Delete suggestion':'Comment'}: ${a.quote}\n${a.comment}`).join('\n')}`).join('\n\n');
    try{await navigator.clipboard.writeText(text);if(!finished)$('summary').textContent='Responses copied.';}catch{if(finished)return;$('copy-fallback').hidden=false;$('copy-fallback').value=text;$('copy-fallback').select();}
  };
  function scheduleRefresh(){
    if(!refreshPending||refreshTimer||refreshing||busy||answering||expired||finished||document.hidden)return;
    refreshTimer=setTimeout(refreshLive,60);
  }
  async function refreshLive(){
    refreshTimer=0;
    if(busy||answering||expired||finished||document.hidden)return;
    refreshPending=false;refreshing=true;
    const epoch=generation,watcher=liveConnection;
    try{
      const next=await snapshot();
      if(expired||finished||watcher!==liveConnection)return;
      if(busy||answering||epoch!==generation){refreshPending=true;return;}
      reconcile(next,{live:true});
      $('updates').hidden=streamUp;
    }catch{
      if(!expired&&!finished&&epoch===generation)$('updates').hidden=false;
    }finally{
      if(watcher===liveConnection){refreshing=false;scheduleRefresh();}
    }
  }
  function stopWatching(){
    liveConnection?.abort();liveConnection=null;
    clearTimeout(refreshTimer);refreshTimer=0;
    streamUp=false;refreshPending=false;refreshing=false;
  }
  async function watchBoards(signal){
    let lastRosterCheck=0;
    while(!signal.aborted){
      const cursors=eventCursors;
      try{
        if(!cursors.size)await wait(2000);
        // Long-poll one board so other boards and mutations still get browser connections.
        const waiting=cursors.has(selected)?selected:cursors.keys().next().value;
        const invalidated=await Promise.all([...cursors].map(async ([board,cursor])=>{
          const params=new URLSearchParams({board_id:board,cursor,wait_ms:board===waiting?2000:0});
          try{
            const next=await api('/events?'+params,'GET',undefined,AbortSignal.any([signal,AbortSignal.timeout(7000)]));
            cursors.set(board,next.cursor);
            return next.resnapshot||next.events?.length;
          }catch(e){
            if(e.unavailable)return true;
            throw e;
          }
        }));
        if(signal.aborted)return;
        const reconnecting=!streamUp;
        streamUp=true;$('updates').hidden=true;
        if(reconnecting||invalidated.some(Boolean)||Date.now()-lastRosterCheck>6000){
          lastRosterCheck=Date.now();refreshPending=true;scheduleRefresh();
        }
        if(cursors===eventCursors&&invalidated.some(Boolean))await wait(100);
      }catch{
        if(signal.aborted)return;
        streamUp=false;$('updates').hidden=false;
        await wait(2000);
      }
    }
  }
  // Keyboard layer: one active card (J/K), single-key actions on it, page-wide submit.
  const ACTION_LABEL={done:'Done',send_back:'Send back',dropped:'Dropped',start:'Start it',comment:'Comment',dismiss:'Dismiss',comment_and_dismiss:'Comment and dismiss'};
  const TIPS={done:'Mark done. The agent is notified.',send_back:'Send this back with your reason. It is not marked done.',dropped:'Drop this todo. The agent is notified.',start:'Tell the agent to start this todo. It stays open.',comment:'Send your note. The FYI stays open.',dismiss:'Close silently. No message is sent.',comment_and_dismiss:'Send your note and close the FYI'};
  const TAB_TIPS={decision:'Choices the agent needs from you',fyi:'Updates to acknowledge, comment on or dismiss',action:'Steps for you to run, then mark done or send back',todo:'Team work to start, finish, drop or send back',task:'Tracked work and release evidence',other:'Items with custom types'};
  const positionLabel=()=>tab==='decision'?'Question':KIND_LABEL[tab];
  function roll(node,value){
    const previous=node.querySelector('.roll-value')?.textContent;
    if(value===previous)return;
    const current=el('span','roll-value',value);
    node.replaceChildren(current);
    if(!previous)return;
    if(reducedMotion.matches){current.animate([{opacity:.55},{opacity:1}],200);return;}
    const old=el('span','roll-out');old.dataset.value=previous;old.setAttribute('aria-hidden','true');node.prepend(old);
    old.animate([{transform:'none',opacity:1},{transform:'translateY(-100%)',opacity:0}],{duration:320,easing:motionEase}).onfinish=()=>old.remove();
    current.animate([{transform:'translateY(100%)',opacity:0},{transform:'none',opacity:1}],{duration:360,easing:motionEase});
  }
  function updateProgress(list){
    const progress=$('decide-progress'),dots=$('decide-dots'),at=list.findIndex(c=>c.dataset.key===kbKey);
    progress.hidden=at<0;
    if(at<0){$('decide-position').replaceChildren();dots.replaceChildren();return;}
    $('decide-prev').disabled=at===0;$('decide-next').disabled=at===list.length-1;
    roll($('decide-position'),`${positionLabel()} ${at+1} of ${list.length}`);
    if(list.length!==dots.children.length||list.some((c,n)=>c.dataset.key!==dots.children[n].dataset.key)){
      dots.replaceChildren(...list.map(c=>{
        const dot=button('',()=>goToCard(c.dataset.key),'progress-dot');dot.dataset.key=c.dataset.key;
        return dot;
      }));
    }
    for(const [n,dot] of [...dots.children].entries()){
      const r=records[dot.dataset.key],state=settles(r)||r.closed?'done':r.item.sent_back&&!r.draft.action?'sent back':n===at?'current':'open';
      dot.dataset.state=state;dot.setAttribute('aria-current',n===at?'step':'false');
      dot.setAttribute('aria-label',`${positionLabel()} ${n+1} of ${list.length}, ${state}`);
    }
    const current=dots.children[at];
    const left=current.offsetLeft-dots.offsetLeft;
    if(left<dots.scrollLeft)dots.scrollLeft=left;
    else if(left+current.offsetWidth>dots.scrollLeft+dots.clientWidth)dots.scrollLeft=left+current.offsetWidth-dots.clientWidth;
  }
  function clearArrival(){
    const card=activeCard();
    card?.querySelector('.next-tag')?.remove();
    for(const animation of card?.getAnimations({subtree:true})||[])if(animation.id==='decide-arrival')animation.cancel();
    card?.querySelectorAll('.handoff-ring, .handoff-sweep').forEach(node=>node.remove());
    card?.querySelector('.handoff-shine')?.classList.remove('handoff-shine');
    arrival=null;
  }
  function paintArrival(card,enter=false){
    if(!card||arrival?.key!==card.dataset.key||card.querySelector('.next-tag'))return;
    const remaining=arrival.until-performance.now();
    if(remaining<=0)return;
    const tag=el('span','next-tag',arrival.label);
    tag.setAttribute('aria-hidden','true');card.append(tag);
    const fade=Math.min(200,remaining);
    tag.animate([{opacity:1},{opacity:0}],{duration:fade,delay:remaining-fade,fill:'forwards'}).onfinish=()=>tag.remove();
    if(!enter)return;
    if(reducedMotion.matches){card.animate([{opacity:.5},{opacity:1}],200);return;}
    const animate=(node,frames,options)=>{const animation=node.animate(frames,options);animation.id='decide-arrival';return animation;};
    animate(tag,[{transform:'translateY(8px) scale(.9)',opacity:0},{transform:'none',opacity:1}],{duration:340,delay:80,fill:'backwards',easing:springEase});
    animate(card,[{transform:'translateY(16px) scale(.985)',opacity:.5,filter:'saturate(.55)'},{transform:'none',opacity:1,filter:'none'}],{duration:560,easing:motionEase});
    const theme=getComputedStyle(card);
    animate(card,[{boxShadow:'0 0 0 0 transparent'},{boxShadow:theme.getPropertyValue('--answer-flash'),offset:.55},{boxShadow:theme.getPropertyValue('--focus-shadow')}],{duration:900,easing:motionEase});
    const ring=el('span','handoff-ring'),sweep=el('span','handoff-sweep');card.append(ring,sweep);
    animate(ring,[{transform:'none',opacity:.85},{transform:'scale(1.035,1.06)',opacity:0}],{duration:700,delay:180,fill:'both',easing:'ease-out'}).onfinish=()=>ring.remove();
    animate(sweep,[{left:'0%',opacity:0},{opacity:1,offset:.2},{left:'66%',opacity:0}],{duration:800,delay:80,fill:'both',easing:motionEase}).onfinish=()=>sweep.remove();
    const title=card.querySelector('h2, .fold-subject');
    title.classList.add('handoff-shine');
    animate(title,[{backgroundPosition:'100% 0'},{backgroundPosition:'0 0'}],{duration:1000,delay:220,fill:'both',easing:'ease-out'}).onfinish=()=>title.classList.remove('handoff-shine');
  }
  function lockIn(control){
    const rect=control.getBoundingClientRect(),point=answerPoint?.control===control?answerPoint:null;
    const ripple=el('span','answer-ripple');
    ripple.style.left=(point?point.x-rect.left:rect.width/2)+'px';
    ripple.style.top=(point?point.y-rect.top:rect.height/2)+'px';
    control.classList.add('locking-in');control.append(ripple);
    ripple.animate([{transform:'scale(0)',opacity:1},{transform:`scale(${Math.hypot(rect.width,rect.height)/12})`,opacity:0}],{duration:390,easing:'ease-out'}).onfinish=()=>ripple.remove();
    control.animate([{transform:'none'},{transform:'scale(.985)'},{transform:'none'}],{duration:220,easing:motionEase});
    for(const sibling of control.parentElement.children)if(sibling!==control)sibling.animate([{opacity:1},{opacity:.3}],{duration:180,fill:'forwards'});
  }
  function foldReceipt(card,height,source){
    const finalHeight=card.offsetHeight,pill=card.querySelector('.fold-answer'),target=pill.getBoundingClientRect();
    const check=card.querySelector('.fold-check');
    // Invert the measured layout and animate back to the receipt's natural height.
    card.style.overflow='hidden';
    card.animate([{height:height+'px'},{height:finalHeight+'px'}],{duration:440,easing:motionEase}).onfinish=()=>card.style.removeProperty('overflow');
    for(const child of card.children){
      if(child===pill&&source)continue;
      child.animate([{opacity:0},{opacity:1}],{duration:200,delay:90,fill:'backwards'});
    }
    check.animate([{transform:'scale(.3)'},{transform:'scale(1)'}],{duration:380,delay:120,easing:springEase,fill:'backwards'});
    check.querySelector('path').animate([{strokeDasharray:1,strokeDashoffset:1},{strokeDasharray:1,strokeDashoffset:0}],{duration:270,delay:200,fill:'both'});
    if(source){
      const flight=el('span','fold-answer fold-flight',source.text);
      flight.setAttribute('aria-hidden','true');
      const x=source.x-9,y=source.y-3;
      Object.assign(flight.style,{left:x+'px',top:y+'px',maxWidth:Math.max(target.width,60)+'px'});
      document.body.append(flight);
      pill.style.opacity='0';
      flight.animate([{opacity:0,transform:'none'},{opacity:1,offset:.18},{opacity:1,transform:`translate(${target.left+scrollX-x}px,${target.top+scrollY-y}px)`}],{duration:425,easing:'cubic-bezier(.5,0,.2,1)'}).onfinish=()=>{
        flight.remove();pill.style.removeProperty('opacity');
      };
    }
    return finalHeight;
  }
  function nextUnanswered(k){
    const list=cards(),at=list.findIndex(c=>c.dataset.key===k);
    return [...list.slice(at+1),...list.slice(0,at)].find(c=>{
      const record=records[c.dataset.key];return !record.closed&&!foldable(record)&&!record.item.sent_back;
    });
  }
  // The draft is already persisted. Keep measured card nodes stable until
  // the fold and focus transfer finish, then resume live reconciliation.
  async function settle(r,control,label){
    const k=key(r.role,r.item.id),original=cards().find(c=>c.dataset.key===k);
    if(answering||!original)return;
    clearArrival();activateCard(k,false);
    if(!settles(r)){
      expandedKey='';kbKey=nextUnanswered(k)?.dataset.key||k;
      render();activeCard()?.focus({preventScroll:true});applyKb();
      return;
    }
    answering=true;document.body.dataset.answering='';
    update();
    const reduced=reducedMotion.matches;
    try{
      const rect=label?.getBoundingClientRect();
      const source=rect&&{x:rect.left+scrollX,y:rect.top+scrollY,text:label.textContent};
      if(!reduced){
        if(control)lockIn(control);
        for(const child of original.children)child.animate([{opacity:1},{opacity:0}],{duration:100,delay:120,fill:'forwards'});
        await wait(220);
      }
      const firstHeight=original.offsetHeight;
      expandedKey='';render();
      const receipt=activeCard();
      if(!receipt?.classList.contains('collapsed'))return;
      receipt.focus({preventScroll:true});
      const finalHeight=reduced?receipt.offsetHeight:foldReceipt(receipt,firstHeight,source);
      if(reduced)receipt.animate([{opacity:.45},{opacity:1}],200);
      else await wait(240);
      const next=nextUnanswered(k),after=next&&(receipt.compareDocumentPosition(next)&Node.DOCUMENT_POSITION_FOLLOWING);
      if(next)goToCard(next.dataset.key,{
        forward:true,offset:after?receipt.offsetHeight-finalHeight:0,
        headroom:receipt.nextElementSibling===next?finalHeight+12:0,
      });
      else receipt.scrollIntoView({block:'nearest'});
      await wait(reduced?200:460);
    }finally{
      answering=false;delete document.body.dataset.answering;update();
      if(pendingLaunch)applyPendingLaunch();
      scheduleRefresh();
    }
  }
  function clearResponse(r){
    clearNotice();discardImages(r);r.draft=draft();forgetEdit(r);expandedKey='';
    persist();render();activeCard()?.focus({preventScroll:true});
  }
  function cards(){return [...document.querySelectorAll('#main .decision[data-key]')];}
  function activeCard(){return cards().find(c=>c.dataset.key===kbKey)||null;}
  function applyKb(scroll=true){
    const list=cards();
    if(!list.some(c=>c.dataset.key===kbKey)){
      const first=list.find(c=>!records[c.dataset.key].closed&&!foldable(records[c.dataset.key])&&!records[c.dataset.key].item.sent_back)||list[0];
      kbKey=first?.dataset.key||'';
    }
    for(const c of list){
      const active=c.dataset.key===kbKey;
      c.classList.toggle('kb-active',active);
      c.classList.toggle('waiting',!active&&!records[c.dataset.key].closed&&!foldable(records[c.dataset.key])&&!records[c.dataset.key].item.sent_back);
    }
    updateProgress(list);
    if(scroll)activeCard()?.scrollIntoView({block:'nearest'});
  }
  function refold(){
    const key=expandedKey;
    expandedKey='';
    const r=records[key],card=cards().find(c=>c.dataset.key===key);
    if(!r||!card||!foldable(r)||card.classList.contains('collapsed'))return;
    const newCard=document.createDocumentFragment();
    renderCard(newCard,r);card.replaceWith(newCard);
  }
  function activateCard(key,fold=true){
    if(key!==kbKey)clearArrival();
    if(fold&&expandedKey&&expandedKey!==key)refold();
    for(const c of cards())if(c.dataset.key!==key)c.classList.remove('focused');
    kbKey=key;applyKb(false);
  }
  function goToCard(key,{forward,offset=0,headroom=0}={}){
    const list=cards();
    const at=list.findIndex(c=>c.dataset.key===kbKey),next=list.findIndex(c=>c.dataset.key===key);
    if(next<0)return;
    activateCard(key);
    const card=activeCard();
    card.focus({preventScroll:true});
    if(at===next){applyKb();return;}
    const direction=(forward??next>at)?'Next':'Previous';
    const kind=tab==='fyi'?positionLabel():positionLabel().toLowerCase();
    arrival={key,label:`${direction} ${kind} · ${next+1} of ${list.length}`,until:performance.now()+2800};
    const top=card.getBoundingClientRect().top-offset;
    const toolbar=$('main').querySelector('.toolbar');
    const stickyHeight=toolbar&&getComputedStyle(toolbar).position==='sticky'?toolbar.offsetHeight:0;
    const obstruction=document.querySelector('.bar').getBoundingClientRect().bottom+stickyHeight;
    const scroller=boardScroller();
    // The wide layout's scroll margin counts from the column's top edge, which is below the header.
    const lead=phoneLayout.matches?0:scroller.getBoundingClientRect().top;
    const margin=Math.max(lead+parseFloat(getComputedStyle(card).scrollMarginTop)+12,obstruction+headroom+16);
    if(top<margin||top>innerHeight*.45)scroller.scrollTo({top:scroller.scrollTop+top-margin,behavior:'instant'});
    paintArrival(card,true);
  }
  function moveKb(dx){
    const list=cards(),at=list.findIndex(c=>c.dataset.key===kbKey);
    const card=list[Math.max(0,Math.min(list.length-1,at+dx))];
    if(card)goToCard(card.dataset.key);
  }
  $('decide-prev').onclick=()=>moveKb(-1);$('decide-next').onclick=()=>moveKb(1);
  function hideAnnotationPanel(){
    panelPinned=false;
    $('annotation-panel').hidden=true;
    document.body.classList.remove('panel-open');
  }
  let pointerFocus=false;
  document.addEventListener('click',e=>{
    const control=e.target.closest?.('.opt, .fyi-actions button');
    if(!e.detail||!control)return;
    const point={control,x:e.clientX,y:e.clientY};answerPoint=point;
    setTimeout(()=>{if(answerPoint===point)answerPoint=null;},0);
  },true);
  for(const event of ['pointerdown','click','keydown','beforeinput']){
    document.addEventListener(event,e=>{
      if(!answering)return;
      e.preventDefault();e.stopImmediatePropagation();
    },true);
  }
  document.addEventListener('pointerdown',()=>{pointerFocus=true;},true);
  for(const event of ['click','pointercancel','keydown']){
    document.addEventListener(event,()=>{pointerFocus=false;},true);
  }
  function trackCard(e){
    if(restoringFocus||answering)return;
    if(!e.target.closest?.('#main, #rail, .queue'))return;
    const card=e.target.closest('.decision[data-key]');
    // Folding can move the target before the browser delivers its click.
    if(card){
      if(pointerFocus&&card.classList.contains('waiting'))return;
      if(e.type==='click'&&card.classList.contains('waiting')&&!getSelection()?.toString()&&!e.target.closest('button,input,textarea,a,mark,.opt'))goToCard(card.dataset.key);
      else activateCard(card.dataset.key,!pointerFocus);
    }
    // Submit's own click arrives after it has started; the card being typed in stays open.
    else if(!busy&&!pointerFocus&&expandedKey&&e.target.closest('button, [role="tab"]')){refold();applyKb(false);}
  }
  document.addEventListener('click',trackCard);
  document.addEventListener('focusin',trackCard);
  // Narrow header: the totals, return link, settings and shortcuts fold into one menu button. The board pager stays.
  const headerBtn=$('header-menu-btn'),headerMenu=$('header-menu'),headerTools=document.querySelector('.bar-tools');
  function closeHeaderMenu(refocus){
    if(headerMenu.hidden)return;
    headerMenu.hidden=true;headerBtn.setAttribute('aria-expanded','false');
    if(refocus)headerBtn.focus({preventScroll:true});
  }
  function layoutHeader(){
    const narrow=foldHeader.matches,parts=[$('tally'),$('return-link'),$('settings-link'),$('help-open')].filter(Boolean);
    headerBtn.hidden=!narrow;
    if(narrow){headerMenu.append(...parts);}
    else{
      closeHeaderMenu(false);
      document.querySelector('.brand').after($('tally'));
      headerTools.prepend($('search-open'),...parts.slice(1));
    }
  }
  headerBtn.onclick=()=>{
    if(!headerMenu.hidden){closeHeaderMenu(true);return;}
    headerMenu.style.top=`${Math.round(headerBtn.getBoundingClientRect().bottom+6)}px`;
    headerMenu.hidden=false;headerBtn.setAttribute('aria-expanded','true');
    (headerMenu.querySelector('a[href],button:not(:disabled)'))?.focus();
  };
  headerMenu.addEventListener('click',e=>{if(e.target.closest('a[href],button'))closeHeaderMenu(false);});
  headerMenu.addEventListener('keydown',e=>{
    if(e.key==='Escape'){e.stopPropagation();closeHeaderMenu(true);}
    else if(e.key==='Tab'){
      const nodes=[...headerMenu.querySelectorAll('a[href],button:not(:disabled)')].filter(n=>!n.closest('[hidden]')),at=nodes.indexOf(document.activeElement);
      if(e.shiftKey?at<=0:at===nodes.length-1){e.preventDefault();closeHeaderMenu(true);}
    }
  });
  document.addEventListener('click',e=>{if(!headerMenu.hidden&&!e.target.closest('#header-menu,#header-menu-btn'))closeHeaderMenu(false);});
  foldHeader.addEventListener('change',layoutHeader);
  narrowHeader.addEventListener('change',()=>{boardMenu=false;if(!finished&&!expired)render();});layoutHeader();
  // Search every board by item number or text; a result opens through the same path as a launch link.
  const search=$('search'),searchInput=$('search-input'),searchList=$('search-results'),searchStatus=$('search-status');
  let searchTimer=0,searchRun=0,searchHits=[],searchAt=0,searchPending=null,searchAbort=null;
  function paintSearch(){
    searchList.replaceChildren(...searchHits.map((hit,index)=>{
      const li=el('li'),b=el('button','search-hit');b.type='button';b.id=`search-hit-${index}`;
      b.setAttribute('role','option');b.setAttribute('aria-selected',String(index===searchAt));b.tabIndex=-1;
      const subject=el('span','hit-subject'),num=el('span','hit-num','#'+hit.id);
      subject.append(num,hit.subject);
      const meta=el('span','hit-meta');
      meta.append(el('span','hit-state',hit.resolved?'Resolved':hit.sent_back?'Sent back':'Open'),` · ${hit.board_title}${hit.board_archived?' (archived)':''}`);
      b.append(subject,meta);
      b.onclick=()=>openHit(hit);
      li.append(b);return li;
    }));
    if(searchHits.length)searchInput.setAttribute('aria-activedescendant',`search-hit-${searchAt}`);else searchInput.removeAttribute('aria-activedescendant');
    searchList.children[searchAt]?.scrollIntoView({block:'nearest'});
  }
  async function runSearch(){
    clearTimeout(searchTimer);searchAbort?.abort();
    const text=searchInput.value.trim(),run=++searchRun;
    if(!text){searchHits=[];searchAt=0;searchStatus.textContent='';paintSearch();return [];}
    searchAbort=new AbortController();
    try{
      const found=await api('/search?q='+encodeURIComponent(text),'GET',undefined,searchAbort.signal);
      if(run!==searchRun)return null;
      searchHits=found.results;searchAt=0;
      searchStatus.textContent=searchHits.length?'':'No items match.';
    }catch(e){
      if(run!==searchRun||e.name==='AbortError')return null;
      searchHits=[];searchStatus.textContent=`Search failed: ${e.message}`;
    }
    paintSearch();return searchHits;
  }
  function openSearch(){
    if(finished||search.open)return;
    closeHeaderMenu(false);
    search.showModal();searchInput.select();
  }
  function closeSearch(){if(search.open)search.close();}
  function openHit(hit){
    closeSearch();
    pendingLaunch={ticket:null,query:new URLSearchParams({board:hit.board_id,item:hit.id}),path:location.pathname};
    applyPendingLaunch();
  }
  $('search-open').onclick=openSearch;$('search-close').onclick=closeSearch;
  searchInput.addEventListener('input',()=>{
    clearTimeout(searchTimer);searchRun++;searchAbort?.abort();
    searchPending=null;
    if(!searchInput.value.trim()){void runSearch();return;}
    searchTimer=setTimeout(()=>{searchPending=runSearch();},200);
  });
  $('search-form').addEventListener('submit',async e=>{
    e.preventDefault();
    const hits=searchPending?await searchPending:await runSearch();
    if(hits?.length)openHit(hits[searchAt]);
  });
  searchInput.addEventListener('keydown',e=>{
    if(e.isComposing||!searchHits.length||(e.key!=='ArrowDown'&&e.key!=='ArrowUp'))return;
    e.preventDefault();
    searchAt=(searchAt+(e.key==='ArrowDown'?1:-1)+searchHits.length)%searchHits.length;paintSearch();
  });
  search.addEventListener('click',e=>{if(e.target===search)closeSearch();});
  search.addEventListener('close',()=>{
    clearTimeout(searchTimer);searchRun++;searchAbort?.abort();searchPending=null;
    searchInput.value='';searchHits=[];searchAt=0;searchStatus.textContent='';paintSearch();
  });
  const help=$('shortcuts');
  if(framed){
    $('help-submit-close').remove();
    const settings=$('settings-link');
    if(settings){settings.target='_blank';settings.rel='noopener';}
  }
  $('help-open').onclick=()=>help.showModal();$('shortcuts-close').onclick=()=>help.close();
  help.addEventListener('close',()=>{if(foldHeader.matches&&!headerBtn.hidden)headerBtn.focus({preventScroll:true});});
  help.addEventListener('click',e=>{if(e.target===help)help.close();});
  const dialogOpen=()=>search.open||$('drawer').open||sheet.open||queueSheet.open||!!document.querySelector('.local-path-copy[open],.local-file-viewer[open]');
  // Capture phase: the focused card or text takes plain Enter, so claim the submit shortcut before it does.
  document.addEventListener('keydown',e=>{
    if(!(e.metaKey||e.ctrlKey)||e.key!=='Enter'||e.isComposing||finished||help.open||dialogOpen())return;
    if(e.target.closest?.('.annotation-composer'))return;
    e.preventDefault();e.stopPropagation();
    const b=$(e.shiftKey?'submit-close':'submit');if(!b.disabled)b.click();
  },true);
  document.addEventListener('keydown',e=>{
    if(e.defaultPrevented||e.isComposing||finished)return;
    if(dialogOpen())return;
    if(e.key==='/'&&!e.metaKey&&!e.ctrlKey&&!e.altKey&&!help.open&&!L.editable(e.target)){e.preventDefault();openSearch();return;}
    if(e.key==='?'&&!L.editable(e.target)){e.preventDefault();help.open?help.close():help.showModal();return;}
    if(help.open)return;
    const mod=e.metaKey||e.ctrlKey;
    if(e.key==='Escape'&&L.editable(e.target)&&e.target.closest('#main')){e.preventDefault();e.target.blur();refold();activeCard()?.focus({preventScroll:true});applyKb();return;}
    if(busy||composer||getSelection()?.toString())return;
    const nav=L.navigate(e,railRows(),selected,tab,hasOpen);
    if(nav){
      e.preventDefault();
      browse(nav.role,nav.tab);$('main').focus({preventScroll:true});return;
    }
    if(mod||e.altKey||L.editable(e.target))return;
    const c=activeCard(),k=e.key.length===1?e.key.toLowerCase():e.key,click=n=>{if(n&&!n.disabled){e.preventDefault();n.click();return true;}return false;};
    if(k==='j'||k==='k'){e.preventDefault();moveKb(k==='j'?1:-1);return;}
    if(k==='['||k===']'){e.preventDefault();browse(selected,L.cycleTab(tab,k===']'?1:-1,hasOpen));$('main').focus({preventScroll:true});return;}
    if(k==='d')return click(document.querySelector('[data-act="deferred"]'));
    if(k==='v')return click($('review'));
    if(!c)return /^[1-9nraexc]$/.test(k)&&(e.preventDefault(),moveKb(0));
    if(/^[1-9]$/.test(k)){
      if(c.classList.contains('collapsed')&&Number(k)<=Number(c.dataset.responseCount))c.click();
      return click(activeCard()?.querySelector(`[data-choice="${k}"]`));
    }
    if(k==='r')return click(c.querySelector('.opt.recommended'));
    if(k==='n'){const t=c.querySelector('textarea');if(t&&!t.disabled){e.preventDefault();t.focus();}return;}
    if(k==='e')return click(c.querySelector('[data-act="defer"]'));
    if(k==='a'){if(document.body.classList.contains('panel-open')){e.preventDefault();hideAnnotationPanel();}else click(c.querySelector('[data-act="annotate"]'));return;}
    if(k==='x')return click(c.querySelector('.fold-undo, [data-act="undo"]:not([hidden])'));
    if(k==='Enter'&&c.classList.contains('collapsed')&&!e.target.closest?.('button,summary,a,[role="tab"]')){e.preventDefault();c.click();return;}
    if(k==='c')return click(c.querySelector('.command .btn'));
  });
  // Tooltips: one floating element fed by data-tip (text) and data-keys (shortcut).
  const tipEl=$('tip');let tipTimer,tipFor=null;
  function hideTip(){clearTimeout(tipTimer);tipFor=null;tipEl.dataset.show='false';}
  function showTip(n){
    clearTimeout(tipTimer);tipFor=n;
    tipTimer=setTimeout(()=>{if(tipFor!==n||!n.isConnected)return;tipEl.replaceChildren(el('span','',n.dataset.tip||''));if(n.dataset.keys)for(const part of n.dataset.keys.split(' '))tipEl.append(el('span','kbd',part));
      const b=n.getBoundingClientRect(),w=tipEl.offsetWidth,h=tipEl.offsetHeight,below=b.bottom+8+h<innerHeight;
      tipEl.style.left=Math.max(8,Math.min(innerWidth-w-8,b.left+b.width/2-w/2))+'px';tipEl.style.top=(below?b.bottom+8:b.top-h-8)+'px';tipEl.dataset.show='true';},450);
  }
  document.addEventListener('pointerover',e=>{const n=e.target.closest?.('[data-tip]');if(n!==tipFor)n?showTip(n):hideTip();});
  document.addEventListener('focusin',e=>{const n=e.target.closest?.('[data-tip]');n&&e.target.matches(':focus-visible')?showTip(n):hideTip();});
  for(const ev of ['pointerdown','keydown','wheel','focusout'])document.addEventListener(ev,hideTip,true);
  document.addEventListener('visibilitychange',scheduleRefresh);
  async function launchDecide({ticket,query},initial=false){
    const previousRole=selected,wasExpired=expired;
    stopWatching();busy=true;generation++;update();
    try{
      expired=false;message('');session=null;
      if(ticket){
        savedReturnLink=null;
        try{sessionStorage.removeItem(returnKey);}catch{}
      }
      const opened=ticket
        ? await api('/human-sessions','POST',{ticket},AbortSignal.timeout(8000))
        : await api('/human-sessions/current','GET',undefined,AbortSignal.timeout(8000));
      if(principal!==opened.principal_id){
        persist();
        principal=opened.principal_id;
        try{sessionStorage.setItem(principalKey,JSON.stringify(principal));}catch{}
        records=loadDrafts();rows=[];taskBoards.clear();resetHistory();acceptedSnapshot='';selected=0;
        activeItem='';activeAnnotation='';selectionDraft=null;composer=null;
        cardOrder.clear();dismissToast();
        for(const name of Object.keys(acceptedCounts))acceptedCounts[name]=0;
      }
      session=opened;
      void showRelease();
      savedReturnLink=opened.return_link||null;
      try{sessionStorage.setItem(returnKey,JSON.stringify(savedReturnLink));}catch{}
      const returnSlot=$('return-link'),link=returnLink();
      returnSlot.replaceChildren();
      if(link)returnSlot.append(link);
      returnSlot.hidden=!link;
      const next=await snapshot(),requestedBoard=Number(query.get('board')),focus=Number(query.get('item'));
      let focusItem=next.boards.find(b=>b.items.some(i=>i.id===focus))?.items.find(i=>i.id===focus);
      if(!focusItem&&Number.isSafeInteger(focus)&&focus>0){
        try{focusItem=await api('/items/'+focus,'GET',undefined,AbortSignal.timeout(8000));}
        catch(e){if(![403,404].includes(e.status))throw e;}
      }
      const archivedTarget=(next.archived||[]).find(row=>row.board_id===(focusItem?.board_id||requestedBoard));
      if(focusItem&&!next.rows.some(row=>row.board_id===focusItem.board_id))focusItem=null;
      const explicit=focusItem?.board_id||requestedBoard;
      if(next.rows.some(row=>row.board_id===explicit))selectBoard(explicit);
      const changed=acceptedSnapshot!==JSON.stringify(next)?reconcile(next,{initial,paint:false}):null;
      busy=false;
      if(initial||selected!==previousRole||focusItem){
        screen='browse';kbKey='';expandedKey='';resetHistory();
        const counts=rowFor(selected);
        tab=focusItem?T.category(focusItem.kind):tabsFor(counts).find(kind=>counts&&countOf(counts,kind))||'decision';
        if(focusItem?.terminal)focusHistory=focus;
        if(tab==='task'&&focusItem){
          focusedTask=focus;expandedTasks.add(focus);showFinished=focusItem.terminal;
        }else if(focusItem){
          showHistory=focusItem.terminal;
          if(focusItem.deferred_at)showDeferred=true;
          if(!focusItem.terminal)kbKey=key(selected,focus);
        }
        if(archivedTarget)archivedOpen=true;
        render();
        if(archivedTarget)message(`${archivedTarget.name} is archived. Restore it from Archived boards to review it.`);
        if(focusItem&&revealFocus(focus))focusHistory=0;
      }else if(wasExpired)render();
      else if(changed)preserveView(()=>render(changed),changed);
    }catch(e){
      busy=false;
      if(!session||expired)expire();
      else{message(e.message);if(initial)render();}
    }
    finally{
      busy=false;update();
      if(pendingLaunch)applyPendingLaunch();
      else if(session&&!expired&&!finished){
        liveConnection=new AbortController();void watchBoards(liveConnection.signal);
      }
    }
  }
  function applyPendingLaunch(){
    if(busy||answering||!pendingLaunch)return;
    const launch=pendingLaunch;pendingLaunch=null;
    if(finished){
      history.replaceState(null,'',launch.path+'#'+new URLSearchParams({ticket:launch.ticket}));
      location.reload();return;
    }
    void launchDecide(launch);
  }
  // The standalone server says when a newer release exists, or why installing
  // one failed. Anything else, including a host without this resource, shows nothing.
  const dismissedKey='review.release.dismissed';
  async function showRelease(){
    let notice;
    try{notice=await T.request('/release',{signal:AbortSignal.timeout(8000)});}catch{return;}
    const slot=$('release'),seen=notice.latest&&`${notice.latest}${notice.error?' failed':''}`;
    if(!seen||storage.read(dismissedKey)===seen){slot.hidden=true;slot.replaceChildren();slot.dataset.seen='';return;}
    if(slot.dataset.seen===seen)return;
    slot.dataset.seen=seen;
    const text=el('span','release-text',notice.error?`Could not update to ${notice.latest}: ${notice.error}. Run `:`${notice.latest} is available. Run `);
    text.append(el('code','',notice.command));
    const copy=button('Copy',async()=>{
      if(await copyText(notice.command)){copy.textContent='Copied';setTimeout(()=>{copy.textContent='Copy';},1500);}
    },'clear');
    const dismiss=button('✕',()=>{storage.save(dismissedKey,seen);slot.hidden=true;},'clear');
    dismiss.setAttribute('aria-label','Dismiss update notice');
    slot.replaceChildren(text,copy,dismiss);
    slot.hidden=false;
  }
  setInterval(()=>{if(session&&!expired&&!finished)void showRelease();},3600000);
  records=loadDrafts();
  window.addEventListener('hashchange',()=>{
    const launch=readLaunch();if(!launch)return;
    pendingLaunch=launch;applyPendingLaunch();
  });
  await launchDecide(initialLaunch,true);
})();
