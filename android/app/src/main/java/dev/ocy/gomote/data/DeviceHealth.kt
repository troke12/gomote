package dev.ocy.gomote.data

import android.os.SystemClock
import java.io.IOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import javax.net.ssl.SSLException

/** One connectivity check against an agent. */
sealed class DeviceHealth {
    data class Online(
        val deviceName: String,
        val version: String,
        val latencyMs: Long,
        val clientVersion: String = "0.0.0",
    ) : DeviceHealth() {
        val updateAvailable: Boolean = isVersionNewer(clientVersion, version)
    }

    data class Offline(val reason: String, val tokenRejected: Boolean = false) : DeviceHealth()
    data object Checking : DeviceHealth()
}

fun checkDeviceHealth(api: AgentApi, clientVersion: String = "0.0.0"): DeviceHealth {
    val start = SystemClock.elapsedRealtime()
    return try {
        val info = api.info()
        DeviceHealth.Online(
            deviceName = info.deviceName,
            version = info.version,
            latencyMs = SystemClock.elapsedRealtime() - start,
            clientVersion = clientVersion,
        )
    } catch (e: ApiException) {
        when (e.code) {
            401, 403 -> DeviceHealth.Offline("Token rejected", tokenRejected = true)
            else -> DeviceHealth.Offline("HTTP ${e.code}")
        }
    } catch (e: SocketTimeoutException) {
        DeviceHealth.Offline("Timed out after connect")
    } catch (e: UnknownHostException) {
        DeviceHealth.Offline("Unknown host")
    } catch (e: NoRouteToHostException) {
        DeviceHealth.Offline("No route to host")
    } catch (e: ConnectException) {
        DeviceHealth.Offline("Connection refused / wrong port")
    } catch (e: SSLException) {
        DeviceHealth.Offline("TLS/cleartext mismatch")
    } catch (e: IOException) {
        DeviceHealth.Offline(e.message?.takeIf { it.isNotBlank() } ?: "Unreachable")
    } catch (e: Exception) {
        DeviceHealth.Offline(e.message?.takeIf { it.isNotBlank() } ?: "Error")
    }
}

/** True when clientVersion is newer than agentVersion (simple dotted numeric compare). */
fun isVersionNewer(clientVersion: String, agentVersion: String): Boolean {
    val c = parseVersion(clientVersion)
    val a = parseVersion(agentVersion)
    val n = maxOf(c.size, a.size)
    for (i in 0 until n) {
        val cv = c.getOrElse(i) { 0 }
        val av = a.getOrElse(i) { 0 }
        if (cv != av) return cv > av
    }
    return false
}

private fun parseVersion(v: String): List<Int> =
    v.trim().removePrefix("v").split('.', '-', '_')
        .mapNotNull { part -> part.takeWhile { it.isDigit() }.toIntOrNull() }
