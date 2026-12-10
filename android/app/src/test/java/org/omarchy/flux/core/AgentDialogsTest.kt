package org.omarchy.flux.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AgentDialogsTest {
    /** A fake app: it records the reads and runs the timers by hand. */
    private class Io : DialogIo {
        var open = false
        var reading = false
        var reachable = true
        var clock = 0L
        var view = "ansi"
        var requests = 0L
        val sends = ArrayList<String>()
        val screenReads = ArrayList<String>()
        val timers = ArrayList<() -> Unit>()

        override fun screenOpen(deviceId: String, pane: String) = open
        override fun screenReading(deviceId: String, pane: String) = reading
        var screenRequests = 6L

        override fun readScreen(deviceId: String, pane: String, register: (Long) -> Unit): Boolean {
            screenReads += pane
            register(++screenRequests)
            return reachable
        }

        override fun send(deviceId: String, pane: String, register: (Long) -> Unit): Boolean {
            val r = ++requests
            register(r)
            sends += pane
            return reachable
        }

        override fun now() = 1_000L
        override fun elapsed() = clock
        override fun screenView(deviceId: String, pane: String) = view
        override fun later(ms: Long, task: () -> Unit) {
            timers += task
        }

        override fun post(task: () -> Unit) = task()
    }

    private val three = "Bash command\n\n   bin/migrate --apply\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. Yes, always\n   3. No\n"
    private val changed = "Bash command\n\n   bin/migrate --rollback\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n"

    private fun out(text: String, request: Long? = null, pane: String = "w2:p1") =
        HerdrOutput(pane, loading = false, lines = termLines(text), request = request)

    @Test
    fun parsesTheQuestionTheChoicesAndAnId() {
        val d = parseDialog(out(three), 5)!!
        assertEquals("Do you want to proceed?", d.question)
        assertEquals(listOf("Yes", "Yes, always", "No"), d.choices.map { it.label })
        assertEquals(16, d.id.length)
        assertEquals(d.id, parseDialog(out(three), 9)!!.id)
        assertNotEquals(d.id, parseDialog(out(changed), 9)!!.id)
        assertNull(parseDialog(out(three).copy(error = "x"), 1))
    }

    @Test
    fun aFreeTextQuestionHasNoChoices() {
        val d = parseDialog(out("I can migrate one.\n\n Which database should I migrate: staging or production?\n"), 1)!!
        assertTrue(d.choices.isEmpty())
        assertEquals("Which database should I migrate: staging or production?", d.question)
    }

    @Test
    fun readsEachPaneOnce() {
        val io = Io()
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        book.peek("d", "w2:p1") { got += it }
        assertEquals("a second call joins the read", 1, io.sends.size)
        assertTrue(book.onOutput("d", out(three, request = 1)))
        assertEquals(2, got.size)
        assertNotNull(got[0])
        assertEquals(got[0], book.latest("d", "w2:p1"))
        book.peek("d", "w2:p2") { }
        assertEquals("another pane has its own read", 2, io.sends.size)
    }

    @Test
    fun anOpenScreenSharesItsRead() {
        val io = Io().apply { open = true; reading = true }
        val book = DialogBook(io)
        var got: AgentDialog? = null
        book.peek("d", "w2:p1") { got = it }
        assertTrue("no numbered read of its own", io.sends.isEmpty())
        assertEquals("the screen reads again, also while an older read waits", listOf("w2:p1"), io.screenReads)
        assertFalse("the screen keeps the output", book.onOutput("d", out(three, request = 7)))
        book.onScreenOutput("d", out(three, request = 7), screenRequest = 7)
        assertEquals("Do you want to proceed?", got?.question)
    }

    @Test
    fun anOpenScreenWithNoReadAsksTheScreenToRead() {
        val io = Io().apply { open = true }
        DialogBook(io).peek("d", "w2:p1") { }
        assertEquals(listOf("w2:p1"), io.screenReads)
        assertTrue(io.sends.isEmpty())
    }

    @Test
    fun aPeekAnswerIsNotForTheScreen() {
        val io = Io()
        val book = DialogBook(io)
        book.peek("d", "w2:p1") { }
        assertTrue(book.onOutput("d", out(three, request = 1)))
        assertFalse("an output of another request goes to the screen", book.onOutput("d", out(three, request = 99)))
    }

    @Test
    fun sameIdSendsTheKeysOfTheNewRead() {
        val io = Io()
        val book = DialogBook(io)
        val id = parseDialog(out(three), 0)!!.id
        var same: AgentDialog? = null
        var other: AgentDialog? = null
        book.verify("d", "w2:p1", id, onSame = { same = it }, onChanged = { other = it })
        book.onOutput("d", out(three, request = 1))
        assertEquals(listOf("2"), same?.choices?.get(1)?.keys)
        assertNull(other)
    }

    @Test
    fun aChangedDialogSendsNothing() {
        val io = Io()
        val book = DialogBook(io)
        val id = parseDialog(out(three), 0)!!.id
        var same: AgentDialog? = null
        var other: AgentDialog? = null
        book.verify("d", "w2:p1", id, onSame = { same = it }, onChanged = { other = it })
        book.onOutput("d", out(changed, request = 1))
        assertNull(same)
        assertEquals(listOf("Yes", "No"), other?.choices?.map { it.label })
    }

    @Test
    fun aMenuChoiceGetsTheArrowsFromTheNewSelection() {
        // The selected choice is the one with the other background. The new read selects Allow always.
        fun menu(selected: Int): HerdrOutput {
            val bgs = listOf("44", "44", "44").toMutableList().also { it[selected] = "46" }
            val row = listOf("Allow once", "Allow always", "Reject").mapIndexed { i, t -> "\u001b[48;5;${bgs[i]}m $t \u001b[0m" }
                .joinToString("  ") + "   ⇆ select  enter confirm"
            return HerdrOutput("w2:p1", loading = false, lines = termLines("Permission required\n\n$row\n"), request = 1)
        }
        val first = parseDialog(menu(0), 0)!!
        val second = parseDialog(menu(1), 0)!!
        assertEquals(listOf("right", "enter"), first.choices[1].keys)
        assertEquals("the selection moved, so the keys differ", listOf("enter"), second.choices[1].keys)
    }

    @Test
    fun aTimeoutSendsNothing() {
        val io = Io()
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.verify("d", "w2:p1", "x", onSame = { got += it }, onChanged = { got += it })
        assertTrue(got.isEmpty())
        io.timers[0]()
        assertEquals(listOf<AgentDialog?>(null), got)
        // A late answer finds no waiting read.
        assertFalse(book.onOutput("d", out(three, request = 1)))
        io.timers[0]()
        assertEquals("a second timer call does nothing", 1, got.size)
    }

    @Test
    fun aTimerOfAnOldReadDoesNotEndANewRead() {
        val io = Io()
        val book = DialogBook(io)
        book.peek("d", "w2:p1") { }
        book.onOutput("d", out(three, request = 1))
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        io.timers[0]()
        assertTrue(got.isEmpty())
    }

    @Test
    fun anUnreachableComputerGivesNull() {
        val io = Io().apply { reachable = false }
        var called = false
        var got: AgentDialog? = parseDialog(out(three), 0)
        DialogBook(io).peek("d", "w2:p1") { called = true; got = it }
        assertTrue(called)
        assertNull(got)
    }

    @Test
    fun anAnswerWithoutTheRequestNumberIsNotUsed() {
        val io = Io()
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        assertFalse("an older fluxd's output cannot check a question", book.onOutput("d", out(three, request = null)))
        assertTrue(got.isEmpty())
        io.timers[0]()
        assertEquals(listOf<AgentDialog?>(null), got)
    }

    @Test
    fun aLateAnswerBeforeTheTimerSendsNothing() {
        val io = Io()
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        io.clock = DIALOG_READ_TIMEOUT_MS + 1
        // The timer has not run, but the answer came after the time limit.
        assertTrue(book.onOutput("d", out(three, request = 1)))
        assertEquals(listOf<AgentDialog?>(null), got)
    }

    @Test
    fun anAnswerAtTheTimeLimitCounts() {
        val io = Io()
        val book = DialogBook(io)
        var got: AgentDialog? = null
        book.peek("d", "w2:p1") { got = it }
        io.clock = DIALOG_READ_TIMEOUT_MS
        book.onOutput("d", out(three, request = 1))
        assertNotNull(got)
    }

    @Test
    fun anUnnumberedScreenOutputLeavesTheWaitPending() {
        val io = Io().apply { open = true; reading = true }
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        book.onScreenOutput("d", out(three, request = null), screenRequest = 7)
        book.onScreenOutput("d", out(three, request = 6), screenRequest = 7)
        assertTrue("an output without the screen's number does not settle the wait", got.isEmpty())
        book.onScreenOutput("d", out(three, request = 7), screenRequest = 7)
        assertEquals(1, got.size)
        assertNotNull(got[0])
    }

    @Test
    fun aDiffScreenGivesNoDialog() {
        // The screen asks for the review diff, while its output on display is still the terminal.
        val io = Io().apply { open = true; reading = true; view = "diff" }
        var called = false
        var got: AgentDialog? = parseDialog(out(three), 0)
        DialogBook(io).peek("d", "w2:p1") { called = true; got = it }
        assertTrue(called)
        assertNull(got)
        assertTrue(io.sends.isEmpty() && io.screenReads.isEmpty())
    }

    @Test
    fun aDiffOutputOfTheScreenGivesNull() {
        val io = Io().apply { open = true; reading = true }
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        book.onScreenOutput("d", out(three, request = 7).copy(view = "diff"), screenRequest = 7)
        assertEquals(listOf<AgentDialog?>(null), got)
    }

    @Test
    fun aSecondClaimOfTheSameDialogFails() {
        val book = DialogBook(Io())
        assertNotNull(book.claim("d", "w2:p1", "a"))
        assertNull("a second tap cannot answer the same dialog", book.claim("d", "w2:p1", "a"))
        assertNotNull("another dialog has its own claim", book.claim("d", "w2:p1", "b"))
        assertNotNull("another pane has its own claim", book.claim("d", "w2:p2", "a"))
    }

    @Test
    fun aReleasedClaimCanBeClaimedAgain() {
        val book = DialogBook(Io())
        val token = book.claim("d", "w2:p1", "a")!!
        book.release(token)
        assertNotNull(book.claim("d", "w2:p1", "a"))
    }

    @Test
    fun aReleaseOfAnotherTokenKeepsTheClaim() {
        val book = DialogBook(Io())
        val first = book.claim("d", "w2:p1", "a")!!
        val other = book.claim("d", "w2:p1", "b")!!
        book.release(other)
        book.release(first + other + 100)
        assertNull(book.claim("d", "w2:p1", "a"))
    }

    @Test
    fun forgetDropsTheClaimsOfThePane() {
        val book = DialogBook(Io())
        book.claim("d", "w2:p1", "a")!!
        book.claim("d", "w2:p2", "a")!!
        book.forget("d", "w2:p1")
        assertNotNull(book.claim("d", "w2:p1", "a"))
        assertNull("the other pane keeps its claim", book.claim("d", "w2:p2", "a"))
    }

    @Test
    fun forgetEndsAClaimThatWaitsForItsRead() {
        val book = DialogBook(Io())
        val token = book.claim("d", "w2:p1", "a")!!
        assertTrue(book.holds(token))
        book.forget("d", "w2:p1")
        assertFalse("the agent stopped waiting during the read", book.holds(token))
        val again = book.claim("d", "w2:p1", "a")!!
        assertFalse("a new claim does not revive the old one", book.holds(token))
        assertTrue(book.holds(again))
    }

    @Test
    fun aStaleQuestionOnScreenDoesNotMatchANewPrompt() {
        val asked = "Which database should I migrate?\n\n staging\n"
        val next = "Which database should I migrate?\n\n staging\n\nMigrated staging.\nEnter the release name\n"
        val first = parseDialog(out(asked), 0)!!
        val second = parseDialog(out(next), 0)!!
        assertEquals("the earlier question is still the question line", first.question, second.question)
        assertNotEquals("the new prompt below it changes the ID", first.id, second.id)
    }

    @Test
    fun anOlderScreenReadDoesNotSettleTheWait() {
        // The screen read of this wait is number 7. Number 6 was in flight before.
        val io = Io().apply { open = true; reading = true }
        val book = DialogBook(io)
        val got = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { got += it }
        book.onScreenOutput("d", out(three, request = 6), screenRequest = 6)
        assertTrue("the answer of an older screen read does not count", got.isEmpty())
        book.onScreenOutput("d", out(three, request = 7), screenRequest = 7)
        assertEquals(1, got.size)
        assertNotNull(got[0])
    }

    @Test
    fun forgetEndsTheReadInFlight() {
        val io = Io()
        val book = DialogBook(io)
        val first = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { first += it }
        book.forget("d", "w2:p1")
        assertEquals("the read of the question that ended gives no dialog", listOf<AgentDialog?>(null), first)
        val second = ArrayList<AgentDialog?>()
        book.peek("d", "w2:p1") { second += it }
        assertEquals("a tap after forget starts its own read", 2, io.sends.size)
        assertFalse("the answer of the old read is not used", book.onOutput("d", out(three, request = 1)))
        assertTrue(second.isEmpty())
        assertTrue(book.onOutput("d", out(three, request = 2)))
        assertNotNull(second[0])
    }
}
