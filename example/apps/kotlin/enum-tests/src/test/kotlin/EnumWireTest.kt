import com.forge.fixture.model.StringStatus
import com.forge.fixture.model.IntStatus
import com.forge.fixture.model.Int32Status
import com.forge.fixture.model.Int64Status
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.encodeToString
import kotlinx.serialization.decodeFromString
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class EnumWireTest {
    @Test
    fun stringRoundTrip() {
        assertEquals("\"pending\"", Json.encodeToString(StringStatus.Pending))
        assertEquals(StringStatus.Committed, Json.decodeFromString<StringStatus>("\"committed\""))
        assertFailsWith<SerializationException> { Json.decodeFromString<StringStatus>("\"unknown\"") }
    }

    @Test
    fun numericRoundTrip() {
        assertEquals("-1", Json.encodeToString(IntStatus.Unknown))
        assertEquals(IntStatus.Active, Json.decodeFromString<IntStatus>("42"))
        assertEquals("42", Json.encodeToString(Int32Status.Active))
        assertEquals(Int32Status.Active, Json.decodeFromString<Int32Status>("42"))
        assertFailsWith<SerializationException> { Json.decodeFromString<IntStatus>("99") }
    }

    @Test
    fun longRoundTrip() {
        assertEquals("4294967296", Json.encodeToString(Int64Status.Large))
        assertEquals(Int64Status.Large, Json.decodeFromString<Int64Status>("4294967296"))
        assertEquals("-9223372036854775808", Json.encodeToString(Int64Status.Minimum))
        assertEquals(Int64Status.Minimum, Json.decodeFromString<Int64Status>("-9223372036854775808"))
        assertEquals("9223372036854775807", Json.encodeToString(Int64Status.Maximum))
        assertEquals(Int64Status.Maximum, Json.decodeFromString<Int64Status>("9223372036854775807"))
    }
}
