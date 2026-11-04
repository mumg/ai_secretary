(function(root){
 'use strict';
 function create({host,scroller,api,isVisible,onViewed}){
  let session=null,frame=null,destroyed=false;
  const pending=new Set(),read=new Map();
  async function acknowledge(id,revision,current){
   const key=id+':'+revision;
   if(pending.has(key)||(read.get(id)||0)>=revision)return;
   pending.add(key);
   try{
    const result=await api(`/chat/requests/${encodeURIComponent(id)}/viewed`,{method:'PUT',body:JSON.stringify({result_revision:revision})});
    read.set(id,Math.max(read.get(id)||0,Number(result.request?.read_revision)||0));
    if(!destroyed)onViewed(result,current);
   }catch{/* Leave unread; retry on the next refresh or scroll. */}
   finally{pending.delete(key);}
  }
  function check(){
   frame=null;
   if(destroyed||!session||document.hidden||!isVisible())return;
   const box=scroller.getBoundingClientRect();
   if(box.height<=0||box.width<=0)return;
   const top=Math.max(0,box.top),bottom=Math.min(root.innerHeight,box.bottom),
    left=Math.max(0,box.left),right=Math.min(root.innerWidth,box.right);
   if(top>=bottom||left>=right)return;
   for(const turn of host.querySelectorAll('[data-result-revision]')){
    const revision=Number(turn.dataset.resultRevision),seen=Number(turn.dataset.readRevision)||0;
    if(revision<=seen)continue;
    const answer=turn.querySelector('.answer'),rect=answer?.getBoundingClientRect();
    if(rect&&rect.height>0&&rect.width>0&&rect.bottom>top&&rect.top<bottom&&rect.right>left&&rect.left<right)
     void acknowledge(turn.dataset.requestId,revision,session);
   }
  }
  function refresh(value=session){session=value;if(frame===null&&!destroyed)frame=root.requestAnimationFrame(check);}
  const changed=()=>refresh();
  scroller.addEventListener('scroll',changed,{passive:true});
  root.addEventListener('resize',changed);root.addEventListener('focus',changed);
  document.addEventListener('visibilitychange',changed);
  document.addEventListener('close',changed,true);
  return {refresh,destroy(){destroyed=true;if(frame!==null)root.cancelAnimationFrame(frame);scroller.removeEventListener('scroll',changed);root.removeEventListener('resize',changed);root.removeEventListener('focus',changed);document.removeEventListener('visibilitychange',changed);document.removeEventListener('close',changed,true);}};
 }
 root.SecretaryChatUnread={create};
})(typeof window!=='undefined'?window:globalThis);
