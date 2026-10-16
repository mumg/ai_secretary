package net.muratov.assistant.data

import net.muratov.assistant.i18n.tr

import android.content.Context
import android.os.Build
import com.google.firebase.messaging.FirebaseMessaging
import com.google.gson.Gson
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import net.muratov.assistant.security.GatewayIdentity
import net.muratov.assistant.security.GatewayPush
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.tasks.await
import net.muratov.assistant.data.local.TaskDao
import net.muratov.assistant.data.local.TaskEntity
import net.muratov.assistant.data.local.ReplicaDao
import net.muratov.assistant.data.local.ReplicaEntity
import net.muratov.assistant.data.local.PendingViewedDao
import net.muratov.assistant.data.local.PendingViewedEntity
import net.muratov.assistant.data.remote.CreateReminderRequest
import net.muratov.assistant.data.remote.CreateTaskRequest
import net.muratov.assistant.data.remote.CreateTaskFromTextRequest
import net.muratov.assistant.data.remote.ChatHistoryMessageDto
import net.muratov.assistant.data.remote.ChatQueryRequest
import net.muratov.assistant.data.remote.ChatRequestDto
import net.muratov.assistant.data.remote.ChatResponseDto
import net.muratov.assistant.data.remote.ChatStreamEventDto
import net.muratov.assistant.data.remote.ConversationThreadPageDto
import net.muratov.assistant.data.remote.ConversationThreadDetailDto
import net.muratov.assistant.data.remote.DeviceRequest
import net.muratov.assistant.data.remote.EventDto
import net.muratov.assistant.data.remote.DailyPlanDto
import net.muratov.assistant.data.remote.MeetingContextDto
import net.muratov.assistant.data.remote.MeetingPageDto
import net.muratov.assistant.data.remote.MeetingResultPageDto
import net.muratov.assistant.data.remote.MeetingResultDetailDto
import net.muratov.assistant.data.remote.TaskDetailDto
import net.muratov.assistant.data.remote.TaskDto
import net.muratov.assistant.data.remote.UpdateTaskRequest
import net.muratov.assistant.data.remote.SystemStatusDto
import retrofit2.HttpException

