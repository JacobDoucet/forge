import com.forge.readfixture.api.ApiError
import com.forge.readfixture.api.AuditRecordApiClient
import com.forge.readfixture.api.ProfileRecordApiClient
import com.forge.readfixture.api.RequestInterceptor
import com.forge.readfixture.api.RequestTransport
import com.forge.readfixture.api.SearchAuditRecordsParams
import com.forge.readfixture.api.SearchProfileRecordsParams
import com.forge.readfixture.api.TransportResponse
import com.forge.readfixture.api.WorkRecordApiClient
import com.forge.readfixture.model.AuditRecord
import com.forge.readfixture.model.AuditRecordSearchQuery
import com.forge.readfixture.model.AuditRecordWithRefsProjection
import com.forge.readfixture.model.ProfileRecord
import com.forge.readfixture.model.ProfileRecordSearchQuery
import com.forge.readfixture.model.ProfileRecordWithRefsProjection
import com.forge.readfixture.model.WorkRecord
import java.net.HttpURLConnection
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import kotlinx.coroutines.runBlocking
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull

private const val fixtureAuthorization = "Bearer forge-kotlin-fixture"

fun main(args: Array<String>) = runBlocking {
    val baseUrl = args.single()
    checkReadClients(baseUrl)
    checkAuditReadClient(baseUrl)
    checkProfileReadClient(baseUrl)
    val auditId = checkAuditCreate(baseUrl)
    checkAuditPatch(baseUrl, auditId)
    val profileId = checkProfileWrite(baseUrl)
    checkCollectionDelete(baseUrl, auditId, profileId)
    val created = checkScalarCreate(baseUrl)
    checkScalarPatch(baseUrl, created)
    checkScalarDelete(baseUrl, created)
    println("Mixed Kotlin clients passed over HTTP")
}

private suspend fun checkAuditCreate(baseUrl: String): String {
    val audit = AuditRecordApiClient(baseUrl)
    val tags = listOf("kotlin-array", "", "kotlin-array")
    val data = AuditRecord(label = "kotlin-array-created", tenantId = "alpha", tags = tags, samples = listOf(7L))
    val response = audit.createAuditRecord(AuditRecordApiClient.SaveAuditRecordParams(data))
    val id = assertNotNull(response.data.id)
    assertEquals(24, id.length)
    assertEquals(tags, response.data.tags)
    assertEquals("worker:mixed-fixture", response.data.created?.actorId)
    assertNull(response.data.samples)

    val projection = AuditRecordWithRefsProjection(id = true, tags = true, samples = true)
    val selected = audit.selectAuditRecordById(AuditRecordApiClient.SelectAuditRecordByIdParams(id, projection))
    assertEquals(tags, selected.auditRecord.tags)
    assertNull(selected.auditRecord.samples)
    println("Mixed Kotlin native-array Create passed over HTTP")
    return id
}

private suspend fun checkAuditPatch(baseUrl: String, id: String) {
    val audit = AuditRecordApiClient.withTransport(baseUrl, patchTransport(fixtureAuthorization))
    val tags = listOf("kotlin-array-patched", "", "kotlin-array-patched")
    val data = AuditRecord(id = id, tags = tags)
    val params = AuditRecordApiClient.SaveAuditRecordParams(data)
    val response = audit.updateAuditRecord(params)
    assertEquals(id, response.data.id)
    assertEquals(tags, response.data.tags)
    assertEquals("worker:mixed-fixture", response.data.updated?.actorId)
    assertNull(response.data.tenantId)
    assertNull(audit.updateAuditRecord(params).data.updated)

    val selected = AuditRecordApiClient(baseUrl).selectAuditRecordById(AuditRecordApiClient.SelectAuditRecordByIdParams(id))
    assertEquals(tags, selected.auditRecord.tags)
    assertEquals("alpha", selected.auditRecord.tenantId)
    assertNull(selected.auditRecord.samples)
    println("Mixed Kotlin native-array PATCH passed over HTTP")
}

