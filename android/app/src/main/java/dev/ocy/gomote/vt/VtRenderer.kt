package dev.ocy.gomote.vt

import androidx.compose.ui.graphics.Color

/**
 * Minimal VT100/ANSI renderer (T12): parses SGR sequences into colored
 * text runs. Non-color CSI sequences (cursor, erase) are skipped.
 */
class VtRenderer {

    data class Span(val text: String, val color: Color)

    private val palette = listOf(
        Color(0xFF000000), // 30 black
        Color(0xFFCD0000), // 31 red
        Color(0xFF00CD00), // 32 green
        Color(0xFFCDAA00), // 33 yellow
        Color(0xFF0000EE), // 34 blue
        Color(0xFFCD00CD), // 35 magenta
        Color(0xFF00CDCD), // 36 cyan
        Color(0xFFFAFAFA), // 37 white
        Color(0xFF6C6C6C), // 90 bright black
        Color(0xFFFF0000), // 91 bright red
        Color(0xFF00FF00), // 92 bright green
        Color(0xFFFFFF00), // 93 bright yellow
        Color(0xFF5C5CFF), // 94 bright blue
        Color(0xFFFF00FF), // 95 bright magenta
        Color(0xFF00FFFF), // 96 bright cyan
        Color(0xFFFFFFFF), // 97 bright white
    )

    private var current: Color = Color.White

    /** Split raw terminal output into styled spans (SGR-aware). */
    fun render(raw: String): List<Span> {
        val spans = mutableListOf<Span>()
        var i = 0
        var plainStart = 0

        while (i < raw.length) {
            if (i + 1 < raw.length && raw[i] == ESC && raw[i + 1] == '[') {
                var j = i + 2
                while (j < raw.length && (raw[j].isDigit() || raw[j] == ';')) j++
                if (j < raw.length && raw[j] == 'm') {
                    if (plainStart < i) spans.add(Span(raw.substring(plainStart, i), current))
                    current = colorFromSgr(raw.substring(i + 2, j))
                }
                plainStart = (j + 1).coerceAtLeast(plainStart)
                i = j + 1
            } else {
                i++
            }
        }
        if (plainStart < raw.length) spans.add(Span(raw.substring(plainStart), current))
        return spans
    }

    private fun colorFromSgr(params: String): Color {
        val code = params.trim(';').toIntOrNull() ?: 37
        return palette.getOrElse(code - 30) { Color.White }
    }

    companion object {
        const val ESC = '\u001B'
    }
}
