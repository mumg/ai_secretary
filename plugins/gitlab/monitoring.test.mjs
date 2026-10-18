import test from 'node:test';
import assert from 'node:assert/strict';
import {GitLabAPI} from './gitlab.mjs';
import {checkConnection} from './catalog.mjs';
import {withSyncHeartbeat, reportSyncResult} from './plugin.mjs';

test('completed synchronization stays healthy when individual MR reviews fail', async () => {
  const reports=[];
  await reportSyncResult({reportStatus:async(...args)=>reports.push(args)},
    {issues:2,mergeRequests:3,analysisFailures:2});
  assert.equal(reports[0][0],'OK');
  assert.deepEqual(reports[0][2].metrics,{assigned_issues:2,assigned_merge_requests:3});
});

test('authorization probe reads only the current user and distinguishes expiry from outages', async () => {
  for (const [httpStatus, expected] of [[200,'authorized'],[401,'auth_required'],[403,'unavailable'],[503,'unavailable']]) {
    const paths=[];
    const api=new GitLabAPI({base_url:'https://gitlab.example.test',api_token:'synthetic-token'}, async url => {
      paths.push(url.pathname);
      return new Response(JSON.stringify({id:1}), {status:httpStatus});
    });
    assert.deepEqual(await checkConnection(api), {status:expected});
    assert.deepEqual(paths,['/api/v4/user']);
  }
});

test('long synchronization keeps BUSY alive and drains heartbeat before final status', async () => {
  const statuses=[];
  let release, heartbeatSeen;
  const blocked=new Promise(r=>release=r), seen=new Promise(r=>heartbeatSeen=r);
  const client={reportStatus:async (state,message,details)=>{
    statuses.push({state,message,details});
    if(statuses.length===3) {heartbeatSeen();await blocked;}
  }};
  const running=withSyncHeartbeat(client, async report=>{
    await report({index:1,total:2,done:0,issues:3,mergeRequests:1});
    await seen;
    return 'done';
  },10);
  await seen;
  let finished=false;running.then(()=>finished=true);
  await new Promise(r=>setImmediate(r));
  assert.equal(finished,false);
  release();assert.equal(await running,'done');
  await client.reportStatus('OK','finished',{});
  const count=statuses.length;
  await new Promise(r=>setTimeout(r,30));
  assert.equal(statuses.length,count);
  assert.equal(statuses.at(-1).state,'OK');
  assert.equal(statuses[2].details.metrics.assigned_merge_requests,1);
});
