// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The look, taken from the browser client's stylesheet: a calm page, serif
// headings, quiet greys, one clay accent. What is filled with colour takes
// the clay; red is only for what is wrong.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.material3.SwitchColors
import androidx.compose.material3.SwitchDefaults
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicSecureTextField
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.input.TextFieldDecorator
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

class Palette(
    val paper: Color,
    val surface: Color,
    val raised: Color,
    val ink: Color,
    val soft: Color,
    val line: Color,
    val lineStrong: Color,
    val accent: Color,
    val accentSoft: Color,
    val clay: Color,
    val warn: Color,
    val warnSoft: Color,
    val good: Color,
    val added: Color,
    val removed: Color,
    val waiting: Color,
)

private val Light = Palette(
    paper = Color(0xFFFFFFFF), surface = Color(0xFFFFFFFF), raised = Color(0xFFF2F2EF), ink = Color(0xFF141413), soft = Color(0xFF6B6A66),
    line = Color(0xFFE9E8E4), lineStrong = Color(0xFFD8D6D0), accent = Color(0xFFB5512C), accentSoft = Color(0xFFFBEEE8),
    clay = Color(0xFFD97757), warn = Color(0xFFA8322A), warnSoft = Color(0xFFFBE9E5),
    good = Color(0xFF2F7D4F), added = Color(0xFFE6FFEC), removed = Color(0xFFFFEBE9), waiting = Color(0xFFD9A400),
)

private val Dark = Palette(
    paper = Color(0xFF262624), surface = Color(0xFF30302E), raised = Color(0xFF3A3936), ink = Color(0xFFF5F4EE), soft = Color(0xFFA9A69C),
    line = Color(0xFF3B3A37), lineStrong = Color(0xFF4D4B46), accent = Color(0xFFE58F70), accentSoft = Color(0xFF43302A),
    clay = Color(0xFFD97757), warn = Color(0xFFF0A08F), warnSoft = Color(0xFF452A26),
    good = Color(0xFF7FC79A), added = Color(0xFF1F3A2A), removed = Color(0xFF46262A), waiting = Color(0xFFD9A400),
)

private val LocalPalette = staticCompositionLocalOf { Light }

val palette: Palette
    @Composable @ReadOnlyComposable
    get() = LocalPalette.current

/** The type: sizes follow the phone's text size setting. */
object Type {
    val heading = TextStyle(fontFamily = FontFamily.Serif, fontWeight = FontWeight.Medium, fontSize = 28.sp, lineHeight = 34.sp)
    val section = TextStyle(fontWeight = FontWeight.SemiBold, fontSize = 15.sp, lineHeight = 20.sp)
    val body = TextStyle(fontSize = 16.sp, lineHeight = 22.sp)
    val title = body.copy(fontWeight = FontWeight.SemiBold)
    val small = TextStyle(fontSize = 13.sp, lineHeight = 18.sp)
    val what = small.copy(fontWeight = FontWeight.SemiBold)
    val button = TextStyle(fontWeight = FontWeight.Medium, fontSize = 15.sp, lineHeight = 20.sp)
    val field = TextStyle(fontSize = 17.sp, lineHeight = 22.sp)
}

/** Gives everything inside the page's colours, light or dark. */
@Composable
fun Look(dark: Boolean, content: @Composable () -> Unit) {
    val colours = if (dark) Dark else Light
    // what the few ready-made parts take their colours from
    val scheme = if (dark) {
        darkColorScheme(primary = colours.clay, background = colours.paper, surface = colours.surface, onSurface = colours.ink, surfaceContainerHigh = colours.raised, onSurfaceVariant = colours.soft)
    } else {
        lightColorScheme(primary = colours.clay, background = colours.paper, surface = colours.surface, onSurface = colours.ink, surfaceContainerHigh = colours.raised, onSurfaceVariant = colours.soft)
    }
    MaterialTheme(colorScheme = scheme) {
        CompositionLocalProvider(LocalPalette provides colours, LocalContentColor provides colours.ink, content = content)
    }
}

private val buttonShape = RoundedCornerShape(8.dp)

/** A filled button: the one thing the screen expects the owner to do. */
@Composable
fun PrimaryButton(text: String, enabled: Boolean = true, onClick: () -> Unit) {
    Box(
        Modifier
            .alpha(if (enabled) 1f else 0.5f)
            .clip(buttonShape)
            .background(palette.clay)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(horizontal = 16.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = Type.button, color = Color.White)
    }
}

