package dev.ocy.gomote.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import dev.ocy.gomote.data.Pairing
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Pair a machine by scanning the QR printed by `gomote-agent pair`.
 * The link carries a single-use code, never the long-lived token.
 */
@Composable
fun PairScreen(onPaired: (deviceId: String) -> Unit, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var manual by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var cameraGranted by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) ==
                PackageManager.PERMISSION_GRANTED,
        )
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        cameraGranted = it
        if (!it) error = "Camera permission denied. Paste the pairing link instead."
    }

    fun connect(link: String) {
        if (busy) return
        busy = true
        error = null
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                runCatching { Pairing.redeem(context, link) }
            }
            busy = false
            result
                .onSuccess { onPaired(it) }
                .onFailure { error = it.message ?: "Pairing failed." }
        }
    }

    Surface {
        Column(
            modifier = Modifier.fillMaxSize().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Pair an agent", style = MaterialTheme.typography.headlineMedium)
                TextButton(onClick = onBack) { Text("Cancel") }
            }
            Text(
                "Run  gomote-agent pair  on the machine, then point the camera at the QR. " +
                    "The code expires in 2 minutes and works once.",
                style = MaterialTheme.typography.bodyMedium,
            )

            if (!cameraGranted) {
                Button(onClick = { permission.launch(Manifest.permission.CAMERA) }) {
                    Text("Allow camera")
                }
            } else {
                Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                    ScannerPreview(
                        onLink = { link ->
                            manual = link
                            connect(link)
                        },
                        onProblem = { error = it },
                    )
                }
            }

            OutlinedTextField(
                value = manual,
                onValueChange = { manual = it },
                label = { Text("Pairing link (gomote://pair?…)") },
                modifier = Modifier.fillMaxWidth(),
                maxLines = 3,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(
                    onClick = { connect(manual) },
                    enabled = manual.isNotBlank() && !busy,
                ) { Text(if (busy) "Pairing…" else "Connect") }
                TextButton(
                    onClick = { manual = ""; error = null },
                    enabled = !busy,
                ) { Text("Clear") }
            }
            if (busy) LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            error?.let {
                Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
private fun ScannerPreview(onLink: (String) -> Unit, onProblem: (String) -> Unit) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val executor = remember { Executors.newSingleThreadExecutor() }
    val handled = remember { AtomicBoolean(false) }
    val reported = remember { AtomicBoolean(false) }
    var provider by remember { mutableStateOf<ProcessCameraProvider?>(null) }

    DisposableEffect(Unit) {
        onDispose {
            provider?.unbindAll()
            executor.shutdown()
        }
    }

    AndroidView(
        modifier = Modifier.fillMaxSize(),
        factory = { ctx ->
            val preview = PreviewView(ctx).apply {
                scaleType = PreviewView.ScaleType.FILL_CENTER
            }
            val future = ProcessCameraProvider.getInstance(ctx)
            future.addListener({
                val cameraProvider = future.get()
                provider = cameraProvider

                val analysis = ImageAnalysis.Builder()
                    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                    .build()
                val reader = MultiFormatReader().apply {
                    setHints(mapOf(DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE)))
                }
                val main = ContextCompat.getMainExecutor(ctx)
                analysis.setAnalyzer(executor) { proxy ->
                    try {
                        if (handled.get()) return@setAnalyzer
                        val text = decodeQr(proxy, reader) ?: return@setAnalyzer
                        if (!text.startsWith("gomote://pair")) {
                            if (handled.compareAndSet(false, true)) {
                                main.execute { onProblem("That QR is not a GoMote pairing code.") }
                            }
                            return@setAnalyzer
                        }
                        if (handled.compareAndSet(false, true)) {
                            main.execute { onLink(text) }
                        }
                    } finally {
                        proxy.close()
                    }
                }

                cameraProvider.unbindAll()
                runCatching {
                    cameraProvider.bindToLifecycle(
                        lifecycleOwner,
                        CameraSelector.DEFAULT_BACK_CAMERA,
                        Preview.Builder().build().also { it.setSurfaceProvider(preview.surfaceProvider) },
                        analysis,
                    )
                }.onFailure {
                    main.execute { onProblem("Camera unavailable on this device. Paste the link instead.") }
                }
            }, ContextCompat.getMainExecutor(ctx))
            preview
        },
    )
}

/** Decodes a QR from the Y plane, honouring row stride padding. */
private fun decodeQr(proxy: ImageProxy, reader: MultiFormatReader): String? {
    val plane = proxy.planes.firstOrNull() ?: return null
    val width = proxy.width
    val height = proxy.height
    val data = ByteArray(width * height)
    val buffer = plane.buffer
    var out = 0
    for (row in 0 until height) {
        val start = row * plane.rowStride
        for (col in 0 until width) {
            val index = start + col * plane.pixelStride
            if (index < buffer.limit()) {
                data[out] = buffer.get(index)
            }
            out++
        }
    }
    val source = PlanarYUVLuminanceSource(data, width, height, 0, 0, width, height, false)
    return runCatching { reader.decode(BinaryBitmap(HybridBinarizer(source))).text }.getOrNull()
}
