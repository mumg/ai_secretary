# AI Secretary User Guide

AI Secretary collects work messages and meeting events, identifies your tasks and assignments to other people, prepares meeting context, and keeps decisions traceable to their sources. Data is stored on your personal server. Available features depend on the connected sources, installation mode, and server version.

## Getting started

1. Open **Settings → Connections** and connect work mail or another source. Exchange uses EWS, ordinary mail uses IMAP, MTS Link supplies meetings and transcripts, and the external task API is a separate source.
2. Under **User and calendar**, enter the names by which you are addressed, your managers and direct reports, and your time zone. These details help distinguish your tasks from assignments to others.
3. Under **Analysis configuration**, select Ollama, an OpenAI-compatible API, or bundled llama.cpp. Save and verify the connection. Automatic analysis cannot finish without a working model.
4. Watch the initial import on **Status**. Source history supplies context; the time range in which imported events may create tasks and assignments is set separately for each source.

If installation includes `secretary-config.json` with setup steps, a wizard opens automatically. Save and verify each requested source, user setting, and model. Background workers start after the wizard is finished. The wizard stays hidden once all required sources are configured.

## Main screen and search

The left pane has **Tasks**, **Assignments**, **Meetings**, **Results**, **Threads**, and **Status**. Select a record to read its details on the right. Search works within the current section and accepts partial names and words from the middle of a phrase. The list and detail pane scroll independently. **Load more** fetches another page.

New tasks and assignments remain highlighted until acknowledged. Opening one acknowledges it; a double tap or double click can acknowledge a new item without opening its details. This state synchronizes across connected devices. On Android, a configured local copy remains readable when the server is offline.

## Tasks

**Today's plan** contains active tasks ordered by relevance; you can switch sorting to priority and due date. **Archive** contains completed and cancelled tasks. In a task, review its description, priority, due date, source message, assignment evidence, and ranking reasons before confirming an AI suggestion.

Actions include **Confirm**, **Complete**, **Cancel**, **Remind**, and **Edit task**. The editor fills the reading pane and changes title, description, priority, and due date. Scheduled reminders can be removed before delivery. **New task** creates a task manually; closing the form keeps the entered draft. Mobile apps can turn a dictated note into a task: speech is recognized on the device and the model formats the task.

In **Chat with AI**, ask for queue status, find and prioritize a processing job, or pause and resume background work. To clear a queue, specify message analysis, task checks, conversation summaries, or meeting context. The preview lists waiting jobs; clearing retains original materials and completed results and skips new or active work. Cancelled jobs can be explicitly returned to processing. Prioritizing a job does not mean its analysis has finished.

After the initial source import, conversations with the most recent messages are processed first. Within each conversation, original messages precede replies. A new reply raises its conversation’s priority but waits for its unfinished prefix; completed results remain available as context. An interrupted initial import resumes before analysis starts.

## Assignments

An assignment has an assignee, expected outcome, evidence, and a history of changes. Filter by assignee, status, or due date. You can mark it in progress, send it for review, accept completion, or cancel it. Terminal assignments move to **Archive**. When an assignee delegates work in a later message, the system may update the assignee; inspect the source and change history if the assignment looks wrong.

## Meetings and preparation

**Meetings** shows calendar time, organizer, attendees, location, and joining link. For an upcoming event, **Create context** collects related messages, tasks, and earlier meeting results. Calendar changes can make that context stale, in which case you can refresh it. The original invitation is available from the meeting detail.

MTS Link transcripts and emailed follow-ups are matched to calendar events using meeting links and IDs, time, title, and other evidence. The calendar event's title and time take precedence over transcript metadata. If automatic matching fails, open the result and choose **Link to calendar meeting**. Search accepts part of a title; confirm the selected meeting by date and participants.

## Meeting results and outgoing mail

**Results** shows summaries, decisions, agreements, participants, and the complete original. The model analyzes the full transcript when preparing a transcript summary. Edit a result in the reading pane; the last edit date is recorded. **Save and send** saves your changes and queues a message. A participant who was not the organizer may also send the result manually.