private suspend fun checkScalarCreate(baseUrl: String): String {
    val interceptor = object : RequestInterceptor {
        override fun intercept(request: HttpURLConnection) {
            assertEquals("POST", request.requestMethod)
            request.setRequestProperty("Authorization", fixtureAuthorization)
        }
    }
    val work = WorkRecordApiClient(baseUrl, requestInterceptors = listOf(interceptor))
    val data = WorkRecord(label = "kotlin-created", tenantId = "alpha", secret = "private")
    val response = work.createWorkRecord(WorkRecordApiClient.SaveWorkRecordParams(data))
    val id = assertNotNull(response.data.id)
    assertEquals(24, id.length)
    assertEquals(data.label, response.data.label)
    assertEquals(data.tenantId, response.data.tenantId)
    assertEquals("worker:mixed-fixture", response.data.created?.actorId)
    assertNull(response.data.secret)

    val denied = assertFailsWith<ApiError> {
        work.createWorkRecord(WorkRecordApiClient.SaveWorkRecordParams(WorkRecord(label = "outside scope", tenantId = "beta")))
    }
    assertEquals("UNAUTHORIZED", denied.message?.trim())
    return id
}

private suspend fun checkProfileWrite(baseUrl: String): String {
    val profiles = ProfileRecordApiClient(baseUrl)
    val labels = mapOf("literal.key" to "", "\$literal" to "kept")
    val data = ProfileRecord(label = "kotlin-map-created", tenantId = "alpha", labels = labels, counts = mapOf("hidden" to 7L))
    val created = profiles.createProfileRecord(ProfileRecordApiClient.SaveProfileRecordParams(data))
    val id = assertNotNull(created.data.id)
    assertEquals(24, id.length)
    assertEquals(labels, created.data.labels)
    assertEquals("worker:mixed-fixture", created.data.created?.actorId)
    assertNull(created.data.counts)

    val patched = ProfileRecordApiClient.withTransport(baseUrl, patchTransport(fixtureAuthorization))
    val replacement = mapOf("substitute.key" to "value", "\$next" to "")
    val params = ProfileRecordApiClient.SaveProfileRecordParams(ProfileRecord(id = id, labels = replacement))
    val result = patched.updateProfileRecord(params)
    assertEquals(id, result.data.id)
    assertEquals(replacement, result.data.labels)
    assertEquals("worker:mixed-fixture", result.data.updated?.actorId)
    assertNull(patched.updateProfileRecord(params).data.updated)
    val projection = ProfileRecordWithRefsProjection(id = true, labels = true, counts = true)
    val selected = profiles.selectProfileRecordById(ProfileRecordApiClient.SelectProfileRecordByIdParams(id, projection))
    assertEquals(replacement, selected.profileRecord.labels)
    assertNull(selected.profileRecord.counts)
    println("Mixed Kotlin scalar-map Create and PATCH passed over HTTP")
    return id
}

private suspend fun checkCollectionDelete(baseUrl: String, auditId: String, profileId: String) {
    val audit = AuditRecordApiClient(baseUrl)
    audit.deleteAuditRecord(AuditRecordApiClient.DeleteAuditRecordParams(auditId))
    val absentAudit = assertFailsWith<ApiError> {
        audit.selectAuditRecordById(AuditRecordApiClient.SelectAuditRecordByIdParams(auditId))
    }
    assertEquals("NOT_FOUND", absentAudit.message?.trim())

    val profiles = ProfileRecordApiClient(baseUrl)
    profiles.deleteProfileRecord(ProfileRecordApiClient.DeleteProfileRecordParams(profileId))
    val absentProfile = assertFailsWith<ApiError> {
        profiles.selectProfileRecordById(ProfileRecordApiClient.SelectProfileRecordByIdParams(profileId))
    }
    assertEquals("NOT_FOUND", absentProfile.message?.trim())
    println("Mixed Kotlin collection DELETE passed over HTTP")
}

private fun patchTransport(authorization: String?): RequestTransport {
    val http = HttpClient.newHttpClient()
    return RequestTransport { url, method, headers, body ->
        assertEquals("PATCH", method)
        val request = HttpRequest.newBuilder(URI.create(url))
        headers.forEach { (name, value) -> request.header(name, value) }
        if (authorization != null) request.header("Authorization", authorization)
        val publisher = body?.let { HttpRequest.BodyPublishers.ofString(it) } ?: HttpRequest.BodyPublishers.noBody()
        val response = http.send(request.method(method, publisher).build(), HttpResponse.BodyHandlers.ofString())
        TransportResponse(response.statusCode(), response.body())
    }
}

