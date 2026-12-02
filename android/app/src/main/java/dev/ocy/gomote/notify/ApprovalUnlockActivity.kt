package dev.ocy.gomote.notify

import android.app.KeyguardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricPrompt
import androidx.core.content.ContextCompat
import androidx.fragment.app.FragmentActivity

/** Transparent trampoline that requires device unlock before forwarding an approval action. */
class ApprovalUnlockActivity : FragmentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val forward = intent?.getParcelableExtra<Intent>(EXTRA_FORWARD)
        if (forward == null) {
            finish()
            return
        }
        val executor = ContextCompat.getMainExecutor(this)
        val prompt = BiometricPrompt(this, executor, object : BiometricPrompt.AuthenticationCallback() {
            override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                sendBroadcast(forward)
                finish()
            }

            override fun onAuthenticationError(errorCode: Int, errString: CharSequence) {
                finish()
            }

            override fun onAuthenticationFailed() {
                // Let BiometricPrompt show its own retry UI.
            }
        })
        val info = BiometricPrompt.PromptInfo.Builder()
            .setTitle("Approve Claude action")
            .setSubtitle("Unlock to send this answer")
            .setAllowedAuthenticators(
                BiometricManager.Authenticators.BIOMETRIC_STRONG or
                    BiometricManager.Authenticators.BIOMETRIC_WEAK or
                    BiometricManager.Authenticators.DEVICE_CREDENTIAL,
            )
            .build()
        prompt.authenticate(info)
    }

    companion object {
        private const val EXTRA_FORWARD = "forward"

        fun wrap(context: Context, forward: Intent): Intent =
            Intent(context, ApprovalUnlockActivity::class.java).apply {
                putExtra(EXTRA_FORWARD, forward)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_NO_ANIMATION)
            }
    }
}
