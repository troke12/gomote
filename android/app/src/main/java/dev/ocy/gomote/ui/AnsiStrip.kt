package dev.ocy.gomote.ui

/**
 * Strip ANSI escape sequences for plain-text display (T7).
 * Full VT100 rendering (colors, cursor addressing) lands in T12.
 */
object AnsiStrip {
    // Matches CSI sequences (ESC [ ... final-byte) and simple ESC sequences.
    private val ansiRegex = Regex("\u001B\\[[;\\d?]*[ -/]*[@-~]|\u001B[@-Za-z]")

    fun strip(text: String): String = ansiRegex.replace(text, "")
}
