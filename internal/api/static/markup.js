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
    if(label!==null)link.textContent=label;
    link.setAttribute('href',url);
    link.setAttribute('target','_blank');
    link.setAttribute('rel','noopener noreferrer');
    parent.append(link);
    return link;
  }
  // One rule rather than a URL parser, so the server can decide exactly the same.
  const SAFE_DESTINATION=/^(?:https?:\/\/(?:[^\/\\?#]*@)?(?:\[[0-9a-f:.]+\]|[^\/\\?#:@[\]<>{}|^$%"`]+)(?::\d*)?(?:[\/?#]|$)|mailto:[^?#])/i;
  const safeDestination=url=>!/[\s\x00-\x1f\x7f]/.test(url)&&SAFE_DESTINATION.test(url);

  // The server recomputes the rendered text of item bodies and fields to check
  // annotation anchors. Everything below that decides what text appears is
  // mirrored in internal/board/markdown.go; change both together. Inline text is
  // read as code points so both sides count the same way.
  const MAX_DEPTH=8,MAX_INLINE_DEPTH=16;
  // Empty cells added to short rows per text. Unbounded, a few wide rows of
  // input would grow into millions of cells.
  const MAX_PADDED_CELLS=1000;
  // Fixed ranges rather than Unicode classes, whose tables differ between the
  // server and each browser. Anything neither space nor punctuation is a letter.
  const PUNCT=/[!-\/:-@[-`{-~\u00a1-\u00a9\u00ab-\u00b4\u00b6-\u00b9\u00bb-\u00bf\u00d7\u00f7\u200b-\u2027\u202a-\u202e\u2030-\u205e\u2060-\u2bff\u3001-\u303f\ufe00-\ufe6f\uff01-\uff0f\uff1a-\uff20\uff3b-\uff40\uff5b-\uff65\u{1f000}-\u{1faff}]/u;
  const isSpace=c=>c===undefined||/\s/u.test(c);
  const isPunct=c=>c!==undefined&&PUNCT.test(c);
  const isAlnum=c=>c!==undefined&&!isSpace(c)&&!isPunct(c);
  const isDigit=c=>c>='0'&&c<='9';
  const isWord=c=>c!==undefined&&/^[A-Za-z0-9]$/.test(c);
  const ENTITIES={amp:'&',lt:'<',gt:'>',quot:'"',apos:"'",nbsp:'\u00a0',ensp:'\u2002',emsp:'\u2003',thinsp:'\u2009',
    ndash:'–',mdash:'—',hellip:'…',lsquo:'‘',rsquo:'’',ldquo:'“',rdquo:'”',laquo:'«',raquo:'»',
    copy:'©',reg:'®',trade:'™',deg:'°',plusmn:'±',times:'×',divide:'÷',minus:'−',micro:'µ',middot:'·',bull:'•',
    para:'¶',sect:'§',dagger:'†',euro:'€',pound:'£',yen:'¥',cent:'¢',frac12:'½',frac14:'¼',frac34:'¾',sup2:'²',sup3:'³',
    larr:'←',uarr:'↑',rarr:'→',darr:'↓',harr:'↔',lArr:'⇐',rArr:'⇒',hArr:'⇔',le:'≤',ge:'≥',ne:'≠',asymp:'≈',infin:'∞',sum:'∑',
    check:'✓',cross:'✗',star:'☆',starf:'★'};

  // Positions of every run of backticks, by length, so finding a closer is cheap.
  function backtickRuns(c) {
    const runs=new Map();
    for(let n=0;n<c.length;n++){
      if(c[n]!=='`')continue;
      let end=n;while(c[end]==='`')end++;
      let list=runs.get(end-n);if(!list)runs.set(end-n,list=[]);list.push(n);
      n=end-1;
    }
    return runs;
  }
  // The code span opening at n: the width of its backtick run and, when another
  // run of that width follows, where that run starts.
  function codeSpan(c,n,runs) {
    let width=0;while(c[n+width]==='`')width++;
    const list=runs.get(width)||[];
    let low=0,high=list.length;
    while(low<high){const mid=(low+high)>>1;if(list[mid]<n+width)low=mid+1;else high=mid;}
    return {width,close:list[low]};
  }
  const ascii=(c,from,to)=>c.slice(from,to).join('');
  const INERT=['kbd','sub','sup'];
  function tagAt(c,n) {
    const match=ascii(c,n,n+8).match(/^<(\/?)(kbd|sub|sup)>|^<br ?\/?>/i);
    if(!match)return null;
    return {name:(match[2]||'br').toLowerCase(),close:!!match[1],width:match[0].length};
  }
  // Matching brackets, parentheses and tags, found once per text.
  function scanPairs(c) {
    const runs=backtickRuns(c),square=new Map(),round=new Map(),tags=new Map();
    const squares=[],rounds=[],open={kbd:[],sub:[],sup:[]},marks=[],opens=[];
    for(let n=0;n<c.length;n++){
      const ch=c[n];
      if(ch==='\\'){n++;continue;}
      if(ch==='`'){
        const {width,close}=codeSpan(c,n,runs);
        n=(close===undefined?n:close)+width-1;continue;
      }
      if(ch==='['){squares.push(n);opens.push(n);}
      else if(ch===']'){
        const from=squares.pop();
        if(from===undefined)continue;
        square.set(from,n);
        // An image may sit inside a link's label; another link may not.
        if(c[n+1]==='('&&c[from-1]!=='!')marks.push(n);
      }
      else if(ch==='(')rounds.push(n);
      else if(ch===')'){if(rounds.length)round.set(rounds.pop(),n);}
      else if(ch==='<'){
        const tag=tagAt(c,n);
        if(!tag||!INERT.includes(tag.name))continue;
        if(!tag.close)open[tag.name].push(n);
        else if(open[tag.name].length)tags.set(open[tag.name].pop(),n);
        n+=tag.width-1;
      }
    }
    return {runs,square,round,tags,marks,opens};
  }
  // Whether a sorted list of positions has one inside [from, to).
  function within(list,from,to) {
    let low=0,high=list.length;
    while(low<high){const mid=(low+high)>>1;if(list[mid]<from)low=mid+1;else high=mid;}
    return list[low]<to;
  }
  const refKey=text=>text.replace(/\s+/g,' ').trim().replace(/[A-Z]+/g,letters=>letters.toLowerCase());
  const TITLE=/^(?:"([^"]*)"|'([^']*)'|\(([^()]*)\))$/;
  // "url", "url 'title'" or "<a path with spaces> 'title'".
  function destination(text) {
    const whole=text.trim();
    let url=whole,rest='';
    if(whole.startsWith('<')&&whole.includes('>')){const end=whole.indexOf('>');url=whole.slice(1,end);rest=whole.slice(end+1).trim();}
    else {const space=whole.search(/\s/);if(space>=0){url=whole.slice(0,space);rest=whole.slice(space).trim();}}
    const title=rest.match(TITLE);
    if(rest&&!title)return {url:whole};
    return {url,title:title?.[1]??title?.[2]??title?.[3]};
  }
  const LOCAL=/^(?:~\/|\/(?!\/))/;
  // Sentence punctuation, unbalanced brackets and closing emphasis are not part
  // of an address. Counted once; recounting would stall on long runs.
  function urlEnd(c,from,end,pending) {
    const unclosed={...pending};
    const excess={')':0,']':0,'}':0},opening={'(':')','[':']','{':'}'};
    for(let n=from;n<end;n++){if(c[n] in excess)excess[c[n]]++;else if(c[n] in opening)excess[opening[c[n]]]--;}
    for(;end>from;end--){
      const last=c[end-1];
      if(excess[last]>0)excess[last]--;
      else if(unclosed[last]>0)unclosed[last]--;
      else if(!/^[.,!?:;]$/.test(last))break;
    }
    return end;
  }
  // A lowercase word between double underscores is a name, such as __init__.
  function dunder(c,n,hi) {
    let end=n+2;while(end<hi&&/^[a-z0-9_]$/.test(c[end]))end++;
    return end-n>4&&c[end-1]==='_'&&c[end-2]==='_'&&!isAlnum(c[end])?end:0;
  }
  function globSuffix(c,n) {
    if(c[n]==='.')return isAlnum(c[n+1]);
    if(c[n]!=='_'&&c[n]!=='-')return false;
    let end=n+1;while(c[end]==='_'||c[end]==='-'||isAlnum(c[end]))end++;
    return c[end]==='.'&&isAlnum(c[end+1]);
  }
  // Whether a run of *, _ or ~ can open or close. Stricter than GitHub so that
  // globs, paths, identifiers and arithmetic stay text.
  function flanking(c,n,width,{open,pending,slashed}) {
    const ch=c[n],prev=c[n-1],next=c[n+width];
    const left=!isSpace(next)&&(!isPunct(next)||isSpace(prev)||isPunct(prev));
    const right=!isSpace(prev)&&(!isPunct(prev)||isSpace(next)||isPunct(next));
    if(ch==='~'){
      if(width>2||(width===1&&((isAlnum(prev)&&isAlnum(next))||prev==='/')))return [false,false];
      return [!isSpace(next)&&!(width===1&&next==='/'),!isSpace(prev)&&!(width===1&&(next==='/'||isDigit(next)))];
    }
    let canOpen=left,canClose=right;
    if(ch==='_'){canOpen=left&&(!right||isPunct(prev));canClose=right&&(!left||isPunct(next));}
    // A slash makes a marker part of a path or glob, except where it ends bold
    // text such as "**see /tmp/**" or sits between "**yes**/**no**".
    if(prev==='/'){
      if(!(c[n-2]===ch&&isAlnum(next)))canOpen=false;
      if(!isAlnum(next)&&!(pending[ch]&&!slashed[ch]&&(ch!=='*'||width>1)))canClose=false;
    }
    if(next==='/'&&(!isAlnum(prev)||slashed[ch]))canClose=false;
    // Wildcards in code-like text: count(*), a[*], '*', s3:*, (_, x).
    if(/^[)\]},;:]$/.test(next)&&(width===1||/^[([{]$/.test(prev)))canOpen=false;
    // A quoted wildcard, as in "s3:*" or "users.*".
    if(width===1&&/^[:.“‘]$/.test(prev)&&/^["'”’]$/.test(next))canOpen=false;
    if(/^[([{]$/.test(prev)&&/^[)\]},;:]$/.test(next))canClose=false;
    if(/^["']$/.test(prev)&&next===prev)return [false,false];
    if(ch==='*'){
      if(width===1){
        if(isAlnum(prev)&&isAlnum(next))return [false,false];
        if((prev==='-'||(prev==='_'&&!open._))&&isAlnum(c[n-2]))return [false,false];
      } else if(isDigit(prev)&&isDigit(next))return [false,false];
      else if(isAlnum(prev)&&isDigit(next)){
        // An exponent such as x**2, unless the number is itself bold, as in v**4**.
        let end=n+width;
        while(isDigit(c[end]))end++;
        if(c[end]!=='*'||c[end+1]!=='*'){canOpen=false;if(!pending['*'])canClose=false;}
      }
    } else {
      // The _ after a wildcard, as in test_*_spec.
      if(prev==='*'&&!open['*']&&(isAlnum(c[n-2])||c[n-2]==='_'))canOpen=false;
      if(next==='('||(next==='.'&&isAlnum(c[n+width+1])))canClose=false;
      if(prev==='.'&&isAlnum(c[n-2]))canOpen=false;
    }
    return [canOpen,canClose];
  }
  // Pairs emphasis delimiters, as CommonMark does. Items form a linked list.
  function emphasis(head,delimiters) {
    for(let n=0;n<delimiters.length;n++){delimiters[n].index=n;delimiters[n].before=delimiters[n-1];delimiters[n].after=delimiters[n+1];}
    const bottom=new Map();
    let floor=-1;
    const unlist=d=>{if(d.before)d.before.after=d.after;if(d.after)d.after.before=d.before;d.gone=true;};
    const unlink=item=>{item.prev.next=item.next;if(item.next)item.next.prev=item.prev;};
    for(const closer of delimiters){
      if(closer.gone||!closer.canClose)continue;
      while(closer.count){
        const key=closer.ch+(closer.canOpen?1:0)+(closer.ch==='~'?closer.width:closer.width%3);
        const limit=Math.max(floor,bottom.get(key)??-1);
        let opener=closer.before;
        for(;opener&&opener.index>limit;opener=opener.before){
          if(opener.ch!==closer.ch||!opener.canOpen)continue;
          if(closer.ch==='~'){if(opener.width===closer.width)break;continue;}
          if((opener.canClose||closer.canOpen)&&(opener.width+closer.width)%3===0&&!(opener.width%3===0&&closer.width%3===0))continue;
          break;
        }
        if(!opener||opener.index<=limit){bottom.set(key,closer.before?closer.before.index:-1);break;}
        let height=0;
        for(let item=opener.item.next;item!==closer.item;item=item.next)height=Math.max(height,item.node.height||0);
        // Too deep: leave it as text and never look behind this point again.
        if(height+1>MAX_INLINE_DEPTH){floor=closer.index;break;}
        const use=closer.ch==='~'?closer.count:opener.count>=2&&closer.count>=2?2:1;
        const node={t:closer.ch==='~'?'del':use===2?'strong':'em',kids:[],height:height+1};
        for(let item=opener.item.next;item!==closer.item;item=item.next)node.kids.push(item.node);
        const wrapped={node,prev:opener.item,next:closer.item};
        opener.item.next=wrapped;closer.item.prev=wrapped;
        for(let inner=opener.after;inner!==closer;inner=inner.after)inner.gone=true;
        opener.after=closer;closer.before=opener;
        for(const d of [opener,closer]){
          d.count-=use;d.item.node.s=d.ch.repeat(d.count);
          if(!d.count){unlink(d.item);unlist(d);}
        }
      }
      if(closer.count&&!closer.canOpen&&!closer.gone)unlist(closer);
    }
    const nodes=[];
    for(let item=head.next;item;item=item.next){
      const node=item.node,last=nodes.at(-1);
      if(node.t==='text'&&last?.t==='text')last.parts.push(node.s);
      else nodes.push(node.t==='text'?{t:'text',parts:[node.s]}:node);
    }
    for(const node of nodes)if(node.parts){node.s=node.parts.join('');delete node.parts;}
    return nodes;
  }
  // Nodes for c[lo, hi). `text` holds the pairs and the whole-text definitions.
  function spans(text,lo,hi,depth,inLink) {
    const {c,pairs,refs,notes,soft}=text;
    const head={node:null,next:null};
    let tail=head,plain=[];
    // Openers seen, and how many marker characters are still waiting to close.
    const open={'*':0,'_':0,'~':0},pending={'*':0,'_':0,'~':0},delimiters=[];
    // Whether an opener stood before a slash, as the first marker of a glob does.
    const slashed={'*':false,'_':false,'~':false},state={open,pending,slashed};
    const push=node=>{const item={node,prev:tail,next:null};tail.next=item;tail=item;return item;};
    const flush=()=>{if(plain.length){push({t:'text',s:plain.join('')});plain=[];}};
    const add=node=>{flush();return push(node);};
    const literal=(from,to)=>{for(let n=from;n<to;n++)plain.push(c[n]);};
    const trimPlain=()=>{while(plain.length&&(plain.at(-1)===' '||plain.at(-1)==='\t'))plain.pop();};
    const inner=(from,to,link)=>depth<MAX_INLINE_DEPTH?spans(text,from,to,depth+1,link):[{t:'text',s:ascii(c,from,to)}];
    const height=kids=>1+kids.reduce((n,kid)=>Math.max(n,kid.height||0),0);
    const wrap=(t,kids,extra)=>add({t,kids,height:height(kids),...extra});
    // A link or image starting with the [ at n. Returns where to carry on.
    function linkAt(n,image) {
      if(inLink&&!image)return 0;
      const close=pairs.square.get(n),start=image?n-1:n;
      if(close===undefined||close>=hi||close===n+1&&!image)return 0;
      let url,title,end,byReference=false;
      if(c[close+1]==='('&&pairs.round.has(close+1)&&pairs.round.get(close+1)<hi){
        if(within(pairs.marks,n+1,close))return 0;
        end=pairs.round.get(close+1)+1;
        ({url,title}=destination(ascii(c,close+2,end-1)));
        const local=image&&LOCAL.test(url)&&!/[\x00-\x1f\x7f]/.test(url);
        if(!safeDestination(url)&&!local){literal(start,end);return end;}
      } else {
        if(!refs.size||close-n>1000||within(pairs.opens,n+1,close))return 0;
        let label=ascii(c,n+1,close);end=close+1;
        const second=c[close+1]==='['?pairs.square.get(close+1):undefined;
        if(second!==undefined&&second<hi){
          if(second-close>1000)return 0;
          if(second>close+2)label=ascii(c,close+2,second);
          end=second+1;
        }
        const ref=refs.get(refKey(label));
        if(!ref)return 0;
        ref.used=true;url=ref.url;title=ref.title;byReference=true;
      }
      // Without a label an image shows its address, but never a definition's: that
      // would repeat one long line at every use.
      if(image){add({t:'image',s:close>n+1?ascii(c,n+1,close):byReference?'image':url,url,title});return end;}
      wrap('link',inner(n+1,close,true),{url,title});
      return end;
    }
    for(let n=lo;n<hi;n++){
      const ch=c[n],prev=c[n-1];
      if(ch==='\\'){
        const next=n+1<hi?c[n+1]:'';
        if(next==='\n'){add({t:'br',s:'\n'});n++;}
        else if(/^[!-\/:-@[-`{-~]$/.test(next)){plain.push(next);n++;}
        else plain.push(ch);
        continue;
      }
      if(ch==='\n'){
        const hard=c[n-1]===' '&&c[n-2]===' ';
        trimPlain();
        if(hard)add({t:'br',s:'\n'});else plain.push(soft);
        continue;
      }
      if(ch==='`'){
        const {width,close}=codeSpan(c,n,pairs.runs);
        if(close===undefined||close+width>hi){literal(n,n+width);n+=width-1;continue;}
        let code=ascii(c,n+width,close).replaceAll('\n',' ');
        // The padding that lets a span start or end with a backtick.
        if(/^ (?:`.*|.*`) $/s.test(code))code=code.slice(1,-1);
        add({t:'code',s:code});n=close+width-1;continue;
      }
      if(ch==='<'){
        const tag=tagAt(c,n);
        if(tag&&tag.name==='br'&&n+tag.width<=hi){add({t:'br',s:'\n'});n+=tag.width-1;continue;}
        const close=tag&&!tag.close?pairs.tags.get(n):undefined;
        if(close!==undefined&&close+tag.width+1<=hi){wrap(tag.name,inner(n+tag.width,close,inLink));n=close+tag.width;continue;}
        let end=n+1;while(end<hi&&end-n<=2048&&c[end]!=='>'&&c[end]!=='<'&&!isSpace(c[end]))end++;
        if(c[end]==='>'&&end<hi&&!inLink){
          const target=ascii(c,n+1,end);
          const url=/^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$/.test(target)?'mailto:'+target:target;
          if(safeDestination(url)){add({t:'link',kids:[{t:'text',s:target}],url});n=end;continue;}
        }
        plain.push(ch);continue;
      }
      if(ch==='&'){
        const match=ascii(c,n,Math.min(hi,n+12)).match(/^&(?:#(\d{1,7})|#[xX]([0-9a-fA-F]{1,6})|([A-Za-z][A-Za-z0-9]{1,8}));/);
        let value;
        if(match?.[3])value=Object.hasOwn(ENTITIES,match[3])?ENTITIES[match[3]]:undefined;
        else if(match){
          const code=match[1]?parseInt(match[1],10):parseInt(match[2],16);
          value=!code||code>0x10ffff||(code>=0xd800&&code<=0xdfff)?'\ufffd':String.fromCodePoint(code);
        }
        if(value===undefined){plain.push(ch);continue;}
        plain.push(value);n+=match[0].length-1;continue;
      }
      if(ch==='!'&&c[n+1]==='['&&n+1<hi){
        const end=linkAt(n+1,true);
        if(end){n=end-1;continue;}
        plain.push(ch);continue;
      }
      if(ch==='['){
        const close=pairs.square.get(n);
        if(c[n+1]==='^'&&close!==undefined&&close<hi&&close-n<=66){
          const note=notes.get(ascii(c,n+2,close));
          if(note){
            if(!note.number){note.number=++text.counter.n;text.queue.push(note);}
            add({t:'fnref',s:String(note.number)});n=close;continue;
          }
        }
        const end=linkAt(n,false);
        if(end){n=end-1;continue;}
        plain.push(ch);continue;
      }
      if(ch==='*'&&c[n+1]!=='*'&&c[n-1]!=='*'&&globSuffix(c,n+1)){
        let end=n+1;while(end<hi&&(c[end]==='_'||c[end]==='-'||c[end]==='.'||isAlnum(c[end])))end++;
        literal(n,end);n=end-1;continue;
      }
      if(ch==='*'||ch==='_'||ch==='~'){
        let width=1;while(n+width<hi&&c[n+width]===ch)width++;
        if(ch==='_'&&width===2&&!isAlnum(prev)&&prev!=='_'){
          const end=dunder(c,n,hi);
          if(end){literal(n,end);n=end-1;continue;}
        }
        const [canOpen,canClose]=flanking(c,n,width,state);
        if(canOpen||canClose){
          const item=add({t:'text',s:ch.repeat(width)});
          delimiters.push({ch,width,count:width,canOpen,canClose,item});
          if(canOpen){open[ch]++;if(c[n+width]==='/')slashed[ch]=true;}
          if(canClose&&pending[ch])pending[ch]=Math.max(0,pending[ch]-width);
          else if(canOpen)pending[ch]+=width;
        } else literal(n,n+width);
        n+=width-1;continue;
      }
      // Addresses and paths are read whole, so their characters are never markers.
      if((ch==='h'||ch==='w')&&(!isWord(prev)&&(prev!=='_'||open._))){
        const start=ascii(c,n,n+8),www=ch==='w'&&/^www\./.test(start)&&(n===lo||isSpace(prev)||/^[(*_~]$/.test(prev));
        if(www||/^https?:\/\//i.test(start)){
          let end=n;while(end<hi&&!isSpace(c[end])&&!/^[<>"'`]$/.test(c[end]))end++;
          end=urlEnd(c,n,end,pending);
          const shown=ascii(c,n,end);
          if(!inLink&&linkable(www?'http://'+shown:shown,www)){add({t:'link',kids:[{t:'text',s:shown}],url:www?'http://'+shown:shown});}
          else literal(n,end);
          n=end-1;continue;
        }
      }
      if(ch==='/'||(ch==='~'&&c[n+1]==='/')){
        if(n===lo||isSpace(prev)||/^[([{*_~"']$/.test(prev)){
          let end=n;
          if(prev==='"'||prev==="'"){while(end<hi&&c[end]!==prev&&!/^[\n<>`]$/.test(c[end]))end++;if(c[end]!==prev)end=n;}
          if(end===n){
            while(end<hi&&!isSpace(c[end])&&!/^[<>"'`*]$/.test(c[end]))end++;
            const unclosed={...pending};
            while(end>n+1&&unclosed[c[end-1]]>0)unclosed[c[--end]]--;
          }
          literal(n,end);n=end-1;continue;
        }
      }
      plain.push(ch);
    }
    flush();
    return emphasis(head,delimiters);
  }
  function linkable(url,www) {
    try {
      const parsed=new URL(url);
      return ['http:','https:'].includes(parsed.protocol)&&!!parsed.hostname&&(!www||parsed.hostname.split('.').length>2);
    } catch {return false;}
  }
  // Inline nodes for one run of text. `soft` is what a line ending becomes.
  function parseInline(source,doc_,soft) {
    const c=Array.from(source);
    while(c.length&&(c.at(-1)===' '||c.at(-1)==='\t'||c.at(-1)==='\n'))c.pop();
    return spans({c,pairs:scanPairs(c),refs:doc_.refs,notes:doc_.notes,counter:doc_.counter,queue:doc_.queue,soft},0,c.length,0,false);
  }
  const emptyDocument=()=>({refs:new Map(),notes:new Map(),counter:{n:0},queue:[]});

  // Bare email addresses and local paths in text that stayed text.
  function plainText(parent,text,doc,localPaths) {
    const paths=value=>{
      if(localPaths&&globalThis.BoardLocalPaths)globalThis.BoardLocalPaths.append(parent,value,doc);
      else parent.append(doc.createTextNode(value));
    };
    let at=0;
    if(text.includes('@'))for(const match of text.matchAll(/(?<![^\s(<])[A-Za-z0-9._%+-]{1,64}@[A-Za-z0-9-]{1,63}(?:\.[A-Za-z0-9-]{1,63}){0,8}\.[A-Za-z]{2,24}(?![A-Za-z0-9_:\/@-])/g)) {
      paths(text.slice(at,match.index));
      appendLink(parent,match[0],'mailto:'+match[0],doc);
      at=match.index+match[0].length;
    }
    paths(text.slice(at));
  }
  function imageNode(node,doc) {
    if(!LOCAL.test(node.url)) {
      const link=appendLink({append(){}},node.s,node.url,doc);
      link.className='md-image';link.setAttribute('aria-label','Image: '+node.s);
      if(node.title)link.setAttribute('title',node.title);
      return link;
    }
    const paths=globalThis.BoardLocalPaths;
    const openable=paths?.openable(node.url,doc);
    const control=doc.createElement(openable?'button':'span');
    control.className='md-image';control.textContent=node.s;
    control.setAttribute('aria-label','Image: '+node.s);
    control.setAttribute('title',node.url);
    const group=doc.createElement('span');
    group.className='local-path';group.append(control);
    if(paths)group.append(paths.copyControl(node.url,doc));
    if(openable){
      control.setAttribute('type','button');
      control.addEventListener('click',event=>{event.preventDefault();event.stopPropagation();paths.open(node.url,control);});
    }
    return group;
  }
  const TAGS={em:'em',strong:'strong',del:'del',kbd:'kbd',sub:'sub',sup:'sup'};
  function emit(parent,nodes,doc,localPaths,inLink) {
    for(const node of nodes) {
      if(node.t==='text') {
        if(inLink)parent.append(doc.createTextNode(node.s));
        else plainText(parent,node.s,doc,localPaths);
      } else if(node.t==='code') {
        const code=doc.createElement('code');
        if(!inLink&&localPaths&&globalThis.BoardLocalPaths?.whole(node.s,doc))globalThis.BoardLocalPaths.append(code,node.s,doc);
        else code.textContent=node.s;
        parent.append(code);
      } else if(node.t==='br') {
        // The newline keeps the two lines apart in the text of the page.
        parent.append(doc.createElement('br'),doc.createTextNode('\n'));
      } else if(node.t==='fnref') {
        const mark=doc.createElement('sup');mark.className='md-fnref';mark.textContent=node.s;parent.append(mark);
      } else if(node.t==='image') parent.append(imageNode(node,doc));
      else if(node.t==='link') {
        const link=appendLink(parent,null,node.url,doc);
        if(node.title)link.setAttribute('title',node.title);
        emit(link,node.kids,doc,localPaths,true);
      } else {
        const element=doc.createElement(TAGS[node.t]);
        emit(element,node.kids,doc,localPaths,inLink);parent.append(element);
      }
    }
  }
  // One field of text: no blocks, and line endings are kept.
  function inline(parent,text,doc,localPaths) {
    emit(parent,parseInline(String(text??'').replace(/\r\n?/g,'\n'),emptyDocument(),'\n'),doc,localPaths,false);
  }

  const FENCE=/^( {0,3})(?:(`{3,})[^`]*|(~{3,})(?!~).*)$/s,FENCE_END=/^ {0,3}(`{3,}|~{3,})[ \t]*$/;
  const HEADING=/^ {0,3}(#{1,6})[ \t](.*)$/s,RULE=/^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/;
  const SETEXT=/^ {0,3}(==+|--+)[ \t]*$/;
  const QUOTE=/^ {0,3}> ?(.*)$/s,BULLET=/^([ \t]*)([-*+]|\d{1,9}[.)])([ \t]+)(.*)$/s,TASK=/^\[([ xX])\](?:[ \t]|$)(.*)$/s;
  const ALERT=/^[ \t]*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*$/i;
  const DETAILS=/^ {0,3}<details>[ \t]*(?:<summary>(.*)<\/summary>[ \t]*)?$/is,DETAILS_END=/^ {0,3}<\/details>[ \t]*$/i;
  const SUMMARY=/^ {0,3}<summary>(.*)<\/summary>[ \t]*$/is;
  const NOTE=/^ {0,3}\[\^([^\]\[ \t]{1,64})\]:[ \t]*(.*)$/su;
  const REFERENCE=/^ {0,3}\[([^\]\[^][^\]\[]{0,998})\]:[ \t]+(<[^<>]*>|[^ \t]+)(?:[ \t]+(?:"([^"]*)"|'([^']*)'|\(([^()]*)\)))?[ \t]*$/u;
  const MARKERS=/^[ \t]*(?:(?:[-*+]|\d{1,9}[.)])[ \t]+)+/;
  const blank=line=>!line.trim();
  // Columns of leading space, with tab stops every four.
  function indentOf(line) {
    let column=0;
    for(const ch of line){if(ch===' ')column++;else if(ch==='\t')column+=4-column%4;else break;}
    return column;
  }
  function dedent(line,columns) {
    let column=0,n=0;
    for(;n<line.length&&column<columns;n++){if(line[n]===' ')column++;else if(line[n]==='\t')column+=4-column%4;else break;}
    return ' '.repeat(Math.max(0,column-columns))+line.slice(n);
  }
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
    const c=Array.from(line.trim()),runs=backtickRuns(c),parts=[[]];
    for(let n=0;n<c.length;n++){
      if(c[n]==='\\'&&c[n+1]==='|'){parts.at(-1).push('|');n++;}
      else if(c[n]==='\\'&&c[n+1]==='`'){parts.at(-1).push('\\','`');n++;}
      else if(c[n]==='`'){
        const {width,close}=codeSpan(c,n,runs);
        const end=(close===undefined?n:close)+width;
        parts.at(-1).push(ascii(c,n,end).replaceAll('\\|','|'));n=end-1;
      } else if(c[n]==='|')parts.push([]);
      else parts.at(-1).push(c[n]);
    }
    if(parts.length<2)return null;
    const texts=parts.map(part=>part.join(''));
    if(c[0]==='|')texts.shift();
    if(texts.at(-1)==='')texts.pop();
    return texts.map(part=>part.trim());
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
    return {t:'table',head,align,rows,end};
  }
  // Where each <details> line ends, skipping lines inside fenced code.
  function detailsEnds(lines) {
    const ends=new Map(),open=[];
    // The open fence and, when it began on a list marker's line, its column.
    let marker='',column=0;
    for(let n=0;n<lines.length;n++){
      const line=lines[n];
      if(marker){
        // Leaving the list item ends its fence.
        if(blank(line)||indentOf(line)>=column){
          if(indentOf(line)<=column+3&&line.trimStart().match(FENCE_END)?.[1].startsWith(marker))marker='';
          continue;
        }
        marker='';
      }
      const items=line.match(MARKERS)?.[0]||'';
      const fence=line.slice(items.length).match(FENCE);
      column=items.length;
      if(fence)marker=fence[2]||fence[3];
      else if(DETAILS.test(line))open.push(n);
      else if(DETAILS_END.test(line)&&open.length)ends.set(open.pop(),n);
    }
    return ends;
  }
  // The lines from n that belong under a marker: deeper indented ones, with any
  // blank lines between them. Returns the next line to read.
  function continuation(lines,n,base,strip,into) {
    while(n<lines.length){
      let next=n;while(next<lines.length&&blank(lines[next]))next++;
      if(next===lines.length||indentOf(lines[next])<=base)break;
      for(;n<next;n++)into.push('');
      into.push(dedent(lines[n],Math.min(indentOf(lines[n]),strip)));n++;
    }
    return n;
  }
  const marker=match=>/\d/.test(match[2])?'ol':'ul';
  function listAt(lines,n,depth,doc_) {
    let match=lines[n].match(BULLET);
    const base=indentOf(match[1]),tag=marker(match),items=[],start=parseInt(match[2],10);
    let end=n;
    while(match){
      const spaces=match[3].length,strip=base+match[2].length+(spaces>4?1:spaces);
      const task=match[4].match(TASK);
      const content=[(task?task[2]:match[4]).replace(/^[ \t]+/,'')];
      end=continuation(lines,end+1,base,strip,content);
      items.push({done:task?task[1]!==' ':undefined,kids:blocks(content,depth+1,doc_)});
      let next=end;while(next<lines.length&&blank(lines[next]))next++;
      match=next<lines.length&&!RULE.test(lines[next])?lines[next].match(BULLET):null;
      if(match&&(indentOf(match[1])!==base||marker(match)!==tag))match=null;
      if(match)end=next;
    }
    return {t:'list',tag,start,items,end};
  }
  // The block tree. Definitions found on the way are collected in `doc_`.
  function blocks(lines,depth,doc_) {
    const nodes=[],ends=detailsEnds(lines);
    let paragraph=null;
    const block=node=>{nodes.push(node);paragraph=null;};
    for(let n=0;n<lines.length;n++){
      const line=lines[n];
      if(blank(line)){paragraph=null;continue;}
      if(!paragraph&&indentOf(line)>=4){
        const content=[dedent(line,4)];
        for(let next=n+1;next<lines.length;next++){
          if(blank(lines[next]))continue;
          if(indentOf(lines[next])<4)break;
          for(n++;n<next;n++)content.push(dedent(lines[n],4));
          content.push(dedent(lines[n],4));
        }
        block({t:'pre',s:content.join('\n')});continue;
      }
      const fence=line.match(FENCE);
      if(fence){
        const mark=fence[2]||fence[3],indent=new RegExp(`^ {0,${fence[1].length}}`),content=[];
        while(++n<lines.length){
          if(lines[n].match(FENCE_END)?.[1].startsWith(mark))break;
          content.push(lines[n].replace(indent,''));
        }
        block({t:'pre',s:content.join('\n')});continue;
      }
      const heading=line.match(HEADING);
      if(heading){block({t:'h',level:heading[1].length,text:headingText(heading[2])});continue;}
      const under=paragraph&&line.match(SETEXT);
      if(under){
        paragraph.t='h';paragraph.level=under[1][0]==='='?1:2;paragraph.text=paragraph.lines.join('\n').trim();
        paragraph=null;continue;
      }
      if(RULE.test(line)){block({t:'hr'});continue;}
      if(depth<MAX_DEPTH){
        if(QUOTE.test(line)){
          const quoted=[];
          for(let match;n<lines.length&&(match=lines[n].match(QUOTE));n++)quoted.push(match[1]);
          n--;
          const alert=quoted[0].match(ALERT);
          if(alert)quoted.shift();
          block({t:'quote',alert:alert?.[1].toLowerCase(),kids:blocks(quoted,depth+1,doc_)});continue;
        }
        const details=ends.has(n)&&line.match(DETAILS);
        if(details){
          const end=ends.get(n);
          let summary=details[1],from=n+1;
          if(summary===undefined){
            let next=from;while(next<end&&blank(lines[next]))next++;
            const found=next<end&&lines[next].match(SUMMARY);
            if(found){summary=found[1];from=next+1;}
          }
          block({t:'details',summary,kids:blocks(lines.slice(from,end),depth+1,doc_)});n=end;continue;
        }
        if(BULLET.test(line)){const list=listAt(lines,n,depth,doc_);block(list);n=list.end-1;continue;}
        const note=line.match(NOTE);
        if(note&&!doc_.notes.has(note[1])){
          const entry={};doc_.notes.set(note[1],entry);
          const content=[note[2]];
          const end=continuation(lines,n+1,1,4,content);
          entry.kids=blocks(content,depth+1,doc_);
          paragraph=null;n=end-1;continue;
        }
      }
      const table=tableAt(lines,n,doc_);
      if(table){block(table);n=table.end-1;continue;}
      const reference=line.match(REFERENCE);
      if(reference){
        const key=refKey(reference[1]),url=reference[2].replace(/^<(.*)>$/s,'$1');
        if(!doc_.refs.has(key)&&safeDestination(url)){
          const ref={url,title:reference[3]??reference[4]??reference[5]};
          doc_.refs.set(key,ref);
          // Shown as its own line unless something links to it.
          block({t:'ref',ref,text:line.trim()});continue;
        }
      }
      const content=line.replace(/^[ \t]+/,'');
      if(paragraph)paragraph.lines.push(content);
      else {paragraph={t:'p',lines:[content]};nodes.push(paragraph);}
    }
    return nodes;
  }
  // Reads the inline text of every block, in the order it appears.
  function readInline(nodes,doc_) {
    const read=text=>parseInline(text,doc_,' ');
    for(const node of nodes){
      if(node.t==='p')node.spans=read(node.lines.join('\n'));
      else if(node.t==='h')node.spans=read(node.text);
      else if(node.t==='table'){node.headSpans=node.head.map(read);node.rowSpans=node.rows.map(row=>row.map(read));}
      else if(node.t==='list')for(const item of node.items)readInline(item.kids,doc_);
      else if(node.t==='details'){if(node.summary!==undefined)node.spans=read(node.summary.trim());readInline(node.kids,doc_);}
      else if(node.kids)readInline(node.kids,doc_);
    }
  }
  function tableNode({headSpans,rowSpans,align},doc,localPaths) {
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
        emit(cell,value,doc,localPaths,false);tr.append(cell);
      });
      parent.append(tr);
    };
    const thead=doc.createElement('thead');row(thead,'th',headSpans);table.append(thead);
    if(rowSpans.length){
      const tbody=doc.createElement('tbody');
      table.append(doc.createTextNode('\n'),tbody);
      rowSpans.forEach((values,n)=>{if(n)tbody.append(doc.createTextNode('\n'));row(tbody,'td',values);});
    }
    wrap.append(table);
    return wrap;
  }
  const hidden=node=>node.t==='ref'&&node.ref.used;
  // Appends blocks, with a newline between each so their text stays apart.
  // `count` is how many children the parent already has.
  function render(parent,nodes,doc,localPaths,item,count=0) {
    const loose=item&&nodes.filter(node=>node.t==='p').length>1;
    for(const node of nodes){
      if(hidden(node))continue;
      if(count++)parent.append(doc.createTextNode('\n'));
      if(node.t==='p'&&item&&!loose)emit(parent,node.spans,doc,localPaths,false);
      else parent.append(blockNode(node,doc,localPaths));
    }
    return count;
  }
  function blockNode(node,doc,localPaths) {
    if(node.t==='pre'){
      const pre=doc.createElement('pre'),code=doc.createElement('code');
      code.textContent=node.s;pre.append(code);return pre;
    }
    if(node.t==='hr')return doc.createElement('hr');
    if(node.t==='table')return tableNode(node,doc,localPaths);
    if(node.t==='p'||node.t==='h'){
      const element=doc.createElement(node.t==='p'?'p':'h'+node.level);
      emit(element,node.spans,doc,localPaths,false);return element;
    }
    if(node.t==='ref'){
      const element=doc.createElement('p'),url=node.ref.url,at=node.text.indexOf(url,node.text.indexOf(']:'));
      element.append(doc.createTextNode(node.text.slice(0,at)));
      appendLink(element,url,url,doc);
      element.append(doc.createTextNode(node.text.slice(at+url.length)));
      return element;
    }
    if(node.t==='quote'){
      const element=doc.createElement(node.alert?'div':'blockquote');
      if(node.alert){
        element.className='md-alert md-alert-'+node.alert;
        // The title comes from the stylesheet, so it is not part of the text.
        element.setAttribute('role','note');
        element.setAttribute('aria-label',node.alert[0].toUpperCase()+node.alert.slice(1));
      }
      render(element,node.kids,doc,localPaths);return element;
    }
    if(node.t==='details'){
      const element=doc.createElement('details');
      let count=0;
      if(node.spans){
        const summary=doc.createElement('summary');emit(summary,node.spans,doc,localPaths,false);
        element.append(summary);count=1;
      }
      render(element,node.kids,doc,localPaths,false,count);
      return element;
    }
    const list=doc.createElement(node.tag);
    if(node.tag==='ol'&&node.start!==1)list.setAttribute('start',String(node.start));
    node.items.forEach((entry,n)=>{
      if(n)list.append(doc.createTextNode('\n'));
      const li=doc.createElement('li');
      if(entry.done!==undefined){
        const box=doc.createElement('span');
        li.className='md-task';box.className=entry.done?'md-checkbox checked':'md-checkbox';
        box.setAttribute('role','img');box.setAttribute('aria-label',entry.done?'Done':'Not done');
        li.append(box);
      }
      render(li,entry.kids,doc,localPaths,true);list.append(li);
    });
    return list;
  }
  function markup(text,doc,localPaths,options={}) {
    const root=doc.createElement('div');
    root.className='md';
    let lines=String(text||'').replace(/\r\n?/g,'\n').split('\n');
    const doc_={...emptyDocument(),cells:MAX_PADDED_CELLS};
    const nodes=[];
    // A file's front matter is data, not a heading.
    const front=options.frontMatter&&lines[0]==='---'?lines.indexOf('---',1):-1;
    if(front>0){nodes.push({t:'pre',s:lines.slice(1,front).join('\n')});lines=lines.slice(front+1);}
    nodes.push(...blocks(lines,0,doc_));
    readInline(nodes,doc_);
    // Footnotes go last: the referenced ones by number, then any others.
    for(let n=0;n<doc_.queue.length;n++)readInline(doc_.queue[n].kids,doc_);
    for(const note of doc_.notes.values()){
      if(note.number)continue;
      note.number=++doc_.counter.n;doc_.queue.push(note);
      for(let n=doc_.queue.length-1;n<doc_.queue.length;n++)readInline(doc_.queue[n].kids,doc_);
    }
    const count=render(root,nodes,doc,localPaths);
    if(doc_.queue.length){
      const section=doc.createElement('section'),list=doc.createElement('ol');
      section.className='md-footnotes';section.setAttribute('aria-label','Footnotes');
      doc_.queue.forEach((note,n)=>{
        if(n)list.append(doc.createTextNode('\n'));
        const li=doc.createElement('li');li.setAttribute('value',String(note.number));
        render(li,note.kids,doc,localPaths,true);list.append(li);
      });
      section.append(list);
      if(count)root.append(doc.createTextNode('\n'));
      root.append(section);
    }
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
