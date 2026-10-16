package net.muratov.assistant.data

import net.muratov.assistant.i18n.tr

import android.content.Context
import net.muratov.assistant.setup.normalizeServerUrl
import net.muratov.assistant.security.AppClientIdentity
import net.muratov.assistant.security.GatewayIdentity

class SettingsStore(context: Context) {
    private val preferences = context.getSharedPreferences("connection", Context.MODE_PRIVATE)
    var replicaDays: Int
        get() = preferences.getInt("replica_days", 30).takeIf { it in setOf(7, 30, 90, 180) } ?: 30
        set(value) {
            require(value in setOf(7, 30, 90, 180))
            preferences.edit().putInt("replica_days", value).apply()
        }

    var replicaScope: String
        get() = preferences.getString("replica_scope", "") ?: ""
        set(value) = preferences.edit().putString("replica_scope", value).apply()

    val replicaCheckpoint: String? get() = preferences.getString("replica_checkpoint", null)
    val replicaFullSyncAt: String? get() = preferences.getString("replica_full_sync_at", null)
    val replicaCheckpointDays: Int get() = preferences.getInt("replica_checkpoint_days", 0)

    fun clearReplicaCheckpoint() {
        check(preferences.edit().remove("replica_checkpoint").remove("replica_full_sync_at")
            .remove("replica_checkpoint_days").commit())
    }

    fun saveReplicaCheckpoint(checkpoint: String, days: Int, fullSyncAt: String?) {
        val edit = preferences.edit().putString("replica_checkpoint", checkpoint)
            .putInt("replica_checkpoint_days", days)
        if (fullSyncAt != null) edit.putString("replica_full_sync_at", fullSyncAt)
        check(edit.commit())
    }

    fun savedApiCapabilities(scope: String): Triple<Int, Int, Set<String>>? {
        if (preferences.getString("api_scope", null) != scope) return null
        return Triple(preferences.getInt("api_level", 1), preferences.getInt("min_client_api_level", 1),
            preferences.getStringSet("api_features", emptySet())?.toSet() ?: emptySet())
    }

    fun saveApiCapabilities(scope: String, level: Int, minimum: Int, features: Set<String>) {
        preferences.edit().putString("api_scope", scope).putInt("api_level", level)
            .putInt("min_client_api_level", minimum).putStringSet("api_features", features).apply()
    }

    var serverUrl: String
        get() = preferences.getString("server_url", "")!!
        set(value) = preferences.edit().putString("server_url", value.trim()).apply()

    val isConfigured: Boolean
        get() = normalizeServerUrl(serverUrl) != null && !certificateAlias.isNullOrBlank()

    fun saveConnection(url: String, alias: String?) {
        require(normalizeServerUrl(url) != null)
        require(AppClientIdentity.isAppAlias(alias) || GatewayIdentity.isAlias(alias)) {
            tr("QR-код не содержит клиентский сертификат")
        }
        check(preferences.edit().putString("server_url", normalizeServerUrl(url))
            .putString("certificate_alias", alias).commit()) { tr("Не удалось сохранить настройки подключения") }
    }

    var certificateAlias: String?
        get() = preferences.getString("certificate_alias", null)
        set(value) = preferences.edit().putString("certificate_alias", value).apply()
}
