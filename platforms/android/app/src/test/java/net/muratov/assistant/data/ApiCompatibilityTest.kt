package net.muratov.assistant.data

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ApiCompatibilityTest {
    @Test fun legacyServerKeepsExistingFeaturesWithoutCallingNewApi() {
        val legacy = TaskRepository.ApiCompatibility(checked = true)
        assertFalse(legacy.updateRequired)
        assertFalse(legacy.supports("mobile_replica"))
        assertFalse(legacy.supports("viewed_state"))
    }

    @Test fun newerServerCanRequireAnAppUpdate() {
        val compatible = TaskRepository.ApiCompatibility(2, 1,
            setOf("mobile_replica", "viewed_state"), true)
        assertFalse(compatible.updateRequired)
        assertTrue(compatible.supports("mobile_replica"))
        val future = TaskRepository.ApiCompatibility(3, 3,
            setOf("mobile_replica", "viewed_state"), true)
        assertTrue(future.updateRequired)
        assertFalse(future.supports("viewed_state"))
    }
}
