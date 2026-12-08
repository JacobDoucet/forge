import com.forge.readfixture.api.ApiError
import com.forge.readfixture.api.DirectoryRecordApiClient
import com.forge.readfixture.api.SearchDirectoryRecordsParams
import com.forge.readfixture.api.SearchWorkRecordsParams
import com.forge.readfixture.api.SelectManyResponse
import com.forge.readfixture.api.WorkRecordApiClient
import com.forge.readfixture.model.DirectoryRecordSearchQuery
import com.forge.readfixture.model.DirectoryRecordSortParams
import com.forge.readfixture.model.DirectoryRecordWithRefsProjection
import com.forge.readfixture.model.WorkRecordSearchQuery
import com.forge.readfixture.model.WorkRecordSortParams
import com.forge.readfixture.model.WorkRecordWithRefs
import com.forge.readfixture.model.WorkRecordWithRefsProjection
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.LinkedBlockingQueue
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull

class ReadWireTest {
    private data class Request(val path: String, val method: String, val body: String)

    private val first = "000000000000000000000001"
    private val second = "000000000000000000000002"
    private val foreign = "000000000000000000000003"

    @Test
    fun generatedReadClientsUseTheHttpContract() = runBlocking {
        val requests = LinkedBlockingQueue<Request>()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/") { exchange ->
            try {
                val path = exchange.requestURI.path
                val body = exchange.requestBody.bufferedReader().use { it.readText() }
                requests.add(Request(path, exchange.requestMethod, body))
                val model = if (path.startsWith("/work/")) "workRecord" else "directoryRecord"
                val firstRecord = """{"$model":{"id":"$first","label":"alpha-a"}}"""
                val secondRecord = """{"$model":{"id":"$second","label":"alpha-b"}}"""
                val (status, response) = when {
                    path.endsWith("/search") && body.contains("secretEq") -> 401 to "UNAUTHORIZED\n"
                    path.endsWith("/search") -> 200 to """{"data":[$firstRecord],"total":2,"skip":1,"metadata":{}}"""
                    path.endsWith("/id/$first") -> 200 to firstRecord
                    path.endsWith("/label/alpha-b") -> 200 to secondRecord
                    else -> 404 to "NOT_FOUND\n"
                }
                val bytes = response.toByteArray(Charsets.UTF_8)
                exchange.responseHeaders.set("Content-Type", if (status == 200) "application/json" else "text/plain")
                exchange.sendResponseHeaders(status, bytes.size.toLong())
                exchange.responseBody.write(bytes)
            } finally {
                exchange.close()
            }
        }
        server.start()
        try {
            val baseUrl = "http://127.0.0.1:${server.address.port}"
            val work = WorkRecordApiClient(baseUrl)
            val directory = DirectoryRecordApiClient(baseUrl)
            val workProjection = WorkRecordWithRefsProjection(id = true, label = true, secret = true)
            val directoryProjection = DirectoryRecordWithRefsProjection(id = true, label = true, secret = true)
            val labels = listOf("alpha-a", "alpha-b", "foreign")

            val workPage = work.searchWorkRecords(SearchWorkRecordsParams(
                query = WorkRecordSearchQuery(labelIn = labels),
                sort = WorkRecordSortParams(label = -1),
                projection = workProjection,
                limit = 1,
                skip = 1,
            ))
            val directoryPage = directory.searchDirectoryRecords(SearchDirectoryRecordsParams(
                query = DirectoryRecordSearchQuery(labelIn = labels),
                sort = DirectoryRecordSortParams(label = -1),
                projection = directoryProjection,
                limit = 1,
                skip = 1,
            ))
            assertEquals(2, workPage.count)
            assertEquals(2, directoryPage.count)
            assertEquals(1, workPage.skip)
            assertEquals(1, directoryPage.skip)
            assertEquals(first, workPage.data.single().workRecord.id)
            assertEquals(first, directoryPage.data.single().directoryRecord.id)
            val expectedSearch = """{"query":{"labelIn":["alpha-a","alpha-b","foreign"]},"sort":{"label":-1},"projection":{"id":true,"label":true,"secret":true},"limit":1,"skip":1}"""
            assertRequest(requests.poll(), "/work/search", expectedSearch)
            assertRequest(requests.poll(), "/directory/search", expectedSearch)

            val selected = work.selectWorkRecordById(WorkRecordApiClient.SelectWorkRecordByIdParams(first, workProjection))
            assertEquals(first, selected.workRecord.id)
            assertEquals("alpha-a", selected.workRecord.label)
            val unique = directory.selectDirectoryRecordByByLabel(
                DirectoryRecordApiClient.SelectDirectoryRecordByByLabelParams("alpha-b", directoryProjection),
            )
            assertEquals(second, unique.directoryRecord.id)
            val expectedLookup = """{"projection":{"id":true,"label":true,"secret":true}}"""
            assertRequest(requests.poll(), "/work/id/$first", expectedLookup)
            assertRequest(requests.poll(), "/directory/label/alpha-b", expectedLookup)

            val missing = assertFailsWith<ApiError> {
                work.selectWorkRecordById(WorkRecordApiClient.SelectWorkRecordByIdParams(foreign))
            }
            assertEquals("NOT_FOUND", missing.message?.trim())
            assertRequest(requests.poll(), "/work/id/$foreign", "{}")
            val denied = assertFailsWith<ApiError> {
                work.searchWorkRecords(SearchWorkRecordsParams(query = WorkRecordSearchQuery(secretEq = "hidden")))
            }
            assertEquals("UNAUTHORIZED", denied.message?.trim())
            assertRequest(requests.poll(), "/work/search", """{"query":{"secretEq":"hidden"}}""")
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun existingCountPayloadRemainsReadable() {
        val response = Json.decodeFromString<SelectManyResponse<WorkRecordWithRefs>>("""{"data":[],"count":3}""")
        assertEquals(3, response.count)
        assertEquals(
            Json.parseToJsonElement("""{"data":[],"count":3}"""),
            Json.parseToJsonElement(Json.encodeToString(response)),
        )
    }

    private fun assertRequest(request: Request?, path: String, body: String) {
        val recorded = assertNotNull(request)
        assertEquals(path, recorded.path)
        assertEquals("POST", recorded.method)
        assertEquals(Json.parseToJsonElement(body), Json.parseToJsonElement(recorded.body))
    }
}
