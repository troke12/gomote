package dev.ocy.gomote.data

import kotlinx.serialization.Serializable

/** A machine running a GoMote agent. Persisted in encrypted prefs. */
@Serializable
data class Device(
    val id: String,
    val displayName: String,
    val host: String, // MagicDNS name or Tailscale IP
    val port: Int = 8090,
)
