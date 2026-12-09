import com.forge.readfixture.api.ApiError
import com.forge.readfixture.api.AuditRecordApiClient
import com.forge.readfixture.api.SearchAuditRecordsParams
import com.forge.readfixture.model.AuditRecordSearchQuery
import com.forge.readfixture.model.AuditRecordWithRefsProjection
import kotlinx.coroutines.runBlocking
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

fun main(args: Array<String>) = runBlocking {
    val baseUrl = args.single()
    checkReadClients(baseUrl)
    checkAuditReadClient(baseUrl)
    println("Mixed Kotlin clients passed over HTTP")
}

private suspend fun checkAuditReadClient(baseUrl: String) {
    val audit = AuditRecordApiClient(baseUrl)
    val projection = AuditRecordWithRefsProjection(id = true, tags = true, samples = true)
    val populated = "000000000000000000000004"
    val kept = listOf("kept", "", "kept")
    val page = audit.searchAuditRecords(SearchAuditRecordsParams(
        query = AuditRecordSearchQuery(tagsEq = "kept"),
        projection = projection,
        limit = 1,
    ))
    assertEquals(1, page.count)
    assertEquals(0, page.skip)
    assertEquals(populated, page.data.single().auditRecord.id)
    assertEquals(kept, page.data.single().auditRecord.tags)
    assertNull(page.data.single().auditRecord.samples)

    for ((id, tags) in listOf(
        "000000000000000000000001" to emptyList(),
        "000000000000000000000002" to emptyList(),
        populated to kept,
    )) {
        val selected = audit.selectAuditRecordById(AuditRecordApiClient.SelectAuditRecordByIdParams(id, projection))
        assertEquals(id, selected.auditRecord.id)
        assertEquals(tags, selected.auditRecord.tags)
        assertNull(selected.auditRecord.samples)
    }
    val unselected = audit.selectAuditRecordById(
        AuditRecordApiClient.SelectAuditRecordByIdParams(populated, AuditRecordWithRefsProjection(id = true)),
    )
    assertNull(unselected.auditRecord.tags)

    val denied = assertFailsWith<ApiError> {
        audit.searchAuditRecords(SearchAuditRecordsParams(query = AuditRecordSearchQuery(samplesEq = 7L)))
    }
    assertEquals("UNAUTHORIZED", denied.message?.trim())
}