Under **User and calendar → Meeting results**, set **Summary automation for meetings I organize** to **No**, **Send automatically**, or **Save to Drafts**. It applies to eligible new results of meetings you organize. A manual **Send summary** action sends mail regardless of the automation setting. The shared mail signature may include an image. Sent messages appear in Sent and do not enter analysis again as new assignments. Delivery status distinguishes queued mail, drafts, sent mail, and failures.

## Threads and archive chat

**Threads** groups related messages. Each thread shows its current overview, individual topics, decisions, open questions, next steps, and a history of changes. Messages appear newest first and can be opened in full. The overview is updated for new messages and when a changed analysis algorithm explicitly triggers reanalysis.

The **Chat with AI** tab in the sidebar opens chat across the workspace. Answers may cite messages or meeting results. Select a citation to inspect its source, then use **Back** to return to chat. Switching sections preserves your conversation and unsent text. Enter sends a question; Shift+Enter inserts a line break. Verify consequential answers against their cited sources: a model answer is not proof that another person acted.

Full messages retain line breaks and indentation. The model can read long sources in parts; retrying a task uses its saved goal and the currently available tools.

Long conversations automatically retain a compact checkpoint of older facts, constraints and decisions with references to their messages. Recent turns and corrections remain separate. Checkpoints survive restart, and original messages remain fully accessible; no manual memory command is needed.

**New chat** starts an independent conversation in the selected space. Select a conversation above the messages and ask follow-up questions: the server retains and uses only that chat’s history. **Delete chat** removes its questions, answers and pending jobs. Existing history is preserved in conversations for the corresponding space scopes. Conversations survive app restarts.

## Status and notifications

**Status** reports the state of sources, model, workers, and processing queues: pending, processing, completed, and excluded events. Each source, including plugins, shows its own imported-record and task counts; plugins can also report their latest poll counters. Receiving no new data is not a warning. The **LLM semaphore** shows occupied slots and capacity; set the concurrent-request limit from 1 to 16 under **Settings → Model**. The connection indicator shows server reachability. A busy model is not necessarily broken. For a failed source, check its credentials, VPN or proxy, and run its connection check in Settings.

Under **Settings → Notifications**, choose immediate delivery, 15-minute digests, or important events only. Quiet hours delay notifications; daily digests and overdue reminders have separate controls. History imported when a source is first connected does not produce a flood of notifications. Mobile notifications also require Android or iOS permission.

## Connections and spaces

**Connect** opens one type picker for mail, meetings, local folders, and plugin sources. For Confluence, one wizard configures the address, sign-in, Confluence pages/spaces, and application spaces. The same connection supports indexing, linked resources, and publishing; no separate data provider is needed.

Under **Settings → Connections**, add, verify, pause, edit, or remove a source. Mail sources need a server address, credentials, and secure-connection settings. MTS Link supports SSO; manually entered access tokens have a limited lifetime. **Task and assignment creation depth**, measured in days, prevents older imported events from generating new assignments while keeping them available as context.

You can configure meeting-link extraction rules and test a URL in the source form. **Spaces** group sources. Removing a source removes its active component status; previously imported archive records may remain according to installation settings.

On the **Plugins** tab, upload or remove a package. On the **Sources** tab, select **Connect source** and choose a type provided by the package. Each connection gets its own card for credentials, sign-in and activation. One package can serve multiple independently configured sources. Removing a package removes all its sources and saved credentials from settings. Imported-data retention depends on the plugin: GitLab removes its cards and analysis history with the source.

For GitLab, create a source, enter the HTTPS URL and a PAT with `read_api` access, then select projects, groups, or both from the catalogs. A group includes projects in its subgroups; overlaps are processed once. Source details show names instead of IDs. Set the initial history depth in days and polling interval in seconds. The plugin creates one card per directly assigned issue or merge request, analyzes it with the configured LLM, and displays the result in the card. **Repeat analysis** checks for new issue comments or MR commits. Removing a project or group deletes cards and analysis history that are no longer in the selected scope.

