package net.muratov.assistant.data

import com.google.gson.Gson
import net.muratov.assistant.data.remote.DelegationPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DelegationResponseTest {
    @Test fun legacyListWithoutHistoryCanBeMarkedViewed() {
        val json = """{
          "items": [{
            "id": "delegation-1", "title": "Подготовить схему", "description": "Проверить формат",
            "status": "ASSIGNED", "assignee_name": "Анна Белова",
            "assignee_email": "anna@example.test", "evidence": "Анна, подготовь схему"
          }],
          "recipients": [], "has_more": false
        }""".trimIndent()
        val page = Gson().fromJson(json, DelegationPage::class.java)
        val item = page.items.single()
        assertNull(item.history)
        assertEquals("legacy", item.copy(viewedAt = item.viewedAt ?: "legacy").viewedAt)
    }
}
