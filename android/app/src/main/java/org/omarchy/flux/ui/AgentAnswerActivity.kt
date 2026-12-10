package org.omarchy.flux.ui

import android.app.KeyguardManager
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.text.font.FontWeight
import androidx.core.app.RemoteInput
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import org.omarchy.flux.core.AgentDialog
import org.omarchy.flux.core.AgentDialogs
import org.omarchy.flux.core.ANSWER_SDK
import org.omarchy.flux.core.AgentStatus
import org.omarchy.flux.core.FluxCore
import org.omarchy.flux.core.HerdrSync
import org.omarchy.flux.core.QuestionChanged
import org.omarchy.flux.core.changedQuestion
import org.omarchy.flux.core.replyMatches
import org.omarchy.flux.service.FluxService

/**
 * Answers an agent from its notification: no UI. A choice action or Reply
 * starts it. From Android 12, Android asks for the unlock before it starts.
 * When the device is still locked, it asks Android to dismiss the lock screen
 * and sends only after the dismiss succeeds. When the dismiss fails or the
 * user cancels it, it sends nothing and opens the thread. It reads the pane again and sends only when the dialog is still the one
 * of the notification. Else it sends nothing and opens the thread, with the
 * line that says the question changed. It uses Theme.Flux.Invisible, as
 * [ClipboardSendActivity] does.
 */
