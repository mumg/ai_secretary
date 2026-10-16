package net.muratov.assistant.data

import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReplicaSyncPlanTest {
    private val now = Instant.parse("2026-10-08T12:00:00Z")
    private val checkpoint = "2026-10-08T11:55:00Z"

    @Test fun completedRecentSyncUsesDelta() {
        assertEquals(checkpoint, replicaDeltaCheckpoint(true, checkpoint, 30, 30,
            "2026-10-08T10:00:00Z", now))
    }

    @Test fun changedWindowAndExpiredFullSyncRequireReconciliation() {
        assertNull(replicaDeltaCheckpoint(true, checkpoint, 30, 90, "2026-10-08T10:00:00Z", now))
        assertNull(replicaDeltaCheckpoint(true, checkpoint, 30, 30, "2026-10-01T11:59:59Z", now))
        assertNull(replicaDeltaCheckpoint(false, checkpoint, 30, 30, "2026-10-08T10:00:00Z", now))
    }

    @Test fun invalidOrFutureCheckpointRequiresFullSync() {
        assertNull(replicaDeltaCheckpoint(true, "invalid", 30, 30, "2026-10-08T10:00:00Z", now))
        assertNull(replicaDeltaCheckpoint(true, "2026-10-09T12:00:00Z", 30, 30,
            "2026-10-08T10:00:00Z", now))
    }
}
