package dev.ocy.gomote.discovery

import android.content.Context
import org.jmdns.JmDNS
import org.jmdns.ServiceEvent
import org.jmdns.ServiceListener
import java.net.InetAddress

/**
 * Browses `_gomote._tcp.local` so the app learns about agents without
 * hardcoded hosts (T10). Falls back to the static DeviceRegistry list
 * when mDNS is unavailable (e.g. subnet routing issues on the phone).
 */
class DiscoveryClient(private val context: Context) {

    private var jmdns: JmDNS? = null

    fun start(onFound: (name: String, host: String) -> Unit) {
        val listener = object : ServiceListener {
            override fun serviceAdded(event: ServiceEvent) = onFound(event.info?.name ?: event.name, "")
            override fun serviceRemoved(event: ServiceEvent) = Unit
            override fun serviceResolved(event: ServiceEvent) {
                val host = event.info?.inetAddress?.hostAddress ?: event.info?.server ?: ""
                onFound(event.info?.name ?: event.name, host)
            }
        }
        runCatching {
            jmdns = JmDNS.create(InetAddress.getLocalHost()).apply {
                addServiceListener("gomote", listener)
            }
        }
    }

    fun stop() {
        runCatching { jmdns?.close() }
        jmdns = null
    }
}
