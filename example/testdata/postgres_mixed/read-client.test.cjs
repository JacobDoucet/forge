const assert = require('node:assert/strict');
const {
    createWorkRecord,
    deleteWorkRecord,
    searchWorkRecords,
    selectWorkRecordById,
    updateWorkRecord,
} = require(process.argv[2]);
const {
    searchDirectoryRecords,
    selectDirectoryRecordById,
} = require(process.argv[3]);
const {
    createAuditRecord,
    deleteAuditRecord,
    searchAuditRecords,
    selectAuditRecordById,
    updateAuditRecord,
} = require(process.argv[4]);
const {
    createProfileRecord,
    deleteProfileRecord,
    searchProfileRecords,
    selectProfileRecordByByCode,
    selectProfileRecordById,
    updateProfileRecord,
} = require(process.argv[5]);

const serviceUrl = process.argv[6];
const baseUrl = serviceUrl ?? 'https://forge-fixture.invalid';
const first = '000000000000000000000001';
const projection = { id: true, label: true, secret: true };
const searchRequest = {
    query: { labelIn: ['alpha-a', 'alpha-b', 'foreign'] },
    sort: { label: -1 },
    projection,
    limit: 1,
    skip: 1,
};

async function checkAdapter(search, selectById, route, model) {
    const record = { [model]: { id: first, label: 'alpha-a' } };
    const page = { data: [record], total: 2, skip: 1, metadata: {} };

    if (!serviceUrl) {
        global.fetch = async (url, options) => {
            assert.equal(url, baseUrl + route + '/search');
            assert.equal(options.method, 'POST');
            assert.equal(options.headers['Content-Type'], 'application/json');
            assert.deepEqual(JSON.parse(options.body), searchRequest);
            return Response.json(page);
        };
    }
    assert.deepEqual(await search({ baseUrl, ...searchRequest }), page);

    if (!serviceUrl) {
        global.fetch = async (url, options) => {
            assert.equal(url, baseUrl + route + '/id/' + first);
            assert.equal(options.method, 'POST');
            assert.deepEqual(JSON.parse(options.body), { projection });
            return Response.json(record);
        };
    }
    assert.deepEqual(await selectById({ baseUrl, id: first, projection }), record);

    if (serviceUrl) {
        await assert.rejects(
            selectById({ baseUrl, id: '000000000000000000000003', projection }),
            { name: 'ApiError', code: 'NOT_FOUND' },
        );
    }
    if (!serviceUrl || route === '/work') {
        if (!serviceUrl) {
            global.fetch = async () => new Response('UNAUTHORIZED\n', { status: 401 });
        }
        await assert.rejects(
            search({ baseUrl, query: { secretEq: 'hidden' } }),
            { name: 'ApiError', code: 'UNAUTHORIZED' },
        );
    }
}

async function main() {
    await checkAdapter(searchWorkRecords, selectWorkRecordById, '/work', 'workRecord');
    await checkAdapter(searchDirectoryRecords, selectDirectoryRecordById, '/directory', 'directoryRecord');
    await checkAuditAdapter();
    await checkProfileAdapter();
    const auditId = await checkAuditCreate();
    await checkAuditPatch(auditId);
    const profileId = await checkProfileWrite();
    await checkCollectionDelete(auditId, '/audit', deleteAuditRecord, selectAuditRecordById);
    await checkCollectionDelete(profileId, '/profiles', deleteProfileRecord, selectProfileRecordById);
    const created = await checkScalarCreate();
    await checkScalarUpdate(created);
    await checkScalarDelete(created);
    process.stdout.write(serviceUrl ? 'Mixed TypeScript clients passed over HTTP\n' : 'Mixed TypeScript read contracts verified\n');
}

async function checkAuditCreate() {
    const data = { label: 'typescript-array-created', tenantId: 'alpha', tags: ['typescript-array', '', 'typescript-array'], samples: [7] };
    const projection = { id: true, tags: true, samples: true };
    const created = { id: first, label: data.label, tenantId: data.tenantId, tags: data.tags, created: { actorId: 'worker:mixed-fixture' } };
    mockPost('/audit/create', { data }, { data: created, metadata: {} });
    const response = await createAuditRecord({ baseUrl, data });
    assert.match(response.data.id, /^[0-9a-f]{24}$/);
    assert.deepEqual(response.data.tags, data.tags);
    assert.equal(response.data.created.actorId, 'worker:mixed-fixture');
    assert.equal(Object.hasOwn(response.data, 'samples'), false);
    mockPost('/audit/id/' + response.data.id, { projection }, { auditRecord: { id: response.data.id, tags: data.tags } });
    const selected = await selectAuditRecordById({ baseUrl, id: response.data.id, projection });
    assert.deepEqual(selected.auditRecord.tags, data.tags);
    assert.equal(Object.hasOwn(selected.auditRecord, 'samples'), false);
    if (serviceUrl) process.stdout.write('Mixed TypeScript native-array Create passed over HTTP\n');
    return response.data.id;
}

