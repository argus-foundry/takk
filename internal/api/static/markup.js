globalThis.BoardDecisions = (() => {
  function noteError(item,draft) {
    if(typeof draft?.note!=='string')return 'Enter a note before submitting.';
    if(new TextEncoder().encode(draft.note).length>4096)return 'Shorten this note to 4 KiB or less.';
    const transition=item.transitions?.find(t=>t.key===(item.kind==='decision'&&draft.choice?'answer':draft.action));
    if(item.setup&&draft.choice==='named'&&!draft.note.trim())return 'Enter the preference details before submitting.';
    const options=item.fields?.[transition?.options_field]||item.structured;
    const needsNote=draft.choice==='other'||!!(draft.choice&&options?.require_alternate_note&&draft.choice!==options.recommended);
    if(!draft.note.trim()&&(needsNote||(transition?.require_feedback||transition?.feedback==='comment')&&!(draft.annotations||[]).length&&!draft.images?.length)){
      return 'Add a note to send this response (up to 4 KiB).';
    }
    return '';
  }
  function valid(item,draft) {
    if (!draft || noteError(item,draft)) return false;
    const a=draft.annotations||[];if(!Array.isArray(a))return false;
    if(draft.stale||a.length>20||a.some(v=>!v||!['COMMENT','DELETION'].includes(v.type)||typeof v.comment!=='string'||new TextEncoder().encode(v.comment).length>4096||(v.type==='COMMENT'&&!v.comment.trim())))return false;
    const transition=item.transitions?.find(t=>t.key===(item.kind==='decision'&&draft.choice?'answer':draft.action));
    if(!transition)return false;
    const images=!!draft.images?.length;
    if(images&&transition.feedback==='silent')return false;
    if(!['decision','fyi','action','todo'].includes(item.kind)){
      if(transition.feedback==='answer'){
        const options=item.fields?.[transition.options_field]?.options;
        return options ? (draft.choice==='other' ? !!draft.note.trim() : options.some(o=>o.id===draft.choice)) : !!(draft.choice||draft.note.trim());
      }
      return !transition.require_feedback&&transition.feedback!=='comment'||!!draft.note.trim()||!!a.length||images;
    }
    if(item.kind==='decision'&&!draft.choice&&draft.action==='comment')return !!draft.note.trim()||!!a.length||images;
    if(isCompletion(item.kind))return !a.length&&(draft.action==='comment'?!!draft.note.trim()||images:!item.started_at&&(item.kind==='todo'?['done','dropped','start']:['done']).includes(draft.action));
    if(item.kind==='fyi')return ['comment','dismiss','comment_and_dismiss'].includes(draft.action)&&(draft.action==='dismiss'?!a.length:(!!draft.note.trim()||!!a.length||images));
    if (draft.choice === 'other') return !!draft.note.trim();
    return !!item.structured?.options.some(option => option.id === draft.choice);
  }
  function appendLink(parent,label,url,doc) {
    const link=doc.createElement('a');
    link.textContent=label;
    link.setAttribute('href',url);
    link.setAttribute('target','_blank');
    link.setAttribute('rel','noopener noreferrer');
    parent.append(link);
  }
  function links(parent,text,doc,localPaths) {
    const appendPlain=value=>{
      if(localPaths&&globalThis.BoardLocalPaths)globalThis.BoardLocalPaths.append(parent,value,doc);
      else parent.append(doc.createTextNode(value));
    };
    let at=0;
    for(const match of text.matchAll(/\bhttps?:\/\/[^\s<>"'`]+/gi)) {
      let url=match[0];
      // Sentence punctuation is text; balanced URL brackets stay in the link.
      const pairs={')':'(',']':'[','}':'{'};
      while(url) {
        const end=url.slice(-1),open=pairs[end];
        if(/[.,!?:;]/.test(end) || (open && url.split(end).length>url.split(open).length))url=url.slice(0,-1);else break;
      }
      try {const parsed=new URL(url);if(!['http:','https:'].includes(parsed.protocol) || !parsed.hostname)continue;}catch{continue;}
      appendPlain(text.slice(at,match.index));
      appendLink(parent,url,url,doc);
      at=match.index+url.length;
    }
    appendPlain(text.slice(at));
  }
  function closingParens(text) {
    const open=[],pairs=new Map();
    for(const match of text.matchAll(/[()]/g)) {
      if(match[0]==='(')open.push(match.index);
      else if(open.length)pairs.set(open.pop(),match.index);
    }
    return pairs;
  }
  function safeDestination(url) {
    if(!/^(?:https?:\/\/|mailto:)/i.test(url)||/[\s\x00-\x1f\x7f]/.test(url))return false;
    try {
      const parsed=new URL(url);
      return parsed.protocol==='mailto:' ? !!parsed.pathname : !!parsed.hostname;
    } catch {
      return false;
    }
  }
  function inline(parent,text,doc,localPaths) {
    const tokens=/`[^`]+`|\*\*[^*]+\*\*|\[([^[\]\r\n]+)\]\(/g;
    let at=0,parens;
    for(let match;(match=tokens.exec(text));) {
      if(match[1]!==undefined) {
        parens??=closingParens(text);
        const start=tokens.lastIndex,end=parens.get(start-1);
        if(end===undefined)continue;
        links(parent,text.slice(at,match.index),doc,localPaths);
        const url=text.slice(start,end);
        if(safeDestination(url))appendLink(parent,match[1],url,doc);
        else parent.append(doc.createTextNode(text.slice(match.index,end+1)));
        at=tokens.lastIndex=end+1;
        continue;
      }
      links(parent,text.slice(at,match.index),doc,localPaths);
      const bold=match[0].startsWith('**'),node=doc.createElement(bold ? 'strong':'code');
      const content=match[0].slice(bold?2:1,bold?-2:-1);
      if(bold)inline(node,content,doc,localPaths);else node.textContent=content;
      parent.append(node);at=match.index+match[0].length;
    }
    links(parent,text.slice(at),doc,localPaths);
  }
  // options.blocks adds headings and fenced code, for file previews. Board item
  // text stays without them: annotation anchors hash its rendered text.
  function markup(text,doc,localPaths,options) {
    const root=doc.createElement('div');let lists=[],paragraph=null,blocks=0,fence='',code=null,codeLines=[];
    const closeFence=()=>{code.textContent=codeLines.join('\n');fence='';codeLines=[];};
    const block=node=>{if(blocks++)root.append(doc.createTextNode('\n'));root.append(node);lists=[];paragraph=null;};
    let source=String(text || '');
    if(options?.blocks)source=source.replace(/\r\n?/g,'\n');
    for (const line of source.split('\n')) {
      if(fence){
        const end=line.match(/^ {0,3}(`{3,}|~{3,})[ \t]*$/);
        if(end?.[1].startsWith(fence))closeFence();else codeLines.push(line);
        continue;
      }
      if(options?.blocks){
        const start=line.match(/^ {0,3}(?:(`{3,})[^`]*|(~{3,}).*)$/);
        if(start){const pre=doc.createElement('pre');code=doc.createElement('code');pre.append(code);block(pre);fence=start[1]||start[2];continue;}
        const heading=line.match(/^ {0,3}(#{1,6})[ \t]+(.*)$/);
        if(heading){const node=doc.createElement('h'+heading[1].length);inline(node,heading[2].replace(/(^|[ \t]+)#+[ \t]*$/,'').trim(),doc,localPaths);block(node);continue;}
      }
      if (!line.trim()) {lists=[];paragraph=null;continue;}
      const bullet=line.match(/^(\s*)(- |\d+\. )(.*)$/);
      if (bullet) {
        const tag=bullet[2]==='- '?'ul':'ol',depth=bullet[1].length;
        while(lists.length&&lists.at(-1).depth>depth)lists.pop();
        if(lists.at(-1)?.depth===depth&&lists.at(-1).tag!==tag)lists.pop();
        if(!lists.length||lists.at(-1).depth<depth){const node=doc.createElement(tag),parent=lists.at(-1)?.lastItem||root;parent.append(node);lists.push({depth,tag,node});}
        const current=lists.at(-1),list=current.node;
        if(blocks++)list.append(doc.createTextNode('\n'));
        const li=doc.createElement('li');inline(li,bullet[3],doc,localPaths);list.append(li);current.lastItem=li;paragraph=null;
      } else {
        lists=[];if (!paragraph) {paragraph=doc.createElement('p');if(blocks++)root.append(doc.createTextNode('\n'));root.append(paragraph);} else paragraph.append(doc.createTextNode(' '));inline(paragraph,line,doc,localPaths);
      }
    }
    if(fence)closeFence();
    return root;
  }
  function batches(records) {
    const groups=new Map();
    for(const record of records){const key=record.role;let group=groups.get(key);if(!group){group=[];groups.set(key,group);}group.push(record);}
    return [...groups.values()].flatMap(group=>{const out=[];for(let n=0;n<group.length;n+=16)out.push({role:group[0].role,records:group.slice(n,n+16)});return out;});
  }
  const TABS=['decision','fyi','action','todo','task','other'];
  const isCompletion=kind=>kind==='action'||kind==='todo';
  // Bands: 0 blocking actions, 1 decisions/FYIs/ready non-blocking actions, 2 pending items and todos. Ascending id inside a band.
  function band(item){if(item.kind==='todo'||item.trigger_pending)return 2;return item.kind==='action'&&item.blocking?0:1;}
  function order(items){return [...items].sort((a,b)=>band(a)-band(b)||a.id-b.id);}
  function cycleTab(tab,direction,hasOpen){
    const at=TABS.indexOf(tab),size=TABS.length;
    for(let step=1;step<size;step++){
      const kind=TABS[(at+step*direction+size)%size];
      if(hasOpen(kind))return kind;
    }
    return tab;
  }
  function editable(target){return !!target?.closest?.('input,textarea,select,[contenteditable]:not([contenteditable="false"]),[role="textbox"]');}
  function navigate(e,rows,role,tab,hasOpen){
    if(e.isComposing||e.altKey||e.shiftKey||!(e.metaKey||e.ctrlKey)||editable(e.target)||!rows.length)return null;
    if(e.key==='ArrowUp'||e.key==='ArrowDown'){const at=rows.findIndex(row=>row.board_id===role);return {role:rows[Math.max(0,Math.min(rows.length-1,at+(e.key==='ArrowDown'?1:-1)))].board_id,tab};}
    if(e.key==='ArrowLeft'||e.key==='ArrowRight')return {role,tab:cycleTab(tab,e.key==='ArrowRight'?1:-1,hasOpen)};
    return null;
  }
  return {valid,noteError,markup,inline,batches,editable,navigate,TABS,isCompletion,band,order,cycleTab};
})();
