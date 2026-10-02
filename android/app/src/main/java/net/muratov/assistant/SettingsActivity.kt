package net.muratov.assistant

import android.app.Activity
import android.os.Bundle
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.runtime.remember
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.getValue
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import net.muratov.assistant.i18n.LanguageSetting
import net.muratov.assistant.i18n.LocalizedActivity
import net.muratov.assistant.i18n.tr
import net.muratov.assistant.setup.SetupWizard
import net.muratov.assistant.ui.ImproverTheme
import net.muratov.assistant.ui.RelationshipSettings

class SettingsActivity : LocalizedActivity() {
    @OptIn(ExperimentalMaterial3Api::class)
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val container = (application as ImproverApplication).container
        setContent {
            ImproverTheme {
                var showSetup by rememberSaveable { mutableStateOf(false) }
                var connectionChanged by rememberSaveable { mutableStateOf(false) }
                SideEffect { if (connectionChanged) setResult(Activity.RESULT_OK) }
                if (showSetup) {
                    BackHandler { showSetup = false }
                    SetupWizard(
                        container.settings,
                        onComplete = {
                            container.realtime.connectionSettingsChanged()
                            connectionChanged = true
                            showSetup = false
                        },
                        onCancel = { showSetup = false },
                    )
                } else {
                    Scaffold(
                        topBar = {
                            TopAppBar(
                                title = { Text(tr("Настройки")) },
                                navigationIcon = {
                                    IconButton(onClick = ::finish) {
                                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = tr("Назад"))
                                    }
                                },
                            )
                        },
                    ) { padding ->
                        Column(
                            Modifier.fillMaxSize().padding(padding)
                                .verticalScroll(rememberScrollState()).padding(16.dp),
                            verticalArrangement = Arrangement.spacedBy(16.dp),
                        ) {
                            LanguageSetting()
                            val apiCompatibility by container.repository.compatibility.collectAsState()
                            var replicaMenu by remember { mutableStateOf(false) }
                            var replicaDays by remember { mutableStateOf(container.settings.replicaDays) }
                            Text(tr("Данные для просмотра без сети"))
                            if (apiCompatibility.checked && !apiCompatibility.supports("mobile_replica"))
                                Text(tr("Этот сервер пока не поддерживает сохранение данных для просмотра без сети."))
                            androidx.compose.foundation.layout.Box {
                                OutlinedButton(onClick = { replicaMenu = true }) { Text(tr("Хранить {0} дней", replicaDays)) }
                                DropdownMenu(expanded = replicaMenu, onDismissRequest = { replicaMenu = false }) {
                                    listOf(7, 30, 90, 180).forEach { days ->
                                        DropdownMenuItem(text = { Text(tr("{0} дней", days)) }, onClick = {
                                            replicaMenu = false
                                            replicaDays = days
                                            container.settings.replicaDays = days
                                            connectionChanged = true
                                        })
                                    }
                                }
                            }
                            Text(container.settings.serverUrl)
                            Button(onClick = { showSetup = true }) { Text(tr("Мастер подключения")) }
                            RelationshipSettings(container.repository)
                            Button(onClick = { startActivity(Intent(this@SettingsActivity, HelpActivity::class.java)) }) {
                                Text(tr("Руководство"))
                            }
                            Button(onClick = {
                                val channel = if (BuildConfig.PLAY_DISTRIBUTION) "google" else "rustore"
                                startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("https://privacy.ai-secretary.co/$channel/")))
                            }) { Text(tr("Политика конфиденциальности")) }
                        }
                    }
                }
            }
        }
    }
}