/** An outlined button: something else the owner may do. */
@Composable
fun PlainButton(text: String, enabled: Boolean = true, onClick: () -> Unit) {
    Box(
        Modifier
            .alpha(if (enabled) 1f else 0.5f)
            .clip(buttonShape)
            .background(palette.surface)
            .border(1.dp, palette.lineStrong, buttonShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(horizontal = 14.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = Type.button)
    }
}

/** The name as a logo: "Slack" leans back in a serif, "OFF" stands in clay capitals. */
@Composable
fun Brand(modifier: Modifier = Modifier, name: String = "Slackoff") {
    val off = if (name.lowercase().endsWith("off")) 3 else 0
    val clay = palette.clay
    Text(
        buildAnnotatedString {
            withStyle(SpanStyle(fontFamily = FontFamily.Serif, fontWeight = FontWeight.Bold, fontStyle = FontStyle.Italic, fontSize = 23.sp)) { append(name.dropLast(off)) }
            withStyle(SpanStyle(fontWeight = FontWeight.Black, fontSize = 19.sp, color = clay)) { append(name.takeLast(off).uppercase()) }
        },
        modifier.clearAndSetSemantics { contentDescription = name },
    )
}

/** A sentence on a red plate: something is wrong. */
@Composable
fun Banner(text: String) {
    val shape = RoundedCornerShape(12.dp)
    Text(
        text,
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(palette.warnSoft)
            .border(1.dp, palette.warn.copy(alpha = 0.3f), shape)
            .padding(horizontal = 16.dp, vertical = 12.dp),
        style = Type.body,
    )
}

/**
 * A text box as the browser client draws it.
 *
 * @param state what is typed in it.
 * @param hint what stands in the empty box.
 * @param label what the box is for, for those who do not see it.
 * @param secret the letters are not shown.
 * @param onGo the keyboard's own button was pressed.
 */
@Composable
fun Field(state: TextFieldState, hint: String, label: String, keyboard: KeyboardType, secret: Boolean = false, onGo: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    val modifier = Modifier.fillMaxWidth().semantics { contentDescription = label }
    val style = Type.field.copy(color = palette.ink)
    val options = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = keyboard, imeAction = ImeAction.Go)
    val surface = palette.surface
    val soft = palette.soft
    val typing = remember { MutableInteractionSource() }
    val frame = typingFrame(typing, shape)
    val decorator = TextFieldDecorator { typed ->
        Box(
            frame
                .background(surface)
                .padding(horizontal = 12.dp, vertical = 13.dp),
        ) {
            if (state.text.isEmpty()) Text(hint, style = Type.field, color = soft)
            typed()
        }
    }
    if (secret) {
        BasicSecureTextField(state, modifier, textStyle = style, keyboardOptions = options, onKeyboardAction = { onGo() }, cursorBrush = SolidColor(palette.accent), interactionSource = typing, decorator = decorator)
    } else {
        BasicTextField(
            state, modifier, textStyle = style, lineLimits = TextFieldLineLimits.SingleLine, keyboardOptions = options, onKeyboardAction = { onGo() },
            cursorBrush = SolidColor(palette.accent), interactionSource = typing, decorator = decorator,
        )
    }
}

/** The frame of a text box: a quiet line, and the accent with a faint clay ring while it is typed in. */
@Composable
fun typingFrame(typing: MutableInteractionSource, shape: RoundedCornerShape, radius: Int = 10): Modifier {
    val focused by typing.collectIsFocusedAsState()
    val ring = palette.clay.copy(alpha = 0.25f)
    val line = if (focused) palette.accent else palette.lineStrong
    return Modifier
        .then(
            if (focused) Modifier.drawBehind {
                val out = 3.dp.toPx()
                drawRoundRect(ring, Offset(-out, -out), Size(size.width + 2 * out, size.height + 2 * out), CornerRadius((radius + 3).dp.toPx()))
            } else Modifier,
        )
        .clip(shape)
        .border(1.dp, line, shape)
}

/** A switch in the brand's colour: clay when it is on. */
@Composable
fun switchColours(): SwitchColors = SwitchDefaults.colors(checkedTrackColor = palette.clay, checkedThumbColor = Color.White, checkedBorderColor = palette.clay)
