package net.muratov.assistant.data.remote

import com.google.gson.annotations.SerializedName

data class ApiCapabilitiesDto(
    @SerializedName("api_level") val apiLevel: Int,
    @SerializedName("min_client_api_level") val minClientApiLevel: Int,
    val features: Map<String, Boolean> = emptyMap(),
) {
    fun supports(feature: String) = features[feature] == true
}