class AgentAnswerActivity : ComponentActivity() {
    private var started = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        FluxCore.init(this)
        FluxService.start(this)
        // A recreation must not send a second answer.
        if (savedInstanceState != null || started) {
            finish()
            return
        }
        started = true
        val device = intent.getStringExtra(EXTRA_DEVICE).orEmpty()
        val pane = intent.getStringExtra(EXTRA_PANE).orEmpty()
        if (device.isEmpty() || !PANE_ID.matches(pane)) {
            finish()
            return
        }
        // Only SystemUI enforces the unlock of the action. A caller that skips it meets the lock screen here.
        val keyguard = getSystemService(KeyguardManager::class.java)
        if (keyguard == null || keyguard.isDeviceLocked) {
            if (keyguard == null) {
                openThread(device, pane, changed = false)
                return
            }
            keyguard.requestDismissKeyguard(this, object : KeyguardManager.KeyguardDismissCallback() {
                override fun onDismissSucceeded() = proceed(device, pane)
                override fun onDismissCancelled() = openThread(device, pane, changed = false)
                override fun onDismissError() = openThread(device, pane, changed = false)
            })
            return
        }
        proceed(device, pane)
    }

    /** The claim of this answer on its dialog (see [AgentDialogs.claim]), or null. */
    @Volatile
    private var claim: Long? = null

    private fun proceed(device: String, pane: String) {
        val choice = intent.getStringExtra(EXTRA_CHOICE).orEmpty()
        val dialog = intent.getStringExtra(EXTRA_DIALOG).orEmpty()
        val text = RemoteInput.getResultsFromIntent(intent)?.getCharSequence(KEY_TEXT)?.toString()?.trim()
        // A Reply with an empty field sends nothing.
        if (choice.isEmpty() && text != null && text.isEmpty()) {
            finish()
            return
        }
        // One answer per dialog: a second tap while an answer runs, or after one was sent, opens the thread.
        val token = AgentDialogs.claim(device, pane, dialog)
        if (token == null) {
            openThread(device, pane, changed = false)
            return
        }
        claim = token
        answer(device, pane, choice, dialog, text)
    }

    /** True when the agent still waits and the computer accepts input from this phone. */
    private fun ready(device: String, pane: String): Boolean = FluxCore.locked {
        val d = FluxCore.device(device)
        d?.herdr?.control == true && d.herdr?.agent(pane)?.status == AgentStatus.Blocked
    }

    /**
     * True when the phone was locked again before the send, or when this
     * answer lost its claim because the agent stopped waiting during the
     * read. Then Flux sends nothing.
     */
    private fun mustStop(): Boolean {
        val token = claim
        if (token == null || !AgentDialogs.holds(token)) return true
        return android.os.Build.VERSION.SDK_INT >= ANSWER_SDK &&
            getSystemService(KeyguardManager::class.java)?.isDeviceLocked != false
    }

    private fun answer(device: String, pane: String, choice: String, dialogId: String, text: String?) {
        if (!ready(device, pane)) {
            openThread(device, pane, changed = false)
            return
        }
        if (choice.isNotEmpty()) {
            AgentDialogs.verify(
                FluxCore, device, pane, dialogId,
                onSame = { d -> sendChoice(device, pane, choice, dialogId, d) },
                onChanged = { d -> openThread(device, pane, changed = changedQuestion(d, dialogId, ready(device, pane))) },
            )
        } else if (text != null) {
            AgentDialogs.peek(FluxCore, device, pane) { d ->
                val ok = ready(device, pane)
                // Reply sends only while the dialog is the one of the notification.
                if (!replyMatches(d, dialogId) || !ok) {
                    openThread(device, pane, changed = changedQuestion(d, dialogId, ok))
                } else if (mustStop()) {
                    stop()
                } else {
                    HerdrSync.sendPrompt(FluxCore, device, pane, text, answer = true)
                    done(device, pane)
                }
            }
        } else {
            openThread(device, pane, changed = false)
        }
    }

    private fun sendChoice(device: String, pane: String, choice: String, dialogId: String, d: AgentDialog) {
        val c = d.choices.firstOrNull { it.key == choice }
        val ok = ready(device, pane)
        if (c == null || !ok) {
            openThread(device, pane, changed = changedQuestion(d, dialogId, ok))
            return
        }
        if (mustStop()) {
            stop()
            return
        }
        HerdrSync.sendKeys(FluxCore, device, pane, c.keys)
        done(device, pane)
    }

    /**
     * Ends after a send. The answer keeps its claim, and the notification
     * stays until the agent stops waiting. A send that failed at once opens
     * the thread and gives the claim back.
     */
    private fun done(device: String, pane: String) {
        val failed = FluxCore.locked { FluxCore.device(device)?.herdrReply?.let { !it.sending && it.error != null } == true }
        if (failed) {
            openThread(device, pane, changed = false)
            return
        }
        runOnUiThread { finish() }
    }

    /** Ends without a send: gives the claim back. */
    private fun stop() {
        release()
        runOnUiThread { finish() }
    }

    private fun release() {
        claim?.let(AgentDialogs::release)
        claim = null
    }

    private fun openThread(device: String, pane: String, changed: Boolean) {
        // Nothing was sent: the claim goes back, and the notification stays until the agent stops waiting.
        release()
        val open = Intent(this, MainActivity::class.java)
            .setAction(MainActivity.ACTION_OPEN_AGENT)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra(MainActivity.EXTRA_DEVICE, device)
            .putExtra(MainActivity.EXTRA_PANE, pane)
            .putExtra(MainActivity.EXTRA_CHANGED, changed)
        runOnUiThread {
            startActivity(open)
            finish()
        }
    }

    companion object {
        const val EXTRA_DEVICE = "flux.answer.device"
        const val EXTRA_PANE = "flux.answer.pane"
        const val EXTRA_CHOICE = "flux.answer.choice"
        const val EXTRA_DIALOG = "flux.answer.dialog"

        /** The key of the RemoteInput of Reply. */
        const val KEY_TEXT = "flux.answer.text"

        private val PANE_ID = Regex("^[A-Za-z0-9_.:-]{1,64}$")
    }
}

/**
 * The line that the dock of an agent thread shows after a notification
 * answer found a new question: "The question changed. Pick again." It goes
 * when the thread closes.
 */
@Composable
internal fun QuestionChangedNote(deviceId: String, pane: String) {
    val shown by QuestionChanged.flow.collectAsStateWithLifecycle()
    DisposableEffect(deviceId, pane) { onDispose { QuestionChanged.clear(deviceId, pane) } }
    if (!QuestionChanged.isShown(shown, deviceId, pane)) return
    val shape = RoundedCornerShape(16.dp)
    Box(Modifier.fillMaxWidth().background(Tn.bg, shape).border(BorderStroke(1.dp, Tn.lineHi), shape).padding(horizontal = 16.dp, vertical = 14.dp)) {
        T("The question changed. Pick again.", size = 15, weight = FontWeight.SemiBold, color = Tn.text)
    }
}