private suspend fun checkScalarPatch(baseUrl: String, id: String) {
    fun client(authorization: String?) = WorkRecordApiClient.withTransport(baseUrl, patchTransport(authorization))
    val data = WorkRecord(id = id, label = "kotlin-patched")
    val params = WorkRecordApiClient.SaveWorkRecordParams(data)
    val unauthenticated = assertFailsWith<ApiError> { client(null).updateWorkRecord(params) }
    assertEquals("UNAUTHORIZED", unauthenticated.message?.trim())

    val work = client(fixtureAuthorization)
    val updated = work.updateWorkRecord(params)
    assertEquals(id, updated.data.id)
    assertEquals(data.label, updated.data.label)
    assertEquals("worker:mixed-fixture", updated.data.updated?.actorId)
    assertNull(updated.data.tenantId)
    assertNull(updated.data.secret)
    assertNull(work.updateWorkRecord(params).data.updated)

    val foreign = assertFailsWith<ApiError> {
        work.updateWorkRecord(WorkRecordApiClient.SaveWorkRecordParams(data.copy(id = "000000000000000000000003")))
    }
    assertEquals("NOT_FOUND", foreign.message?.trim())
    val selected = WorkRecordApiClient(baseUrl).selectWorkRecordById(WorkRecordApiClient.SelectWorkRecordByIdParams(id))
    assertEquals(data.label, selected.workRecord.label)
    assertEquals("alpha", selected.workRecord.tenantId)
    println("Mixed Kotlin PATCH passed over HTTP")
}

private suspend fun checkScalarDelete(baseUrl: String, id: String) {
    val work = WorkRecordApiClient(baseUrl)
    work.deleteWorkRecord(WorkRecordApiClient.DeleteWorkRecordParams(id))
    val missing = assertFailsWith<ApiError> {
        work.selectWorkRecordById(WorkRecordApiClient.SelectWorkRecordByIdParams(id))
    }
    assertEquals("NOT_FOUND", missing.message?.trim())
    val foreign = assertFailsWith<ApiError> {
        work.deleteWorkRecord(WorkRecordApiClient.DeleteWorkRecordParams("000000000000000000000003"))
    }
    assertEquals("NOT_FOUND", foreign.message?.trim())
}

private suspend fun checkProfileReadClient(baseUrl: String) {
    val profiles = ProfileRecordApiClient(baseUrl)
    val projection = ProfileRecordWithRefsProjection(id = true, labels = true, counts = true)
    val populated = "000000000000000000000005"
    val literal = mapOf("\$key" to "kept", "literal.key" to "")
    val page = profiles.searchProfileRecords(SearchProfileRecordsParams(
        query = ProfileRecordSearchQuery(labelEq = "matched"),
        projection = projection,
        limit = 1,
    ))
    assertEquals(1, page.count)
    assertEquals(0, page.skip)
    assertEquals(populated, page.data.single().profileRecord.id)
    assertEquals(literal, page.data.single().profileRecord.labels)
    assertNull(page.data.single().profileRecord.counts)

    for ((id, labels) in listOf(
        "000000000000000000000001" to emptyMap(),
        "000000000000000000000002" to emptyMap(),
        populated to literal,
    )) {
        val selected = profiles.selectProfileRecordById(ProfileRecordApiClient.SelectProfileRecordByIdParams(id, projection))
        assertEquals(id, selected.profileRecord.id)
        assertEquals(labels, selected.profileRecord.labels)
        assertNull(selected.profileRecord.counts)
    }
    val unselected = profiles.selectProfileRecordById(
        ProfileRecordApiClient.SelectProfileRecordByIdParams(populated, ProfileRecordWithRefsProjection(id = true)),
    )
    assertNull(unselected.profileRecord.labels)
    val unique = profiles.selectProfileRecordByByCode(
        ProfileRecordApiClient.SelectProfileRecordByByCodeParams("profile-code", projection),
    )
    assertEquals(populated, unique.profileRecord.id)
    assertEquals(literal, unique.profileRecord.labels)
    assertNull(unique.profileRecord.counts)
    val missing = assertFailsWith<ApiError> {
        profiles.selectProfileRecordById(ProfileRecordApiClient.SelectProfileRecordByIdParams("000000000000000000000003", projection))
    }
    assertEquals("NOT_FOUND", missing.message?.trim())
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
