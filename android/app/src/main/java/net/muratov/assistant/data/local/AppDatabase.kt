package net.muratov.assistant.data.local

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

@Database(entities = [TaskEntity::class, ReplicaEntity::class, PendingViewedEntity::class], version = 3, exportSchema = true)
abstract class AppDatabase : RoomDatabase() {
    abstract fun taskDao(): TaskDao
    abstract fun replicaDao(): ReplicaDao
    abstract fun pendingViewedDao(): PendingViewedDao

    companion object {
        fun create(context: Context): AppDatabase = Room.databaseBuilder(
            context,
            AppDatabase::class.java,
            "improver.db",
        ).addMigrations(MIGRATION_1_2, MIGRATION_2_3).build()

        private val MIGRATION_1_2 = object : Migration(1, 2) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL(
                    "ALTER TABLE tasks ADD COLUMN hasActiveReminder INTEGER NOT NULL DEFAULT 0",
                )
            }
        }
        private val MIGRATION_2_3 = object : Migration(2, 3) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL("ALTER TABLE tasks ADD COLUMN viewedAt TEXT")
                db.execSQL("CREATE TABLE IF NOT EXISTS replica (`key` TEXT NOT NULL PRIMARY KEY, kind TEXT NOT NULL, id TEXT NOT NULL, summary TEXT NOT NULL, detail TEXT NOT NULL, generation TEXT NOT NULL)")
                db.execSQL("CREATE INDEX IF NOT EXISTS index_replica_kind_id ON replica(kind,id)")
                db.execSQL("CREATE TABLE IF NOT EXISTS pending_viewed (`key` TEXT NOT NULL PRIMARY KEY, kind TEXT NOT NULL, id TEXT NOT NULL)")
            }
        }
    }
}