The **Microsoft Office** plugin is installed as a separate package and adds DOCX, XLSX and PPTX reading and creation tools to AI Chat. After configuring the source, open **Files and folders**, grant space folders and select the default save location. You can also upload documents and PNG/JPEG assets, download results and delete files there. Temporary files remain until you delete them; changing the default folder does not move existing files. Excel formulas are saved without recalculation. Plugins start when work is queued or synchronization is due and stop after completing work; their tool catalog remains available while idle.

## Attachments and SSO sign-in

The local document parser extracts text from PDF, DOCX, and XLSX attachments. Their contents can contribute to search, context, and message analysis while the original file remains associated with its message. A protected, image-only, or unsupported attachment may yield no text, so inspect the source message when the model appears to have missed information from it.

For MTS Link, install the plugin without account settings, then configure each source in its own wizard. Enter your work email, select the organization and complete SSO in the Windows, macOS, or Linux desktop app. The plugin exchanges the intercepted code for tokens; repeat sign-in from the source wizard if needed. A regular browser cannot complete this SSO flow.

## Identity, calendar, and signature

Enter every form of your name plus your managers and direct reports with their email addresses. The system uses this for task ownership, assignment detection, and report anonymization. The time zone controls display and workday planning. Workday hours, daily plan time, and additional working or nonworking dates affect scheduling; they do not rewrite source timestamps.

Edit the shared outgoing signature under Mail. You can paste text from Outlook and paste an image into the editor. If Outlook provides only an image reference, copy the image itself separately. The signature is used in outgoing mail created by the application.

## Models by request type

The connection editor opens from Add model or Edit on a model card. There is no separate default-model form; initial setup uses this same editor. Confidence thresholds remain in general analysis settings.

Under **Analysis configuration → Analysis models**, add a connection for each model. Models on the same Ollama server may share a URL. Enter the API address and optional key, load the model list and select a model, then save and test the connection. A model card can also select the default model.

Under **Models by request type**, use the model dropdown in each built-in or plugin request-type table row. Select one connection or **Default model**; the assignment saves immediately with a status in the same row. Different request types may use different LLMs. Errors stay with the selected model without switching to another LLM. Upgrading keeps the first model of each old cascade and preserves all connections.

Temperature, timeout and concurrency belong to the model connection. The model server owns the context window; original materials remain available and can be read in parts. Under **Local models**, download a model and connect it for request-type assignments or use it as the default. Analysis does not automatically download weights.

Manual personal prompt corrections and individual support recommendations are removed. Old individual rules are disabled with their history preserved. Reports may still offer temporary systemic support fixes linked to an `issue_id`; installing the corresponding release fix retires them. Owner instructions, work role and accepted memory remain available. Stop phrases and excluded addresses still control which messages enter analysis.


## Phones, offline copy, and remote access

Under **Remote connection**, use direct HTTPS access or the gateway. The server displays a QR code containing the connection key; Android and iOS pair by scanning it with the **camera**. Address entry and scanning a saved image are unavailable. Treat the QR code like a password. Phone settings also offer connection changes, notification state, and manager/direct-report lists.

Android keeps a local read-only copy of tasks, assignments, meetings, results, and threads. Choose 7, 30, 90, or 180 days on the phone. Synchronization progress appears beside the connection indicator after connectivity returns. Actions requiring the server must wait for connectivity. If a mobile version is too old for a new API, the app requests an update while retaining functions supported by the older contract.

Under **Proxy**, configure gateway access for restricted networks. Automatic route selection, no authentication, Basic, and corporate NTLM are supported. Proxy settings affect gateway and support-report connectivity as the machine moves between networks.

## Support reports and analysis feedback

On the web, open a task, assignment, source message, or meeting result and choose **Report an analysis error**. The server prepares a draft in the background. Return to **Reports** to compare the original, the system output, and the anonymized copy. Edit any remaining names, addresses, organizations, system names, or signatures. Describe the actual incorrect behavior and expected behavior, then confirm submission. A submitted report has an ID and a trackable status.

**Technical support** creates a report for an application problem without LLM analysis. You supply the problem and expected behavior; these fields are sent without anonymization, as the UI explicitly warns. Drafts can be cancelled and reports deleted. Replies and proposed corrections appear on the Reports page. Reports are managed in the web app.

