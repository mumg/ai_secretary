// Source-side transport only: prompts and LM calls belong to the workflow package.
export async function workflowData(api, project, revision, request) {
 const args=request.arguments||{};
 const path=String(args.path||'');
 if(path.startsWith('/') || path.includes('\\') || path.split('/').includes('..')) throw new Error('Invalid repository path');
 const page=Number(args.page||1);
 if(!Number.isInteger(page)||page<1||page>100) throw new Error('Invalid page');
 try {
  let content,complete=true,nextPage=null;
  if(request.operation==='read_file') {
   content=await api.rawFile(project,path,revision);
   if(typeof content!=='string') return {status:'too_large',complete:false,revision};
   complete=content.length<=64000;content=content.slice(0,64000);
  } else if(request.operation==='list_tree') {
   const reply=await api.get(`/projects/${project}/repository/tree`,{ref:revision,path,per_page:100,page});
   content=reply.data;complete=!reply.next;nextPage=reply.next?Number(reply.next):null;
  } else if(request.operation==='search_text') {
   const reply=await api.get(`/projects/${project}/search`,{scope:'blobs',search:String(args.query||'').slice(0,200),ref:revision,per_page:20,page});
   content=reply.data;complete=!reply.next;nextPage=reply.next?Number(reply.next):null;
  } else throw new Error('Unsupported data operation');
  if(JSON.stringify(content).length>180000) return {status:'too_large',complete:false,revision};
  return {status:'available',content,complete,revision,repository:String(project),next_page:nextPage};
 } catch(error) {
  return {status:error.status===403?'forbidden':error.status===404?'not_found':'unavailable',complete:false,revision};
 }
}

export async function requestReview(client,api,{externalId,project,mr,material,previous,manual},pause=ms=>new Promise(r=>setTimeout(r,ms))) {
 const run=await client.workflowSubmit({workflow_id:'mr_review_workflow',optional:true,external_id:externalId,revision:mr.sha,manual_requested_at:manual,
  input:{title:mr.title,content:material.content,complete:material.unchecked.length===0,previous_review:previous||'',repository:String(project),revision:mr.sha}});
 if(run.state==='SKIPPED') return null;
 for(let attempt=0;attempt<900;attempt++) {
  const status=await client.workflowPoll({run_id:run.id});
  if(status.state==='SKIPPED') return null;
  if(status.state==='COMPLETED') {
   // Never publish an old review after the source revision changed during processing.
   const {data:current}=await api.get(`/projects/${project}/merge_requests/${mr.iid}`);
   if(current.sha!==mr.sha) throw new Error('MR changed during review; a new snapshot is required');
   return status.result.summary;
  }
  if(['FAILED','STALE'].includes(status.state)) throw new Error(status.error||'Review is stale');
  for(const request of status.requests||[]) {
   const result=await workflowData(api,project,mr.sha,request);
   await client.workflowDataComplete({id:request.id,result});
  }
  await pause(1000);
 }
 throw new Error('Workflow is still pending; synchronization will resume it');
}
