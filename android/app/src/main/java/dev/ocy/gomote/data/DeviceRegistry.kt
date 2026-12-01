package dev.ocy.gomote.data

/**
 * Static device registry — the machines running a GoMote agent.
 * Auto-discovery (T10) will populate this dynamically.
 */
data class Device(
    val id: String,
    val displayName: String,
    val host: String, // MagicDNS name or Tailscale IP
    val port: Int = 8090,
)

object DeviceRegistry {
    val devices: List<Device> = listOf(
        Device("laptop", "Laptop", "laptop.tailnet.ts.net"),
        Device("desktop", "Desktop", "desktop.tailnet.ts.net"),
    )

    fun byId(id: String): Device? = devices.firstOrNull { it.id == id }
}