## Security, updates, and troubleshooting

Server and phone access depends on the installation's security settings and the issued connection key. Never share QR codes or model secrets. Review anonymized report fields before submission. Disconnecting a phone removes its key and local data.

The installed version appears at the bottom of the app and settings pages. Update Android through its store and iOS through TestFlight or the App Store. Use your organization's installer or update procedure for desktop and server releases. When something fails, check **Status**, then the source and model connections. For a wrong AI result, use **Report an analysis error** with its source rather than sharing screenshots containing personal data.

## Memory and knowledge base

In the web interface, Memory is next to Conversations. Select personal memory or a space, then search and filter entries by type and status. Generated summaries initially need review. Open an entry, inspect its evidence and save it as active when appropriate. You can add, edit or forget entries without deleting their original messages.

Automatic email analysis, task extraction and assignment analysis use active common memory and memory from the source's assigned spaces, including nested spaces. Unconfirmed, expired and stale entries are excluded. An earlier decision provides context for the email; it does not create a new task or assignment by itself.

In Settings → Spaces, create roots and nested spaces of any depth. Each space occupies one indented row. Use + to add a child, 💾 to save its name and − to delete it; the top + creates a root. Drag a space by its handle onto another space, or activate the handle to open the move dialog. The Top level option and drop zone move a branch to the root. Descendants, sources and memory stay attached; save pending edits before moving. Search and memory include all descendants of the selected space. Full paths distinguish duplicate names in separate branches. Move children before deleting their parent; linked folders and memory must also be handled explicitly first.

Select the common space, a space with its descendants or All spaces in chat. The explicit command “Запомни: …” saves an entry in the selected scope; “Запомни для всех пространств: …” saves personal memory for all spaces. Switching spaces does not include the other space's chat history.

You can ask the chat to save a rule for later, retrieve saved information or delete a specific memory entry. For example: “Find the pilot rule and delete only that entry.” Include the relevant code or phrase when asking about a specific fact in a large entry.

In Settings → Connections, choose Connect and select Local folders and select one or more directories on the server. Each selected folder becomes a separate source, including its nested files. Choose a space and exclusion patterns or leave the common space. Disconnecting deletes its index, not its files. Synchronization is periodic and its status is shown on the folder card. A folder on another computer must first be made accessible to the server. macOS, Windows and Docker/Linux provide semantic search automatically using the bundled model. Chat reports when only keyword search is available during a model outage.

EmbeddingGemma 2 and its engine are bundled with the macOS and Windows apps and the Linux Docker stack. They work without internet access or a separate installation. Android and iOS use the connected server’s model. PostgreSQL includes pgvector and activates it automatically; standard PostgreSQL vector search remains available without the extension. Settings → Knowledge base → Built-in embeddings shows model status and revision and offers update checks and downloads. A failed update retains the working model; a successful update rebuilds the search index automatically. Internet requests only check and download the model; documents remain local. The engine updates with the application.

In Settings → Knowledge base → Embedding source, select bundled EmbeddingGemma 2 or an external compatible API. For an external API, enter the full `/v1/embeddings` endpoint, model name, revision, and an optional separate key. The API must return 768 dimensions and support Gemma search prefixes. Save, then select Check connection. Documents and search queries are sent to the selected external service; bundled Gemma is unloaded and stays unloaded after restart. With the bundled source, the model loads into memory on the first request. Changing source or revision automatically rebuilds the index without mixing model vectors. When weights change behind the same endpoint, update the revision. Analysis and chat models are configured independently.

Model settings support Ollama, bundled llama.cpp, OpenAI, LM Studio and compatible APIs. Select a model from the server list. In LM Studio, start the server in Developer and enter its address, for example `http://localhost:1234/v1`. The address must be reachable from the AI Secretary server, not only the browser; in Docker, localhost refers to the container. API keys are optional for LM Studio and compatible APIs unless the server requires authentication. Enter a new key when changing the connection. Analysis requires structured JSON support; verify the connection after saving.
