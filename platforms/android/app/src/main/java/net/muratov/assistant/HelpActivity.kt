package net.muratov.assistant

import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import net.muratov.assistant.i18n.Language
import net.muratov.assistant.i18n.LocalizedActivity
import net.muratov.assistant.i18n.tr
import net.muratov.assistant.ui.ImproverTheme
import net.muratov.assistant.ui.MarkdownText

class HelpActivity : LocalizedActivity() {
    @OptIn(ExperimentalMaterial3Api::class)
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            ImproverTheme {
                val guide = remember(Language.code) {
                    assets.open("user-guide.${Language.code}.md").bufferedReader().use { it.readText() }
                }
                Scaffold(topBar = {
                    TopAppBar(title = { Text(tr("Руководство")) }, navigationIcon = {
                        IconButton(onClick = ::finish) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = tr("Назад"))
                        }
                    })
                }) { padding ->
                    MarkdownText(
                        guide,
                        Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()).padding(16.dp),
                    )
                }
            }
        }
    }
}