async function checkAuditPatch(id) {
    const data = { id, tags: [] };
    mockRequest('PATCH', '/audit/update', { data }, {
        data: { ...data, updated: { actorId: 'worker:mixed-fixture' } },
        metadata: {},
    });
    const response = await updateAuditRecord({ baseUrl, data });
    assert.equal(response.data.id, id);
    assert.deepEqual(response.data.tags, []);
    assert.equal(response.data.updated.actorId, 'worker:mixed-fixture');
    assert.equal(Object.hasOwn(response.data, 'tenantId'), false);
    const projection = { id: true, tags: true, samples: true };
    mockPost('/audit/id/' + id, { projection }, { auditRecord: { id, tags: [] } });
    const selected = await selectAuditRecordById({ baseUrl, id, projection });
    assert.deepEqual(selected.auditRecord.tags, []);
    assert.equal(Object.hasOwn(selected.auditRecord, 'samples'), false);
    if (serviceUrl) process.stdout.write('Mixed TypeScript native-array PATCH passed over HTTP\n');
}

async function checkProfileWrite() {
    const data = { label: 'typescript-map-created', tenantId: 'alpha', labels: { 'literal.key': '', '$literal': 'kept' }, counts: { hidden: 7 } };
    mockPost('/profiles/create', { data }, {
        data: { id: first, label: data.label, tenantId: data.tenantId, labels: data.labels, created: { actorId: 'worker:mixed-fixture' } },
        metadata: {},
    });
    const created = await createProfileRecord({ baseUrl, data });
    const id = created.data.id;
    assert.match(id, /^[0-9a-f]{24}$/);
    assert.deepEqual(created.data.labels, data.labels);
    assert.equal(created.data.created.actorId, 'worker:mixed-fixture');
    assert.equal(Object.hasOwn(created.data, 'counts'), false);
    const patch = { id, labels: {} };
    mockRequest('PATCH', '/profiles/update', { data: patch }, {
        data: { ...patch, updated: { actorId: 'worker:mixed-fixture' } },
        metadata: {},
    });
    const updated = await updateProfileRecord({ baseUrl, data: patch });
    assert.equal(updated.data.id, id);
    assert.deepEqual(updated.data.labels, {});
    assert.equal(updated.data.updated.actorId, 'worker:mixed-fixture');
    const projection = { id: true, labels: true, counts: true };
    mockPost('/profiles/id/' + id, { projection }, { profileRecord: { id, labels: {} } });
    const selected = await selectProfileRecordById({ baseUrl, id, projection });
    assert.deepEqual(selected.profileRecord.labels, {});
    assert.equal(Object.hasOwn(selected.profileRecord, 'counts'), false);
    if (serviceUrl) process.stdout.write('Mixed TypeScript scalar-map Create and PATCH passed over HTTP\n');
    return id;
}

async function checkCollectionDelete(id, route, remove, selectById) {
    mockRequest('DELETE', route + '/delete/' + id, undefined, { id, metadata: {} });
    assert.equal(await remove({ baseUrl, id }), undefined);
    if (!serviceUrl) global.fetch = async () => new Response('NOT_FOUND\n', { status: 404 });
    await assert.rejects(selectById({ baseUrl, id }), { name: 'ApiError', code: 'NOT_FOUND' });
    if (serviceUrl) process.stdout.write(`Mixed TypeScript ${route} DELETE passed over HTTP\n`);
}

async function checkScalarCreate() {
    const data = { label: 'typescript-created', tenantId: 'alpha', secret: 'private' };
    mockPost('/work/create', { data }, {
        data: { id: first, label: data.label, tenantId: data.tenantId, created: { actorId: 'worker:mixed-fixture' } },
        metadata: {},
    });
    const response = await createWorkRecord({ baseUrl, data });
    assert.match(response.data.id, /^[0-9a-f]{24}$/);
    assert.equal(response.data.label, data.label);
    assert.equal(response.data.tenantId, data.tenantId);
    assert.equal(response.data.created.actorId, 'worker:mixed-fixture');
    assert.equal(Object.hasOwn(response.data, 'secret'), false);

    if (!serviceUrl) {
        global.fetch = async () => new Response('UNAUTHORIZED\n', { status: 401 });
    }
    await assert.rejects(
        createWorkRecord({ baseUrl, data: { label: 'outside scope', tenantId: 'beta' } }),
        { name: 'ApiError', code: 'UNAUTHORIZED' },
    );
    return response.data.id;
}

async function checkScalarUpdate(id) {
    const data = { id, label: 'typescript-patched' };
    mockRequest('PATCH', '/work/update', { data }, {
        data: { ...data, updated: { actorId: 'worker:mixed-fixture' } },
        metadata: {},
    });
    const response = await updateWorkRecord({ baseUrl, data });
    assert.equal(response.data.id, id);
    assert.equal(response.data.label, data.label);
    assert.equal(response.data.updated.actorId, 'worker:mixed-fixture');
    assert.equal(Object.hasOwn(response.data, 'tenantId'), false);
    assert.equal(Object.hasOwn(response.data, 'secret'), false);

    if (!serviceUrl) {
        global.fetch = async () => new Response('NOT_FOUND\n', { status: 404 });
    }
    await assert.rejects(
        updateWorkRecord({ baseUrl, data: { id: '000000000000000000000003', label: data.label } }),
        { name: 'ApiError', code: 'NOT_FOUND' },
    );
}

