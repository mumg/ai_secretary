package net.muratov.assistant.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

/*
 * MTS design system 2.0, dark set (mirrors platforms/web/public/assets/mts.css).
 * The mobile library publishes only light variables and marks its dark set
 * deprecated, so the dark values follow the web dark theme: page black,
 * elevated surfaces in the ink color, text on dark from the deprecated set.
 */
private val MtsDarkColors = darkColorScheme(
    primary = Color(0xFFFF0032), // Brand/MTS Red
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFF411B25), // brand red tint over the ink surface
    onPrimaryContainer = Color(0xFFFF8FA3),
    secondary = Color(0xFF45B6FC), // Text/Primary Link Inverted
    onSecondary = Color(0xFF00243D),
    secondaryContainer = Color(0xFF233846), // info tint over the ink surface
    onSecondaryContainer = Color(0xFF45B6FC),
    tertiary = Color(0xFF74DF8B), // Accent/Positive Inverted
    onTertiary = Color(0xFF06391F),
    tertiaryContainer = Color(0xFF2B3F34), // positive tint over the ink surface
    onTertiaryContainer = Color(0xFF74DF8B),
    background = Color(0xFF000000), // Background/Dark/Primary
    onBackground = Color(0xFFFAFAFA), // Text/Dark/Primary
    surface = Color(0xFF1D2023), // Background/Inverted used for elevated surfaces
    onSurface = Color(0xFFFAFAFA),
    surfaceVariant = Color(0xFF2F3338), // neutral tint over the ink surface
    onSurfaceVariant = Color(0xFF969FA8), // Text/Dark/Secondary
    outline = Color(0xFF7F8C99), // Background/Dark/Stroke
    error = Color(0xFFFF0032),
    onError = Color(0xFFFFFFFF),
    errorContainer = Color(0xFF411B25),
    onErrorContainer = Color(0xFFFF8FA3),
)

@Composable
fun ImproverTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = MtsDarkColors,
        content = content,
    )
}