class TaskRepository(
    private val context: Context,
    private val dao: TaskDao,
    private val replicaDao: ReplicaDao,
    private val pendingViewedDao: PendingViewedDao,
    private val settings: SettingsStore,
) {
    companion object { const val CLIENT_API_LEVEL = 2 }
    data class ApiCompatibility(val apiLevel: Int = 1, val minClientApiLevel: Int = 1,
        val features: Set<String> = emptySet(), val checked: Boolean = false) {
        val updateRequired: Boolean get() = minClientApiLevel > CLIENT_API_LEVEL
        fun supports(feature: String) = !updateRequired && feature in features
    }
    private fun currentScope() = "${settings.serverUrl}|${settings.certificateAlias.orEmpty()}"
    private var compatibilityScope = currentScope()
    val compatibility = MutableStateFlow(settings.savedApiCapabilities(compatibilityScope)?.let {
        ApiCompatibility(it.first, it.second, it.third, true)
    } ?: ApiCompatibility())
    private val capabilityMutex = Mutex()

    suspend fun checkCompatibility(): ApiCompatibility = capabilityMutex.withLock {
        if (!settings.isConfigured) return@withLock compatibility.value
        val scope = currentScope()
        if (scope != compatibilityScope) {
            compatibilityScope = scope
            compatibility.value = settings.savedApiCapabilities(scope)?.let {
                ApiCompatibility(it.first, it.second, it.third, true)
            } ?: ApiCompatibility()
        }
        try {
            val response = api().capabilities()
            if (response.apiLevel < 1 || response.minClientApiLevel < 1 ||
                response.minClientApiLevel > response.apiLevel) error("Invalid API capabilities")
            compatibility.value = ApiCompatibility(response.apiLevel, response.minClientApiLevel,
                response.features.filterValues { it }.keys, true)
        } catch (e: HttpException) {
            if (e.code() == 404) compatibility.value = ApiCompatibility(checked = true)
            else throw e
        }
        settings.saveApiCapabilities(scope, compatibility.value.apiLevel,
            compatibility.value.minClientApiLevel, compatibility.value.features)
        compatibility.value
    }

    private suspend fun supports(feature: String): Boolean {
        if (!compatibility.value.checked || compatibilityScope != currentScope()) {
            try { checkCompatibility() }
            catch (e: CancellationException) { throw e }
            catch (_: Exception) { return false }
        }
        return compatibility.value.supports(feature)
    }

    val tasks: Flow<List<TaskEntity>> = dao.observeActive().map {
        if (settings.replicaScope == currentScope()) it else emptyList()
    }
    data class ReplicaProgress(val section: String, val completed: Int, val total: Int)
    val replicaProgress = MutableStateFlow<ReplicaProgress?>(null)
    private val replicaMutex = Mutex()
    private val scopeMutex = Mutex()
    private val gson = Gson()
    private val replicaKinds = listOf("tasks", "delegations", "meetings", "results", "threads")

    private suspend fun ensureScope() = scopeMutex.withLock {
        val scope = currentScope()
        if (settings.replicaScope != scope) {
            dao.clear()
            replicaDao.clear()
            pendingViewedDao.clear()
            settings.clearReplicaCheckpoint()
            settings.replicaScope = scope
        }
    }

    private suspend fun <T> offline(network: suspend () -> T, cached: suspend () -> T): T {
        ensureScope()
        return try { network() } catch (e: CancellationException) { throw e } catch (e: IOException) { cached() }
    }

    private suspend inline fun <reified T> cached(kind: String, id: String, detail: Boolean = false): T {
        val row = replicaDao.get(kind, id) ?: error(tr("Нет сохранённых данных для просмотра без сети"))
        return gson.fromJson(if (detail) row.detail else row.summary, T::class.java)
    }

    suspend fun syncReplica() = replicaMutex.withLock {
        ensureScope()
        if (!settings.isConfigured) return@withLock
        val capabilities = try { checkCompatibility() }
            catch (e: CancellationException) { throw e }
            catch (_: Exception) { compatibility.value }
        if (!capabilities.supports("mobile_replica")) return@withLock
        val scope = currentScope()
        try {
            flushViewed()
            val days = settings.replicaDays
            val since = replicaDeltaCheckpoint(capabilities.supports("mobile_replica_delta"),
                settings.replicaCheckpoint, settings.replicaCheckpointDays, days,
                settings.replicaFullSyncAt, java.time.Instant.now())
            val full = since == null
            var completedSnapshot: String? = null
            for ((sectionIndex, kind) in replicaKinds.withIndex()) {
                var after: String? = null
                var snapshot: String? = null
                var completed = 0
                val generation = java.util.UUID.randomUUID().toString()
                val changedTasks = mutableListOf<TaskEntity>()
                do {
                    check(currentScope() == scope) { "Replica connection changed" }
                    val page = api().replica(kind, days, after = after, snapshot = snapshot, since = since)
                    check(currentScope() == scope) { "Replica connection changed" }
                    if (page.kind != kind || (snapshot != null && page.snapshot != snapshot)) error("Replica snapshot changed")
                    snapshot = page.snapshot
                    if (completedSnapshot == null) completedSnapshot = snapshot
                    val ids = page.ids ?: if (since == null) page.items.map { it.id } else error("Missing replica identifiers")
                    if (ids.isNotEmpty()) replicaDao.markGeneration(kind, ids, generation)
                    val pending = pendingViewedDao.all().associateBy { it.key }
                    val changed = page.items.map {
                        val pendingItem = pending["$kind:${it.id}"]
                        if (pendingItem != null && it.summary.asJsonObject.get("viewed_at")?.isJsonNull == false) {
                            pendingViewedDao.remove(pendingItem.key)
                        } else if (pendingItem != null) {
                            it.summary.asJsonObject.addProperty("viewed_at", java.time.Instant.now().toString())
                            if (kind == "tasks") it.detail.asJsonObject.getAsJsonObject("task")?.addProperty("viewed_at", java.time.Instant.now().toString())
                            else it.detail.asJsonObject.addProperty("viewed_at", java.time.Instant.now().toString())
                        }
                        ReplicaEntity("$kind:${it.id}", kind, it.id, it.summary.toString(), it.detail.toString(), generation)
                    }
                    replicaDao.put(changed)
                    if (kind == "tasks") changedTasks += changed.map { gson.fromJson(it.summary, TaskDto::class.java).toEntity() }
                    completed += ids.size
                    if (!page.hasMore) completed = page.total
                    replicaProgress.value = ReplicaProgress(kind, sectionIndex * 100 +
                        (100 * completed / page.total.coerceAtLeast(1)).coerceAtMost(100), replicaKinds.size * 100)
                    after = page.nextAfter
                    if (page.hasMore && after.isNullOrBlank()) error("Missing replica cursor")
                } while (page.hasMore)
                replicaDao.prune(kind, generation)
                if (kind == "tasks") {
                    if (changedTasks.isNotEmpty()) dao.upsertAll(changedTasks)
                    val ids = replicaDao.ids("tasks")
                    if (ids.isEmpty()) dao.clear() else dao.removeMissing(ids)
                }
            }
            check(currentScope() == scope) { "Replica connection changed" }
            settings.saveReplicaCheckpoint(checkNotNull(completedSnapshot), days,
                if (full) completedSnapshot else null)
        } finally { replicaProgress.value = null }
    }

    private suspend fun flushViewed() {
        if (!supports("viewed_state")) return
        for (pending in pendingViewedDao.all()) {
            try {
                if (pending.kind == "tasks") api().taskViewed(pending.id) else api().delegationViewed(pending.id)
            } catch (e: CancellationException) { throw e }
            catch (e: HttpException) { if (e.code() == 404) pendingViewedDao.remove(pending.key) }
            catch (_: Exception) { /* retry on next connection */ }
        }
    }

    suspend fun markViewed(kind: String, id: String) {
        require(kind == "tasks" || kind == "delegations")
        ensureScope()
        val stamp = java.time.Instant.now().toString()
        val row = replicaDao.get(kind, id)
        if (row != null) {
            val summary = com.google.gson.JsonParser.parseString(row.summary).asJsonObject
            val detail = com.google.gson.JsonParser.parseString(row.detail).asJsonObject
            summary.addProperty("viewed_at", stamp)
            if (kind == "tasks") detail.getAsJsonObject("task")?.addProperty("viewed_at", stamp)
            else detail.addProperty("viewed_at", stamp)
            replicaDao.replace(kind, id, summary.toString(), detail.toString())
        }
        if (kind == "tasks") dao.markViewed(id, stamp)
        if (supports("viewed_state")) {
            pendingViewedDao.put(PendingViewedEntity("$kind:$id", kind, id))
            flushViewed()
        }
    }

    private val apiSession = ApiSession { url, alias -> ApiFactory.client(context, url, alias) }

    suspend fun delegations(query: String, assignee: String, status: String, due: String, offset: Int = 0, archive: Boolean = false) = offline(
        { api().delegations(query,assignee,status,due,offset,archive=if (archive) "true" else null) },
        {
            val rows = replicaDao.all("delegations").map { gson.fromJson(it.summary, net.muratov.assistant.data.remote.DelegationDto::class.java) }
                .filter { (it.status in setOf("COMPLETED", "CANCELLED")) == archive }
                .filter { query.isBlank() || it.title.contains(query, true) || it.description.orEmpty().contains(query, true) }
                .filter { assignee.isBlank() || it.assigneeEmail == assignee || it.assigneeName == assignee }
                .filter { status.isBlank() || it.status == status }
                .filter { due.isBlank() || (due == "none" && it.dueAt == null) || (due == "overdue" && it.dueAt != null && it.dueAt < java.time.Instant.now().toString()) }
                .sortedByDescending { it.dueAt.orEmpty() }
            net.muratov.assistant.data.remote.DelegationPage(rows.drop(offset).take(30), emptyList(), rows.size > offset + 30)
        }).let { page ->
            if (compatibility.value.supports("viewed_state")) page else
                page.copy(items = page.items.map { it.copy(viewedAt = it.viewedAt ?: "legacy") })
        }
    suspend fun delegation(id: String) = offline({ api().delegation(id) }, { cached("delegations", id, true) })
        .let { if (compatibility.value.supports("viewed_state")) it else it.copy(viewedAt = it.viewedAt ?: "legacy") }
    suspend fun delegationStatus(id: String, status: String) = api().delegationStatus(id,mapOf("status" to status))
    suspend fun relationships() = api().relationships()
    suspend fun saveRelationships(body: net.muratov.assistant.data.remote.RelationshipsDto) = api().saveRelationships(body)
    private fun api() = apiSession.get(settings.serverUrl, settings.certificateAlias)

    private fun TaskDto.toEntity() = TaskEntity(
        id = id,
        title = title,
        description = description,
        status = status,
        priority = priority,
        dueAt = dueAt,
        rankingScore = rankingScore,
        rankingReasons = rankingReasons.joinToString(" • "),
        evidence = evidence,
        confidence = confidence,
        sourceEventId = sourceEventId,
        hasActiveReminder = reminders.any { it.enabled && it.sentAt == null },
        updatedAt = updatedAt,
        viewedAt = viewedAt ?: if (!compatibility.value.supports("viewed_state")) updatedAt else null,
    )

    suspend fun refresh() {
        ensureScope()
        val remote = try { api().tasks() } catch (e: CancellationException) { throw e } catch (e: IOException) { return }
        val pending = pendingViewedDao.all().map { it.id }.toSet()
        val entities = remote.map { item ->
            item.toEntity().let { if (item.id in pending) it.copy(viewedAt = java.time.Instant.now().toString()) else it }
        }
        dao.upsertAll(entities)
        if (entities.isEmpty()) {
            dao.removeAllActive()
        } else {
            dao.removeMissingActive(entities.map(TaskEntity::id))
        }
    }

    suspend fun searchTasks(query: String, archive: Boolean = false): List<TaskEntity> = offline(
        { api().tasks(query = query, archive = if (archive) "true" else null).map { it.toEntity() } },
        { dao.all().filter { (it.status in setOf("COMPLETED", "CANCELLED")) == archive && (it.title.contains(query, true) || it.description.orEmpty().contains(query, true)) } })

    suspend fun archivedTasks(): List<TaskEntity> = offline(
        { api().tasks(archive = "true").map { it.toEntity() } },
        { dao.all().filter { it.status in setOf("COMPLETED", "CANCELLED") } })

    suspend fun detail(id: String): TaskDetailDto = offline({ api().task(id) }, { cached("tasks", id, true) })

    suspend fun updateTask(id: String, priority: String, dueAt: String?) {
        api().updateTask(id, UpdateTaskRequest(priority, dueAt))
        refresh()
    }

    suspend fun event(id: String): EventDto = offline({ api().event(id) }, {
        val inThread = replicaDao.all("threads").asSequence().mapNotNull {
            com.google.gson.JsonParser.parseString(it.detail).asJsonObject.getAsJsonArray("events")
                ?.firstOrNull { item -> item.asJsonObject.get("id")?.asString == id }
        }.firstOrNull()
        val inTask = if (inThread == null) replicaDao.all("tasks").asSequence().mapNotNull {
            com.google.gson.JsonParser.parseString(it.detail).asJsonObject.get("source")
                ?.takeIf { source -> source.isJsonObject && source.asJsonObject.get("id")?.asString == id }
        }.firstOrNull() else null
        gson.fromJson(inThread ?: inTask ?: error(tr("Нет сохранённых данных для просмотра без сети")), EventDto::class.java)
    })

    suspend fun threads(
        offset: Int,
        limit: Int = 20,
        query: String? = null,
    ): ConversationThreadPageDto = offline({ api().threads(offset, limit, query) }, {
        val rows = replicaDao.all("threads").map { gson.fromJson(it.summary, net.muratov.assistant.data.remote.ConversationThreadDto::class.java) }
            .filter { query.isNullOrBlank() || it.title.orEmpty().contains(query, true) || it.summary.orEmpty().contains(query, true) }
            .sortedByDescending { it.lastEventAt }
        ConversationThreadPageDto(rows.drop(offset).take(limit), offset, limit, rows.size > offset + limit)
    })

    suspend fun thread(id: String): ConversationThreadDetailDto = offline({ api().thread(id) }, { cached("threads", id, true) })

    suspend fun meetings(
        offset: Int,
        limit: Int = 20,
        query: String? = null,
        history: Boolean = false,
    ): MeetingPageDto = offline({ api().meetings(offset, limit, query, if (history) "1" else null) }, {
        val rows = replicaDao.all("meetings").map { gson.fromJson(it.summary, net.muratov.assistant.data.remote.MeetingDto::class.java) }
            .filter { query.isNullOrBlank() || it.title.contains(query, true) }
            .filter {
                val start = runCatching { java.time.OffsetDateTime.parse(it.startsAt).toInstant() }.getOrNull()
                val end = runCatching { java.time.OffsetDateTime.parse(it.endsAt).toInstant() }.getOrNull()
                if (history) start?.isBefore(java.time.Instant.now()) == true
                else end?.isAfter(java.time.Instant.now()) == true
            }
            .let { if (history) it.sortedByDescending { meeting -> meeting.startsAt } else it.sortedBy { meeting -> meeting.startsAt } }
        MeetingPageDto(rows.drop(offset).take(limit), offset, limit, rows.size > offset + limit)
    })

    suspend fun meetingResults(
        offset: Int,
        limit: Int = 20,
        query: String? = null,
    ): MeetingResultPageDto = offline({ api().meetingResults(offset, limit, query) }, {
        val rows = replicaDao.all("results").map { gson.fromJson(it.summary, net.muratov.assistant.data.remote.MeetingResultDto::class.java) }
            .filter { query.isNullOrBlank() || it.title.contains(query, true) || it.summary.orEmpty().contains(query, true) }
            .sortedByDescending { it.startsAt }
        MeetingResultPageDto(rows.drop(offset).take(limit), offset, limit, rows.size > offset + limit)
    })

    suspend fun meetingContext(id: String): MeetingContextDto = offline({ api().meetingContext(id) }, { cached("meetings", id, true) })

    suspend fun refreshMeetingContext(id: String): MeetingContextDto = api().refreshMeetingContext(id)

    suspend fun meetingResult(id: String): MeetingResultDetailDto = offline({ api().meetingResult(id) }, { cached("results", id, true) })

    suspend fun systemStatus(): SystemStatusDto = api().systemStatus()

    suspend fun today(refresh: Boolean = false): DailyPlanDto = offline({ api().today(refresh) }, {
        val day = java.time.LocalDate.now()
        val cachedTasks = dao.all().filter { it.status !in setOf("COMPLETED", "CANCELLED") }
            .sortedByDescending { it.rankingScore }.mapIndexed { index, task ->
                val dto = replicaDao.get("tasks", task.id)?.let { gson.fromJson(it.summary, TaskDto::class.java) }
                dto?.let { net.muratov.assistant.data.remote.PlanItemDto(index + 1, false, false, it) }
            }.filterNotNull()
        val meetings = replicaDao.all("meetings").map { gson.fromJson(it.summary, net.muratov.assistant.data.remote.MeetingDto::class.java) }
            .filter { it.startsAt.take(10) == day.toString() }
        DailyPlanDto("offline", day.toString(), java.time.Instant.now().toString(), cachedTasks, meetings)
    })

    suspend fun create(title: String, priority: String, dueAt: String?) {
        api().createTask(CreateTaskRequest(title = title, priority = priority, dueAt = dueAt))
        refresh()
    }

    suspend fun createFromText(text: String) {
        api().createTaskFromText(CreateTaskFromTextRequest(text))
        refresh()
    }

    suspend fun complete(id: String) {
        api().complete(id)
        refresh()
    }

    suspend fun confirm(id: String) {
        api().confirm(id)
        refresh()
    }

    suspend fun reject(id: String) {
        api().reject(id)
        refresh()
    }

    suspend fun addReminder(id: String, remindAt: String) {
        api().addReminder(id, CreateReminderRequest(remindAt))
        refresh()
    }

    suspend fun registerFcmToken(tokenOverride: String? = null) {
        if (!settings.isConfigured) return
        val token = tokenOverride ?: FirebaseMessaging.getInstance().token.await()
        val alias = settings.certificateAlias
        if (GatewayIdentity.isAlias(alias)) {
            withContext(Dispatchers.IO) { GatewayPush.register(context, GatewayIdentity.load(context, settings.serverUrl, alias!!), token) }
        } else api().registerDevice(DeviceRequest(label = Build.MODEL, fcmToken = token))
    }

    suspend fun chat(
        query: String,
        history: List<ChatHistoryMessageDto>,
    ): ChatResponseDto = api().chat(ChatQueryRequest(query = query, history = history))

    suspend fun enqueueChat(
        query: String,
        history: List<ChatHistoryMessageDto>,
    ): ChatRequestDto = api().enqueueChat(ChatQueryRequest(query = query, history = history))

    suspend fun chatRequests(limit: Int = 100): List<ChatRequestDto> =
        api().chatRequests(limit)

    suspend fun chatRequest(id: String): ChatRequestDto = api().chatRequest(id)

    fun chatStream(
        query: String,
        history: List<ChatHistoryMessageDto>,
    ): Flow<ChatStreamEventDto> = flow {
        val response = api().chatStream(ChatQueryRequest(query = query, history = history))
        if (!response.isSuccessful) {
            val detail = response.errorBody()?.string()?.take(1000)
            error(detail ?: tr("Сервер вернул HTTP {0}" , response.code()))
        }
        val body = response.body() ?: error(tr("Сервер вернул пустой поток"))
        val reader = body.charStream().buffered()
        try {
            while (true) {
                val line = reader.readLine() ?: break
                if (!line.startsWith("data:")) continue
                val json = line.removePrefix("data:").trim()
                if (json.isNotEmpty()) emit(Gson().fromJson(json, ChatStreamEventDto::class.java))
            }
        } finally {
            reader.close()
        }
    }.flowOn(Dispatchers.IO)
}
