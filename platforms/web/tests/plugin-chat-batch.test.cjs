const {test}=require('node:test');
const assert=require('node:assert/strict');
const {pathToFileURL}=require('node:url');
const path=require('node:path');
test('shared plugin SDK submits a chat batch with source message IDs and explicit senders',async()=>{
 const {PluginClient}=await import(pathToFileURL(path.resolve(__dirname,'../../../plugin-sdk/index.mjs')));
 const packets=[];const client=new PluginClient({transport:async packet=>{packets.push(packet);return {source_id:'synthetic-provider',created:packet.messages.length,updated:0,unchanged:0}}});
 const message={external_id:'message-1',body:'Synthetic message',occurred_at:'2026-10-20T10:00:00Z',sender:{name:'Synthetic sender',external_id:'source-peer',login:'synthetic.peer'}};
 await client.sendChatBatch('conversation-1',[message]);
 assert.equal(packets[0].messages[0].thread_external_id,'conversation-1');
 assert.deepEqual(packets[0].messages[0].sender,message.sender);
 await assert.rejects(()=>client.sendChatBatch('conversation-1',[{...message,thread_external_id:'other-chat'}]),/another conversation/);
 await assert.rejects(()=>client.sendChatBatch('conversation-1',[{...message,sender:{token:'unsupported'}}]),/sender/);
 assert.equal(packets.length,1);
});
