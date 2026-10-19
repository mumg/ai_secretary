import test from "node:test";
import assert from "node:assert/strict";
import { projectCatalog } from "./catalog.mjs";
import { JiraProvider, syncAssignments } from "./plugin.mjs";

test("Jira project catalog paginates and rejects repeated pages", async () => {
  const paths = [];
  const provider = {
    api: "3",
    request: async (path) => {
      paths.push(path);
      return {
        status: "available",
        data:
          paths.length === 1
            ? { values: [{ key: "TEAM", name: "Synthetic team" }], total: 2 }
            : {
                values: [{ key: "OTHER", name: "Synthetic other" }],
                total: 2,
                isLast: true,
              },
      };
    },
  };
  assert.deepEqual(
    (await projectCatalog(provider)).items.map((item) => item.id),
    ["TEAM", "OTHER"],
  );
  assert.match(paths[1], /startAt=1/);
  provider.request = async () => ({
    status: "available",
    data: { values: [{ key: "TEAM", name: "Synthetic team" }], isLast: false },
  });
  await assert.rejects(projectCatalog(provider), /повторила/);
});
test("Jira Data Center catalog falls back to the project list", async () => {
  const provider = {
    api: "2",
    request: async (path) =>
      path.includes("/search")
        ? { status: "not_found" }
        : {
            status: "available",
            data: [{ key: "TEAM", name: "Synthetic team" }],
          },
  };
  assert.equal((await projectCatalog(provider)).items[0].id, "TEAM");
});
test("Jira assignment sync limits queries and imported issues to selected projects", async () => {
  const sent = [],
    queries = [];
  const issue = (id, key) => ({
    id,
    key,
    fields: {
      summary: "Synthetic assignment",
      updated: "2026-01-01T00:00:00Z",
      status: { id: "10" },
      assignee: { key: "synthetic-user" },
    },
  });
  const provider = new JiraProvider(
    {
      base_url: "https://jira.example.test",
      api_token: "synthetic-token",
      allowed_statuses: '["Open"]',
      project_mappings: '{"TEAM":"root"}',
    },
    async (url) => {
      const path = String(url);
      let data;
      if (path.endsWith("/status")) data = [{ id: "10", name: "Open" }];
      else if (path.endsWith("/myself")) data = { key: "synthetic-user" };
      else {
        queries.push(new URL(url).searchParams.get("jql"));
        data = {
          issues: [issue("42", "TEAM-42"), issue("43", "OTHER-43")],
          total: 2,
        };
      }
      return new Response(JSON.stringify(data));
    },
  );
  await syncAssignments(provider, async (body) => {
    sent.push(body);
    return {};
  });
  assert.match(queries[0], /project in \("TEAM"\)/);
  assert.deepEqual(
    sent.flatMap((body) => body.tasks || []).map((task) => task.external_id),
    ["jira:42"],
  );
  assert.equal(sent.at(-1).close_missing, true);
});
