import { JiraProvider } from "./plugin.mjs";
import { fileURLToPath } from "node:url";
import { resolve } from "node:path";
export async function projectCatalog(provider) {
  const items = [],
    seen = new Set();
  let start = 0;
  for (;;) {
    const reply = await provider.request(
      `/rest/api/${provider.api}/project/search?startAt=${start}&maxResults=100`,
    );
    if (reply.status === "not_found" && start === 0) {
      const all = await provider.request(`/rest/api/${provider.api}/project`);
      if (all.status !== "available" || !Array.isArray(all.data))
        throw Error("Не удалось загрузить проекты Jira");
      for (const project of all.data)
        if (project.key && !seen.has(project.key)) {
          seen.add(project.key);
          items.push({
            id: project.key,
            name: `${project.name} (${project.key})`,
          });
        }
      break;
    }
    if (reply.status !== "available" || !Array.isArray(reply.data?.values))
      throw Error("Не удалось загрузить проекты Jira");
    for (const project of reply.data.values) {
      if (!project.key || seen.has(project.key))
        throw Error("Jira повторила страницу проектов");
      seen.add(project.key);
      items.push({ id: project.key, name: `${project.name} (${project.key})` });
    }
    if (
      reply.data.isLast ||
      !reply.data.values.length ||
      (Number.isFinite(reply.data.total) &&
        start + reply.data.values.length >= reply.data.total)
    )
      break;
    start += reply.data.values.length;
  }
  return { items };
}
if (
  process.argv[1] &&
  fileURLToPath(import.meta.url) === resolve(process.argv[1])
) {
  try {
    let raw = "";
    for await (const chunk of process.stdin) {
      raw += chunk;
      if (raw.length > 1 << 20) throw Error("Request too large");
    }
    const input = JSON.parse(raw);
    process.stdout.write(
      JSON.stringify(
        await projectCatalog(new JiraProvider(input.settings || {})),
      ),
    );
  } catch (error) {
    process.stdout.write(
      JSON.stringify({ error: String(error.message || error) }),
    );
  }
}
