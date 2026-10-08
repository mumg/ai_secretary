package net.muratov.assistant.data.local

import androidx.room.Dao
import androidx.room.Entity
import androidx.room.Index
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query

@Entity(tableName = "replica", indices = [Index(value = ["kind", "id"])])
data class ReplicaEntity(
    @PrimaryKey val key: String,
    val kind: String,
    val id: String,
    val summary: String,
    val detail: String,
    val generation: String,
)

@Dao
interface ReplicaDao {
    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun put(items: List<ReplicaEntity>)

    @Query("SELECT * FROM replica WHERE kind=:kind ORDER BY id")
    suspend fun all(kind: String): List<ReplicaEntity>

    @Query("SELECT id FROM replica WHERE kind=:kind ORDER BY id")
    suspend fun ids(kind: String): List<String>

    @Query("SELECT * FROM replica WHERE kind=:kind AND id=:id LIMIT 1")
    suspend fun get(kind: String, id: String): ReplicaEntity?

    @Query("DELETE FROM replica WHERE kind=:kind AND generation!=:generation")
    suspend fun prune(kind: String, generation: String)

    @Query("UPDATE replica SET generation=:generation WHERE kind=:kind AND id IN (:ids)")
    suspend fun markGeneration(kind: String, ids: List<String>, generation: String)

    @Query("DELETE FROM replica")
    suspend fun clear()

    @Query("UPDATE replica SET summary=:summary, detail=:detail WHERE kind=:kind AND id=:id")
    suspend fun replace(kind: String, id: String, summary: String, detail: String)
}

@Entity(tableName = "pending_viewed")
data class PendingViewedEntity(@PrimaryKey val key: String, val kind: String, val id: String)

@Dao
interface PendingViewedDao {
    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun put(item: PendingViewedEntity)

    @Query("SELECT * FROM pending_viewed")
    suspend fun all(): List<PendingViewedEntity>

    @Query("DELETE FROM pending_viewed WHERE `key`=:key")
    suspend fun remove(key: String)

    @Query("DELETE FROM pending_viewed")
    suspend fun clear()
}
