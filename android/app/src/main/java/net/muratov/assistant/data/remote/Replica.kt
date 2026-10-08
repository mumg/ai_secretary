package net.muratov.assistant.data.remote

import com.google.gson.JsonElement
import com.google.gson.annotations.SerializedName

data class ReplicaItemDto(val id: String, val summary: JsonElement, val detail: JsonElement)
data class ReplicaPageDto(
    val kind: String,
    val snapshot: String,
    val total: Int,
    val ids: List<String>?,
    val items: List<ReplicaItemDto>,
    @SerializedName("next_after") val nextAfter: String?,
    @SerializedName("has_more") val hasMore: Boolean,
)
