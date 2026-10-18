// Local-only screenshots: fictional, language-specific archive content.
const { fixtures } = require('./tests/fixtures.cjs');

const copy = {
  en: {
    people: ['Anna Belova', 'Max', 'Max Orlov'],
    source: ['Pilot service approval', 'Work email', 'Anna Belova <anna@example.test>', 'Max, please confirm the services for the pilot by 18:00. The first phase includes the catalog and stock balances. Order statuses follow in phase two.'],
    tasks: [
      ['Approve services for the pilot', 'Confirm **catalog and stock balances** for phase one.\n\n- Agree on exchange constraints.\n- Name the service owners.\n- Share the decision with the launch team.', 'Anna clarified the recipient address: maxim@example.test. The task is for the integration lead.', ['Due today', 'High priority in the source email', 'Needed for the pilot launch']],
      ['Estimate integration timeline', 'Clarify dependencies and prepare a preliminary estimate.', 'Several participants share the name Max. The assignee needs confirmation.', ['Awaiting confirmation']],
      ['Update the pilot launch plan', 'Add the agreed stages and owners.', '', []],
    ],
    meetings: ['Orion project sync', 'Integration architecture review', 'Next phase planning'],
    summary: '## Discussion points\nAt the previous meeting we agreed on the **pilot scope**. Today we need to confirm the services and exchange constraints. [E2]\n\n### Current agreements\n- Phase one includes the catalog and stock balances. [E1]\n- Timeline estimates follow after the service list is approved. [E2]\n\n### Open questions\n1. Who confirms the adjacent system is ready?\n2. What constraints could affect launch?',
    chat: ['What remains to agree before the Orion pilot launch?', '## Two open questions\n1. **Service scope.** Max must confirm the list today by 18:00. [E1]\n2. **Integration constraints.** The team is waiting for details before estimating the timeline. [E2]\n\nThe latest email does not yet confirm approval.'],
    status: ['Email synchronized', 'No new records', 'Preparing an archive answer', 'Processing events', 'Waiting in queue'],
  },
  zh: {
    people: ['安娜·别洛娃', '马克西姆', '马克西姆·奥尔洛夫'],
    source: ['试点服务确认', '工作邮箱', '安娜·别洛娃 <anna@example.test>', '马克西姆，请在 18:00 前确认试点服务。第一阶段包括目录和库存，订单状态放在第二阶段。'],
    tasks: [
      ['确认试点服务范围', '确认第一阶段的**目录和库存**。\n\n- 商定数据交换限制。\n- 指定服务负责人。\n- 将决定告知发布团队。', '安娜确认了收件地址 maxim@example.test。此任务由集成负责人处理。', ['今天到期', '原始邮件优先级高', '试点发布需要此结果']],
      ['评估集成时间', '确认依赖关系并准备初步估算。', '多位参与者都叫马克西姆，需要确认任务负责人。', ['等待确认']],
      ['更新试点发布计划', '补充商定的阶段和负责人。', '', []],
    ],
    meetings: ['“猎户座”项目同步会', '集成架构评审', '下一阶段规划'],
    summary: '## 讨论要点\n上次会议已商定**试点范围**。今天需要确认服务清单和数据交换限制。[E2]\n\n### 已有共识\n- 第一阶段包括目录和库存。[E1]\n- 确定服务清单后再评估时间。[E2]\n\n### 待解决问题\n1. 谁确认相关系统已准备就绪？\n2. 哪些限制可能影响发布？',
    chat: ['“猎户座”试点发布前还有什么待确认？', '## 两个待解决问题\n1. **服务范围。** 马克西姆需在今天 18:00 前确认清单。[E1]\n2. **集成限制。** 团队在评估时间前等待更多信息。[E2]\n\n最新邮件尚未确认最终批准。'],
    status: ['邮箱已同步', '没有新记录', '正在生成档案回答', '处理事件', '正在排队'],
  },
};

function localizeScreenshotFixtures(locale) {
  const data = fixtures();
  const t = copy[locale];
  if (!t) return data;
  const [anna, max, orlov] = t.people;
  data.source.subject = t.source[0];
  data.source.source_label = t.source[1];
  data.source.author = t.source[2];
  data.source.body = t.source[3];
  data.source.participants.forEach((p, i) => { p.name = t.people[i]; });
  data.tasks.forEach((task, i) => {
    [task.title, task.description, task.evidence, task.ranking_reasons] = t.tasks[i];
  });
  data.meetings.forEach((meeting, i) => { meeting.title = t.meetings[i]; meeting.source_label = t.source[1]; });
  data.meetings[0].location = locale === 'en' ? 'MTS Link · project team' : 'MTS Link · 项目团队';
  data.meetings[1].location = locale === 'en' ? 'North meeting room' : '北区会议室';
  data.meetings[2].location = locale === 'en' ? 'Online' : '线上';
  Object.values(data.contexts).forEach(c => { if (c.summary) c.summary = t.summary; });
  data.chat[0].query = t.chat[0];
  data.chat[0].answer = t.chat[1];
  data.refs[0].title = t.source[0];
  data.refs[0].source_label = t.source[1];
  data.refs[0].snippet = locale === 'en' ? 'Confirm the catalog and stock balances for phase one. Order statuses follow in phase two.' : '确认第一阶段的目录和库存。订单状态放在第二阶段。';
  data.refs[1].title = t.meetings[0];
  data.refs[1].snippet = locale === 'en' ? 'The pilot scope and open questions were agreed.' : '已商定试点范围和待解决问题。';
  data.system.components.forEach((c, i) => { if (i < t.status.length) c.message = t.status[i]; });
  data.system.components[0].label = t.source[1];
  data.system.components[3].label = t.status[3];
  data.results[0].title = t.meetings[0];
  data.results[0].owner_name = anna;
  data.threads[0].title = t.source[0];
  data.threads[0].source_label = t.source[1];
  data.threads[0].events[0].subject = t.source[0];
  data.threads[0].events[0].author = t.source[2];
  data.threads[0].events[0].preview = t.source[3];
  return data;
}
module.exports = { localizeScreenshotFixtures };
