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
      // Count once; recounting after each character would stall on long runs.
      const excess={};
      for(const [close,open] of Object.entries(pairs))excess[close]=url.split(close).length-url.split(open).length;
      let length=url.length;
      for(;length;length--) {
        const end=url[length-1];
        if(excess[end]>0)excess[end]--;else if(!/[.,!?:;]/.test(end))break;
      }
      url=url.slice(0,length);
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
  // One rule rather than a URL parser, so the server can decide exactly the same.
  const SAFE_DESTINATION=/^(?:https?:\/\/(?:[^\/\\?#]*@)?(?:\[[0-9a-f:.]+\]|[^\/\\?#:@[\]<>{}|^$%"`]+)(?::\d*)?(?:[\/?#]|$)|mailto:[^?#])/i;
  const safeDestination=url=>!/[\s\x00-\x1f\x7f]/.test(url)&&SAFE_DESTINATION.test(url);
  function inline(parent,text,doc,localPaths) {
    const tokens=/`[^`]+`|\*\*[^*]+\*\*|~~[^~ \t](?:[^~]*[^~ \t])?~~|\[([^[\]\r\n]+)\]\(/g;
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
      const code=match[0].startsWith('`'),width=code?1:2;
      const node=doc.createElement(code ? 'code':match[0].startsWith('*') ? 'strong':'del');
      const content=match[0].slice(width,-width);
      if(!code)inline(node,content,doc,localPaths);
      else if(localPaths&&globalThis.BoardLocalPaths?.whole(content,doc))globalThis.BoardLocalPaths.append(node,content,doc);
      else node.textContent=content;
      parent.append(node);at=match.index+match[0].length;
    }
    links(parent,text.slice(at),doc,localPaths);
  }
  // The server recomputes the rendered text of item bodies to check annotation
  // anchors, so these rules must match boardRenderedText in Go.
  const FENCE=/^( {0,3})(?:(`{3,})[^`]*|(~{3,})(?!~).*)$/,FENCE_END=/^ {0,3}(`{3,}|~{3,})[ \t]*$/;
  const HEADING=/^ {0,3}(#{1,6})[ \t](.*)$/,RULE=/^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/;
  const QUOTE=/^ {0,3}> ?(.*)$/,BULLET=/^(\s*)([-*+] |\d+\. )(.*)$/,TASK=/^\[([ xX])\](?:[ \t]|$)(.*)$/;
  const MAX_QUOTE_DEPTH=8;
  // Empty cells added to short rows per text. Unbounded, a few wide rows of
  // input would grow into millions of cells.
  const MAX_PADDED_CELLS=1000;
  // Drops a closing run of #, without a regex that backtracks over long spaces.
  function headingText(text) {
    let end=text.length;
    while(end&&(text[end-1]===' '||text[end-1]==='\t'))end--;
    let at=end;
    while(at&&text[at-1]==='#')at--;
    return (at<end&&(!at||text[at-1]===' '||text[at-1]==='\t')?text.slice(0,at):text).trim();
  }
  // Cells of a pipe table line, or null without a dividing pipe. Pipes that are
  // escaped or inside inline code do not divide.
  function cells(line) {
    const text=line.trim(),parts=[''];
    for(let n=0;n<text.length;n++){
      let add=text[n];
      if(add==='\\'&&text[n+1]==='|'){add='|';n++;}
      else if(add==='`'){
        const end=text.indexOf('`',n+1);
        if(end>n+1){add=text.slice(n,end+1).replaceAll('\\|','|');n=end;}
      } else if(add==='|'){parts.push('');continue;}
      parts[parts.length-1]+=add;
    }
    if(parts.length<2)return null;
    if(text.startsWith('|'))parts.shift();
    if(parts.at(-1)==='')parts.pop();
    return parts.map(part=>part.trim());
  }
  function tableAt(lines,n,budget) {
    const head=cells(lines[n]);
    if(!head?.length||BULLET.test(lines[n]))return null;
    const rule=cells(lines[n+1]||'');
    if(rule?.length!==head.length||!rule.every(cell=>/^:?-+:?$/.test(cell)))return null;
    const align=rule.map(cell=>cell.endsWith(':')?(cell.startsWith(':')?'center':'right'):cell.startsWith(':')?'left':'');
    const rows=[];let end=n+2;
    for(;end<lines.length;end++){
      const line=lines[end];
      if([FENCE,HEADING,RULE,QUOTE,BULLET].some(start=>start.test(line)))break;
      const row=cells(line);
      if(!row)break;
      // Extra cells join the last one, so no text is lost.
      if(row.length>head.length)row.push(row.splice(head.length-1).join(' | '));
      for(;row.length<head.length&&budget.cells;budget.cells--)row.push('');
      rows.push(row);
    }
    return {head,align,rows,end};
  }
  function tableNode({head,align,rows},doc,localPaths) {
    const wrap=doc.createElement('div'),table=doc.createElement('table');
    wrap.className='md-table';
    for(const [name,value] of [['tabindex','0'],['role','region'],['aria-label','Table']])wrap.setAttribute(name,value);
    const row=(parent,tag,values)=>{
      const tr=doc.createElement('tr');
      values.forEach((value,n)=>{
        // Tabs and newlines separate the text; table layout ignores them.
        if(n)tr.append(doc.createTextNode('\t'));
        const cell=doc.createElement(tag);
        if(tag==='th')cell.setAttribute('scope','col');
        if(align[n])cell.setAttribute('data-align',align[n]);
        inline(cell,value,doc,localPaths);tr.append(cell);
      });
      parent.append(tr);
    };
    const thead=doc.createElement('thead');row(thead,'th',head);table.append(thead);
    if(rows.length){
      const tbody=doc.createElement('tbody');
      table.append(doc.createTextNode('\n'),tbody);
      rows.forEach((values,n)=>{if(n)tbody.append(doc.createTextNode('\n'));row(tbody,'td',values);});
    }
    wrap.append(table);
    return wrap;
  }
  function blocks(root,lines,doc,localPaths,depth,budget) {
    let lists=[],paragraph=null,count=0;
    const block=node=>{if(count++)root.append(doc.createTextNode('\n'));root.append(node);lists=[];paragraph=null;};
    for(let n=0;n<lines.length;n++){
      const line=lines[n];
      const fence=line.match(FENCE);
      if(fence){
        const marker=fence[2]||fence[3],indent=new RegExp(`^ {0,${fence[1].length}}`),content=[];
        while(++n<lines.length){
          if(lines[n].match(FENCE_END)?.[1].startsWith(marker))break;
          content.push(lines[n].replace(indent,''));
        }
        const pre=doc.createElement('pre'),code=doc.createElement('code');
        code.textContent=content.join('\n');pre.append(code);block(pre);continue;
      }
      const heading=line.match(HEADING);
      if(heading){const node=doc.createElement('h'+heading[1].length);inline(node,headingText(heading[2]),doc,localPaths);block(node);continue;}
      if(RULE.test(line)){block(doc.createElement('hr'));continue;}
      if(depth<MAX_QUOTE_DEPTH&&QUOTE.test(line)){
        const quoted=[];
        for(let match;n<lines.length&&(match=lines[n].match(QUOTE));n++)quoted.push(match[1]);
        n--;
        const node=doc.createElement('blockquote');blocks(node,quoted,doc,localPaths,depth+1,budget);block(node);continue;
      }
      if(!line.trim()){lists=[];paragraph=null;continue;}
      const table=tableAt(lines,n,budget);
      if(table){block(tableNode(table,doc,localPaths));n=table.end-1;continue;}
      const bullet=line.match(BULLET);
      if(bullet){
        const ordered=/\d/.test(bullet[2]),tag=ordered?'ol':'ul',level=bullet[1].length;
        while(lists.length&&lists.at(-1).level>level)lists.pop();
        if(lists.at(-1)?.level===level&&lists.at(-1).tag!==tag)lists.pop();
        if(!lists.length||lists.at(-1).level<level){
          const node=doc.createElement(tag),parent=lists.at(-1)?.lastItem||root,first=parseInt(bullet[2],10);
          if(ordered&&first!==1)node.setAttribute('start',String(first));
          parent.append(node);lists.push({level,tag,node});
        }
        const current=lists.at(-1),list=current.node;
        if(count++)list.append(doc.createTextNode('\n'));
        const li=doc.createElement('li'),task=bullet[3].match(TASK);
        if(task){
          const box=doc.createElement('span'),done=task[1]!==' ';
          li.className='md-task';box.className=done?'md-checkbox checked':'md-checkbox';
          box.setAttribute('role','img');box.setAttribute('aria-label',done?'Done':'Not done');
          li.append(box);
        }
        inline(li,task?task[2].replace(/^[ \t]+/,''):bullet[3],doc,localPaths);list.append(li);current.lastItem=li;paragraph=null;
        continue;
      }
      lists=[];
      if(!paragraph){paragraph=doc.createElement('p');if(count++)root.append(doc.createTextNode('\n'));root.append(paragraph);}
      else paragraph.append(doc.createTextNode(' '));
      inline(paragraph,line,doc,localPaths);
    }
  }
  function markup(text,doc,localPaths) {
    const root=doc.createElement('div');
    root.className='md';
    blocks(root,String(text||'').replace(/\r\n?/g,'\n').split('\n'),doc,localPaths,0,{cells:MAX_PADDED_CELLS});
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
