package dev.ocy.gomote.discovery

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo

/**
 * Discovers agents advertising `_gomote._tcp` using the platform
 * NsdManager (no third-party dependency, works with Android's multicast
 * handling). Discovery is best-effort: if the network blocks mDNS the
 * user can still add a device manually by MagicDNS name or tailnet IP.
 */
class DiscoveryClient(private val context: Context) {

    private val nsd = context.getSystemService(Context.NSD_SERVICE) as NsdManager
    private var listener: NsdManager.DiscoveryListener? = null

    fun scan(
        onFound: (name: String, host: String, port: Int) -> Unit,
        onFinished: () -> Unit,
    ) {
        stop()
        val dl = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(serviceType: String) = Unit

            override fun onServiceFound(service: NsdServiceInfo) {
                nsd.resolveService(service, object : NsdManager.ResolveListener {
                    override fun onResolveFailed(info: NsdServiceInfo, errorCode: Int) = Unit

                    override fun onServiceResolved(info: NsdServiceInfo) {
                        val host = info.host?.hostAddress ?: return
                        onFound(info.serviceName, host, info.port)
                    }
                })
            }

            override fun onServiceLost(service: NsdServiceInfo) = Unit

            override fun onDiscoveryStopped(serviceType: String) = onFinished()

            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                stop()
                onFinished()
            }

            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) {
                stop()
                onFinished()
            }
        }
        listener = dl
        runCatching {
            nsd.discoverServices("_gomote._tcp", NsdManager.PROTOCOL_DNS_SD, dl)
        }.onFailure {
            listener = null
            onFinished()
        }
    }

    fun stop() {
        val dl = listener ?: return
        listener = null
        runCatching { nsd.stopServiceDiscovery(dl) }
    }
}
