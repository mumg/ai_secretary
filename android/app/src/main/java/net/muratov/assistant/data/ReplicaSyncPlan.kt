package net.muratov.assistant.data

import java.time.Duration
import java.time.Instant

internal fun replicaDeltaCheckpoint(
    supported: Boolean,
    checkpoint: String?,
    checkpointDays: Int,
    selectedDays: Int,
    lastFullSyncAt: String?,
    now: Instant,
): String? {
    if (!supported || checkpoint == null || checkpointDays != selectedDays) return null
    val cursor = runCatching { Instant.parse(checkpoint) }.getOrNull() ?: return null
    val full = runCatching { Instant.parse(lastFullSyncAt) }.getOrNull() ?: return null
    if (cursor.isAfter(now.plusSeconds(60)) || full.isAfter(now.plusSeconds(60))) return null
    if (Duration.between(full, now) >= Duration.ofDays(7)) return null
    return checkpoint
}
