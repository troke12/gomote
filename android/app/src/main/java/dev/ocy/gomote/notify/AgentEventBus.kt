package dev.ocy.gomote.notify

import dev.ocy.gomote.model.AgentEvent
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow

/**
 * In-process event stream.
 *
 * The background service owns the WebSocket to every agent, so it is the
 * only place that sees every event. It republishes them here, which lets
 * open screens (inbox, session list, terminal banner) react immediately
 * instead of polling the REST API.
 */
object AgentEventBus {

    private val _events = MutableSharedFlow<AgentEvent>(
        replay = 0,
        extraBufferCapacity = 64,
    )

    /** Events from every agent, in arrival order. */
    val events: SharedFlow<AgentEvent> = _events

    /** Publishes an event; never blocks the caller. */
    fun publish(event: AgentEvent) {
        _events.tryEmit(event)
    }
}