async function checkScalarDelete(id) {
    mockRequest('DELETE', '/work/delete/' + id, undefined, { id, metadata: {} });
    assert.equal(await deleteWorkRecord({ baseUrl, id }), undefined);
    if (!serviceUrl) {
        global.fetch = async () => new Response('NOT_FOUND\n', { status: 404 });
    }
    await assert.rejects(selectWorkRecordById({ baseUrl, id, projection }), { name: 'ApiError', code: 'NOT_FOUND' });
    await assert.rejects(
        deleteWorkRecord({ baseUrl, id: '000000000000000000000003' }),
        { name: 'ApiError', code: 'NOT_FOUND' },
    );
}

function mockPost(path, body, payload) {
    mockRequest('POST', path, body, payload);
}

function mockRequest(method, path, body, payload) {
    if (serviceUrl) return;
    global.fetch = async (url, options) => {
        assert.equal(url, baseUrl + path);
        assert.equal(options.method, method);
        if (body === undefined) {
            assert.equal(options.body, undefined);
        } else {
            assert.deepEqual(JSON.parse(options.body), body);
        }
        return Response.json(payload);
    };
}

async function checkAuditAdapter() {
    const populated = '000000000000000000000004';
    const arrays = { id: true, tags: true, samples: true };
    const tags = ['kept', '', 'kept'];
    const request = { query: { tagsEq: 'kept' }, projection: arrays, limit: 1 };
    const expected = { data: [{ auditRecord: { id: populated, tags } }], total: 1, skip: 0, metadata: {} };
    mockPost('/audit/search', request, expected);
    assert.deepEqual(await searchAuditRecords({ baseUrl, ...request }), expected);

    for (const [id, selectedTags] of [
        [first, []],
        ['000000000000000000000002', []],
        [populated, tags],
    ]) {
        const record = { auditRecord: { id, tags: selectedTags } };
        mockPost('/audit/id/' + id, { projection: arrays }, record);
        assert.deepEqual(await selectAuditRecordById({ baseUrl, id, projection: arrays }), record);
    }
    const idOnly = { id: true };
    const unselected = { auditRecord: { id: populated } };
    mockPost('/audit/id/' + populated, { projection: idOnly }, unselected);
    assert.deepEqual(await selectAuditRecordById({ baseUrl, id: populated, projection: idOnly }), unselected);
    if (!serviceUrl) {
        global.fetch = async () => new Response('UNAUTHORIZED\n', { status: 401 });
    }
    await assert.rejects(
        searchAuditRecords({ baseUrl, query: { samplesEq: 7 } }),
        { name: 'ApiError', code: 'UNAUTHORIZED' },
    );
}

async function checkProfileAdapter() {
    const populated = '000000000000000000000005';
    const maps = { id: true, labels: true, counts: true };
    const labels = { '$key': 'kept', 'literal.key': '' };
    const request = { query: { labelEq: 'matched' }, projection: maps, limit: 1 };
    const expected = { data: [{ profileRecord: { id: populated, labels } }], total: 1, skip: 0, metadata: {} };
    mockPost('/profiles/search', request, expected);
    assert.deepEqual(await searchProfileRecords({ baseUrl, ...request }), expected);

    for (const [id, selectedLabels] of [
        [first, {}],
        ['000000000000000000000002', {}],
        [populated, labels],
    ]) {
        const record = { profileRecord: { id, labels: selectedLabels } };
        mockPost('/profiles/id/' + id, { projection: maps }, record);
        assert.deepEqual(await selectProfileRecordById({ baseUrl, id, projection: maps }), record);
    }
    const unique = { profileRecord: { id: populated, labels } };
    mockPost('/profiles/code/profile-code', { projection: maps }, unique);
    assert.deepEqual(await selectProfileRecordByByCode({ baseUrl, code: 'profile-code', projection: maps }), unique);
    const idOnly = { id: true };
    const unselected = { profileRecord: { id: populated } };
    mockPost('/profiles/id/' + populated, { projection: idOnly }, unselected);
    assert.deepEqual(await selectProfileRecordById({ baseUrl, id: populated, projection: idOnly }), unselected);

    if (!serviceUrl) {
        global.fetch = async () => new Response('NOT_FOUND\n', { status: 404 });
    }
    await assert.rejects(
        selectProfileRecordById({ baseUrl, id: '000000000000000000000003', projection: maps }),
        { name: 'ApiError', code: 'NOT_FOUND' },
    );
}

main().catch((error) => {
    process.stderr.write(error.stack + '\n');
    process.exitCode = 1;
});
